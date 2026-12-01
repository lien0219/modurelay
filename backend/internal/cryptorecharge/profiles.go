package cryptorecharge

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

const (
	ProviderCoinPayments = "coinpayments"
	ProviderOKX          = "okx"
	admissionOff         = "off"
	admissionPilot       = "pilot"
	admissionPublic      = "public"
	profileFreshness     = 2 * time.Minute
)

var (
	ErrConfigInvalid        = errors.New("invalid chain recharge profile")
	ErrVaultUnavailable     = errors.New("persistent credential encryption is unavailable")
	ErrVerificationRequired = errors.New("this profile must pass verification")
	ErrLiveTrialRequired    = errors.New("two equal-value settled pilot orders are required per network")
	ErrNetworkUnavailable   = errors.New("the selected USDT network is unavailable")
	ErrDailyLimit           = errors.New("chain recharge daily limit reached")
	ErrPayerEmail           = errors.New("a valid payer email is required by the merchant")
	ErrInvalidWebhook       = errors.New("invalid chain recharge webhook")
	originHostPattern       = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?\.[a-z]{2,63}$`)
)

type ProfileInput struct {
	Provider      string    `json:"provider"`
	BaseProfileID uuid.UUID `json:"base_profile_id"`
	Name          string    `json:"name"`
	Region        string    `json:"region"`
	ClientID      string    `json:"client_id"`
	ClientSecret  string    `json:"client_secret"`
	Passphrase    string    `json:"passphrase"`
	MarketKey     string    `json:"market_key"`
	Addresses     []string  `json:"addresses"`
	Networks      []string  `json:"networks,omitempty"`
	PilotUserIDs  []int64   `json:"pilot_user_ids"`
	MinCNY        string    `json:"min_cny"`
	MaxCNY        string    `json:"max_cny"`
	DailyCNY      string    `json:"daily_cny"`
	WebhookOrigin string    `json:"webhook_origin"`
}

type ProfileSummary struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	Provider     string     `json:"provider"`
	Region       string     `json:"region"`
	PilotUserIDs []int64    `json:"pilot_user_ids"`
	Networks     []string   `json:"networks"`
	MinCNY       string     `json:"min_cny"`
	MaxCNY       string     `json:"max_cny"`
	DailyCNY     string     `json:"daily_cny"`
	WebhookURL   string     `json:"webhook_url,omitempty"`
	CheckedAt    *time.Time `json:"checked_at,omitempty"`
	Healthy      bool       `json:"healthy"`
	CreatedAt    time.Time  `json:"created_at"`
}

type profileSecrets struct {
	ClientID, ClientSecret, Passphrase, MarketKey string
	Addresses                                     []string
}

type profile struct {
	ProfileSummary
	sealed, origin                           string
	minCents, maxCents, dailyCents, minUnits int64
}

type admission struct {
	mode    string
	profile uuid.NullUUID
}

type AdminState struct {
	Profiles         []ProfileSummary `json:"profiles"`
	Mode             string           `json:"mode"`
	ActiveProfileID  *uuid.UUID       `json:"active_profile_id,omitempty"`
	CredentialsReady bool             `json:"credentials_ready"`
	PendingOrders    int64            `json:"pending_orders"`
	ReviewOrders     int64            `json:"review_orders"`
	LegacyOrders     int64            `json:"legacy_orders"`
}

type Control struct {
	db         *sql.DB
	root       []byte
	http       *http.Client
	now        func() time.Time
	invalidate func(context.Context, int64) error
	wake       chan struct{}
}

// AttachControl switches new checkout admissions to DB-managed profiles.
// Environment-backed OKX credentials, if any, are left for pre-upgrade orders
// only. The encryption root is the already-persisted installation key.
func (s *Service) AttachControl(root []byte, invalidate func(context.Context, int64) error) {
	s.control = &Control{db: s.store.db, root: slices.Clone(root), http: s.sources.client, now: time.Now, invalidate: invalidate, wake: make(chan struct{}, 1)}
	s.accepting = false
}

func (s *Service) Control() *Control { return s.control }

func profileHost(provider, region string) string {
	if provider == ProviderCoinPayments {
		return coinPaymentsHost(region)
	}
	if provider == ProviderOKX {
		switch region {
		case "global":
			return "https://openapi.okx.com"
		case "us":
			return "https://us.okx.com"
		case "eea":
			return "https://eea.okx.com"
		}
	}
	return ""
}

func normalizeProfile(in ProfileInput) (profile, profileSecrets, error) {
	name := strings.TrimSpace(in.Name)
	in.ClientID = strings.TrimSpace(in.ClientID)
	in.ClientSecret = strings.TrimSpace(in.ClientSecret)
	in.Passphrase = strings.TrimSpace(in.Passphrase)
	in.MarketKey = strings.TrimSpace(in.MarketKey)
	minV, e1 := parseUnits(in.MinCNY, 2)
	maxV, e2 := parseUnits(in.MaxCNY, 2)
	dayV, e3 := parseUnits(in.DailyCNY, 2)
	if name == "" || len(name) > 100 || strings.IndexFunc(name, func(r rune) bool { return r < 32 || r == 127 }) >= 0 ||
		e1 != nil || e2 != nil || e3 != nil || minV > maxV || maxV > maxBaseCents || dayV < maxV || dayV > 100*maxBaseCents ||
		profileHost(in.Provider, in.Region) == "" || len(in.PilotUserIDs) == 0 || len(in.PilotUserIDs) > 100 ||
		!boundedSecret(in.ClientID, 256, true) || !boundedSecret(in.ClientSecret, 512, true) || !boundedSecret(in.Passphrase, 256, false) || !boundedSecret(in.MarketKey, 256, false) {
		return profile{}, profileSecrets{}, ErrConfigInvalid
	}
	ids := slices.Clone(in.PilotUserIDs)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if ids[0] <= 0 {
		return profile{}, profileSecrets{}, ErrConfigInvalid
	}
	secrets := profileSecrets{ClientID: in.ClientID, ClientSecret: in.ClientSecret, Passphrase: in.Passphrase, MarketKey: in.MarketKey}
	origin := strings.TrimSpace(in.WebhookOrigin)
	if in.Provider == ProviderOKX {
		if origin != "" || in.Passphrase == "" {
			return profile{}, profileSecrets{}, ErrConfigInvalid
		}
		var ok bool
		secrets.Addresses, ok = parsePool(strings.Join(in.Addresses, ","))
		if !ok || len(secrets.Addresses) != len(in.Addresses) {
			return profile{}, profileSecrets{}, ErrConfigInvalid
		}
	} else {
		id, err := uuid.Parse(in.ClientID)
		if err != nil || id == uuid.Nil || len(in.Addresses) != 0 || in.Passphrase != "" {
			return profile{}, profileSecrets{}, ErrConfigInvalid
		}
		secrets.ClientID = id.String()
		if origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Scheme != "https" || !originHostPattern.MatchString(u.Host) || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") || len(origin) > 240 {
				return profile{}, profileSecrets{}, ErrConfigInvalid
			}
			origin = "https://" + u.Host
		}
	}
	codes, err := normalizeNetworks(in.Provider, in.Networks)
	if err != nil {
		return profile{}, profileSecrets{}, err
	}
	p := profile{ProfileSummary: ProfileSummary{ID: uuid.New(), Name: name, Provider: in.Provider, Region: in.Region, PilotUserIDs: ids, Networks: codes}, origin: origin, minCents: minV, maxCents: maxV, dailyCents: dayV}
	p.format()
	return p, secrets, nil
}

func boundedSecret(s string, n int, required bool) bool {
	return (!required || s != "") && len(s) <= n && strings.IndexFunc(s, func(r rune) bool { return r < 32 || r > 126 }) < 0
}

func (p *profile) format() {
	p.MinCNY, p.MaxCNY, p.DailyCNY = centsText(p.minCents), centsText(p.maxCents), centsText(p.dailyCents)
	if p.origin != "" {
		p.WebhookURL = p.origin + "/api/v1/crypto-recharge/coinpayments/webhook/" + p.ID.String()
	}
}

func profileCipher(root []byte) (cipher.AEAD, error) {
	if len(root) != 32 {
		return nil, ErrVaultUnavailable
	}
	mac := hmac.New(sha256.New, root)
	_, _ = mac.Write([]byte("modurelay/chain-recharge/v1/profile-key"))
	b, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, ErrVaultUnavailable
	}
	return cipher.NewGCM(b)
}

func profileAAD(p profile) []byte {
	aad := fmt.Sprintf("modurelay/chain-recharge/v1/%s/%s/%s/%s", p.ID, p.Provider, p.Region, p.origin)
	// Keep pre-migration TRC20 ciphertext readable.
	if len(p.Networks) > 0 && !slices.Equal(p.Networks, []string{tronNetwork}) {
		aad += "\n" + strings.Join(p.Networks, ",")
	}
	return []byte(aad)
}

func sealProfile(root []byte, p profile, s profileSecrets) (string, error) {
	aead, err := profileCipher(root)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return "", ErrVaultUnavailable
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", ErrVaultUnavailable
	}
	return "v1:" + base64.RawStdEncoding.EncodeToString(aead.Seal(nonce, nonce, raw, profileAAD(p))), nil
}

func openProfile(root []byte, p profile, sealed string) (profileSecrets, error) {
	aead, err := profileCipher(root)
	if err != nil {
		return profileSecrets{}, err
	}
	v, ok := strings.CutPrefix(sealed, "v1:")
	raw, err := base64.RawStdEncoding.DecodeString(v)
	if !ok || err != nil || len(raw) < aead.NonceSize()+aead.Overhead() || len(raw) > 8192 {
		return profileSecrets{}, ErrVaultUnavailable
	}
	text, err := aead.Open(nil, raw[:aead.NonceSize()], raw[aead.NonceSize():], profileAAD(p))
	var result profileSecrets
	if err != nil || json.Unmarshal(text, &result) != nil {
		return profileSecrets{}, ErrVaultUnavailable
	}
	return result, nil
}

const profileFields = `id,name,provider,region,pilot_users,min_cents,max_cents,daily_cents,webhook_origin,checked_at,healthy,min_units,created_at,sealed,networks`

func scanProfile(row rowScanner) (profile, error) {
	var p profile
	var users pq.Int64Array
	if err := row.Scan(&p.ID, &p.Name, &p.Provider, &p.Region, &users, &p.minCents, &p.maxCents, &p.dailyCents, &p.origin, &p.CheckedAt, &p.Healthy, &p.minUnits, &p.CreatedAt, &p.sealed, pq.Array(&p.Networks)); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return p, ErrNotFound
		}
		return p, err
	}
	if _, err := normalizeNetworks(p.Provider, p.Networks); err != nil {
		return profile{}, err
	}
	p.PilotUserIDs = users
	p.format()
	return p, nil
}

func (p profile) fresh(now time.Time) bool {
	return p.Healthy && p.CheckedAt != nil && !p.CheckedAt.After(now.Add(30*time.Second)) && now.Before(p.CheckedAt.Add(profileFreshness))
}

func (c *Control) profile(ctx context.Context, id uuid.UUID) (profile, error) {
	return scanProfile(c.db.QueryRowContext(ctx, `SELECT `+profileFields+` FROM crypto_recharge_profiles WHERE id=$1`, id))
}

func (c *Control) active(ctx context.Context) (profile, string, error) {
	var a admission
	if err := c.db.QueryRowContext(ctx, `SELECT mode,profile_id FROM crypto_recharge_admission WHERE id=1`).Scan(&a.mode, &a.profile); err != nil {
		return profile{}, admissionOff, err
	}
	if !a.profile.Valid {
		return profile{}, a.mode, nil
	}
	p, err := c.profile(ctx, a.profile.UUID)
	return p, a.mode, err
}

func (c *Control) AdminState(ctx context.Context) (AdminState, error) {
	p, mode, err := c.active(ctx)
	if err != nil {
		return AdminState{}, err
	}
	result := AdminState{Mode: mode, CredentialsReady: len(c.root) == 32, Profiles: make([]ProfileSummary, 0)}
	if p.ID != uuid.Nil {
		result.ActiveProfileID = &p.ID
	}
	rows, err := c.db.QueryContext(ctx, `SELECT `+profileFields+` FROM crypto_recharge_profiles ORDER BY created_at DESC,id DESC LIMIT 50`)
	if err != nil {
		return AdminState{}, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		p, err := scanProfile(rows)
		if err != nil {
			return AdminState{}, err
		}
		p.Healthy = p.fresh(c.now())
		result.Profiles = append(result.Profiles, p.ProfileSummary)
	}
	if err := rows.Err(); err != nil {
		return AdminState{}, err
	}
	_ = rows.Close()
	err = c.db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE status IN ('preparing','pending','confirming')),
		count(*) FILTER (WHERE status='needs_review'), count(*) FILTER (WHERE profile_id IS NULL) FROM (
		SELECT status,profile_id FROM crypto_recharge_merchant_orders UNION ALL SELECT status,profile_id FROM crypto_recharge_orders) o`).Scan(&result.PendingOrders, &result.ReviewOrders, &result.LegacyOrders)
	return result, err
}

func (c *Control) inheritSecrets(ctx context.Context, in ProfileInput) (ProfileInput, error) {
	if in.BaseProfileID == uuid.Nil {
		return in, nil
	}
	original, err := c.profile(ctx, in.BaseProfileID)
	if err != nil {
		return ProfileInput{}, err
	}
	if in.Provider != original.Provider || in.Region != original.Region {
		return ProfileInput{}, ErrConfigInvalid
	}
	if in.Networks == nil {
		in.Networks = original.Networks
	}
	old, err := openProfile(c.root, original, original.sealed)
	if err != nil {
		return ProfileInput{}, err
	}
	if strings.TrimSpace(in.ClientID) == "" {
		in.ClientID = old.ClientID
	}
	if strings.TrimSpace(in.ClientID) == old.ClientID {
		if strings.TrimSpace(in.ClientSecret) == "" {
			in.ClientSecret = old.ClientSecret
		}
		if strings.TrimSpace(in.Passphrase) == "" {
			in.Passphrase = old.Passphrase
		}
		if strings.TrimSpace(in.MarketKey) == "" {
			in.MarketKey = old.MarketKey
		}
		if len(in.Addresses) == 0 {
			in.Addresses = old.Addresses
		}
	}
	return in, nil
}

func (c *Control) SaveProfile(ctx context.Context, actor int64, in ProfileInput) (ProfileSummary, error) {
	in, err := c.inheritSecrets(ctx, in)
	if err != nil {
		return ProfileSummary{}, err
	}
	p, s, err := normalizeProfile(in)
	if err != nil {
		return ProfileSummary{}, err
	}
	sealed, err := sealProfile(c.root, p, s)
	if err != nil {
		return ProfileSummary{}, err
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return ProfileSummary{}, err
	}
	defer func() { _ = tx.Rollback() }()
	err = tx.QueryRowContext(ctx, `INSERT INTO crypto_recharge_profiles(id,provider,name,region,sealed,pilot_users,min_cents,max_cents,daily_cents,webhook_origin,networks)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING created_at`, p.ID, p.Provider, p.Name, p.Region, sealed, pq.Array(p.PilotUserIDs), p.minCents, p.maxCents, p.dailyCents, p.origin, pq.Array(p.Networks)).Scan(&p.CreatedAt)
	if err != nil {
		return ProfileSummary{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO crypto_recharge_admin_events(profile_id,user_id,action) VALUES($1,$2,'draft_saved')`, p.ID, actor); err != nil {
		return ProfileSummary{}, err
	}
	return p.ProfileSummary, tx.Commit()
}

func (c *Control) cp(p profile, s profileSecrets) coinPayments {
	return coinPayments{host: profileHost(p.Provider, p.Region), clientID: s.ClientID, secret: s.ClientSecret, client: c.http, now: c.now}
}

func (c *Control) okx(p profile, s profileSecrets) *sources {
	return &sources{client: c.http, marketKey: s.MarketKey, okx: providerCredentials{host: profileHost(p.Provider, p.Region), key: s.ClientID, secret: s.ClientSecret, passphrase: s.Passphrase}, now: c.now, pagePause: 250 * time.Millisecond}
}

func (c *Control) check(ctx context.Context, p profile) error {
	s, err := openProfile(c.root, p, p.sealed)
	var min int64
	if err == nil {
		switch p.Provider {
		case ProviderCoinPayments:
			err = c.cp(p, s).verify(ctx, p.Networks)
			if err == nil {
				incident, qErr := c.merchantIncident(ctx, p.ID)
				if qErr != nil {
					err = qErr
				} else if incident {
					err = ErrVerificationRequired
				}
			}
		case ProviderOKX:
			v := c.okx(p, s)
			var ready bool
			ready, min, err = v.verifiedPool(ctx, s.Addresses)
			if err == nil && !ready {
				err = ErrVerificationRequired
			}
			if err == nil {
				tracked := make(map[string]bool, len(s.Addresses))
				for _, a := range s.Addresses {
					tracked[a] = true
				}
				// Store historical observations so an already-used address cannot
				// be allocated during the first pilot cycle after verification.
				var receipts []deposit
				receipts, err = v.deposits(ctx, tracked, time.Time{})
				if err == nil {
					err = (store{db: c.db}).recordDeposits(ctx, receipts)
				}
			}
		default:
			err = ErrConfigInvalid
		}
	}
	// A failed check, including one cancelled by its caller, cannot retain
	// a fresh green readiness status. Do not log decrypted input or replies.
	write, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	_, writeErr := c.db.ExecContext(write, `UPDATE crypto_recharge_profiles SET checked_at=clock_timestamp(), healthy=$2,min_units=$3 WHERE id=$1`, p.ID, err == nil, min)
	if writeErr != nil {
		return writeErr
	}
	return err
}

func (c *Control) VerifyProfile(ctx context.Context, actor int64, id uuid.UUID) error {
	p, err := c.profile(ctx, id)
	if err != nil {
		return err
	}
	err = c.check(ctx, p)
	label := "verification_passed"
	if err != nil {
		label = "verification_failed"
	}
	if _, e := c.db.ExecContext(ctx, `INSERT INTO crypto_recharge_admin_events(profile_id,user_id,action) VALUES($1,$2,$3)`, p.ID, actor, label); e != nil {
		return e
	}
	if err != nil {
		return ErrVerificationRequired
	}
	return nil
}

func (c *Control) SetAdmission(ctx context.Context, actor int64, id uuid.UUID, mode string) error {
	if mode != admissionOff && mode != admissionPilot && mode != admissionPublic {
		return ErrConfigInvalid
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var current uuid.NullUUID
	if err := tx.QueryRowContext(ctx, `SELECT profile_id FROM crypto_recharge_admission WHERE id=1 FOR UPDATE`).Scan(&current); err != nil {
		return err
	}
	var auditID any
	if mode == admissionOff {
		if current.Valid {
			auditID = current.UUID
		}
		_, err = tx.ExecContext(ctx, `UPDATE crypto_recharge_admission SET mode='off' WHERE id=1`)
	} else {
		p, e := scanProfile(tx.QueryRowContext(ctx, `SELECT `+profileFields+` FROM crypto_recharge_profiles WHERE id=$1`, id))
		if e != nil {
			return e
		}
		if _, err := openProfile(c.root, p, p.sealed); err != nil {
			return err
		}
		if !p.fresh(c.now()) {
			return ErrVerificationRequired
		}
		if mode == admissionPublic {
			if p.Provider != ProviderCoinPayments {
				return ErrConfigInvalid
			}
			var proven bool
			// Two independently matched transactions for equal invoices prove
			// distinct attribution. Only already settled receipts count.
			if err := tx.QueryRowContext(ctx, `SELECT count(DISTINCT network)=cardinality($2::text[]) FROM (
                SELECT o.network FROM crypto_recharge_merchant_orders o
                JOIN crypto_recharge_merchant_receipts r ON r.order_id=o.id AND r.network=o.network
                WHERE o.profile_id=$1 AND o.status='completed' AND o.network=ANY($2)
                GROUP BY o.network,o.payable_cny_cents HAVING count(DISTINCT o.invoice_id)>=2 AND count(DISTINCT r.tx_hash)>=2
            ) trials`, id, pq.Array(p.Networks)).Scan(&proven); err != nil {
				return err
			}
			if !proven {
				return ErrLiveTrialRequired
			}
		}
		auditID = id
		_, err = tx.ExecContext(ctx, `UPDATE crypto_recharge_admission SET profile_id=$1,mode=$2 WHERE id=1`, id, mode)
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO crypto_recharge_admin_events(profile_id,user_id,action) VALUES($1,$2,$3)`, auditID, actor, "admission_"+mode); err != nil {
		return err
	}
	return tx.Commit()
}
