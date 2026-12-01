package cryptorecharge

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

const (
	coinGeckoURL    = "https://api.coingecko.com/api/v3/simple/price?ids=tether&vs_currencies=cny&include_last_updated_at=true"
	maxProviderBody = 1 << 20
	maxHistoryPages = 20
	historyPageSize = 100
)

var (
	errProviderData    = errors.New("upstream returned incomplete or inconsistent recharge data")
	errProviderNetwork = errors.New("recharge upstream request failed")
	txIDPattern        = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

type providerCredentials struct{ host, key, secret, passphrase string }

type sources struct {
	client    *http.Client
	marketKey string
	okx       providerCredentials
	now       func() time.Time
	pagePause time.Duration
}

func newSources(marketKey string, okx providerCredentials) *sources {
	return &sources{
		client:    &http.Client{Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		marketKey: marketKey, okx: okx, now: time.Now, pagePause: 250 * time.Millisecond,
	}
}

func (s *sources) getJSON(req *http.Request, out any) error {
	resp, err := s.client.Do(req)
	if err != nil {
		return errProviderNetwork
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w (HTTP %d)", errProviderNetwork, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProviderBody+1))
	if err != nil || len(body) > maxProviderBody || json.Unmarshal(body, out) != nil {
		return errProviderData
	}
	return nil
}

func (s *sources) fetchRate(ctx context.Context) (marketRate, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, coinGeckoURL, nil)
	if err != nil {
		return marketRate{}, errProviderNetwork
	}
	if s.marketKey != "" {
		req.Header.Set("x-cg-demo-api-key", s.marketKey)
	}
	var data struct {
		Tether struct {
			CNY     json.Number `json:"cny"`
			Updated int64       `json:"last_updated_at"`
		} `json:"tether"`
	}
	if err := s.getJSON(req, &data); err != nil {
		return marketRate{}, err
	}
	text := data.Tether.CNY.String()
	if len(text) > 25 || !numericText.MatchString(text) {
		return marketRate{}, errProviderData
	}
	price, err := decimal.NewFromString(text)
	// Reject implausible/invalid source values instead of treating them as an FX rate.
	if err != nil || price.LessThan(decimal.New(1, -1)) || price.GreaterThan(decimal.NewFromInt(100)) {
		return marketRate{}, errProviderData
	}
	r := marketRate{Rate: price, UpdatedAt: time.Unix(data.Tether.Updated, 0).UTC()}
	if !r.fresh(s.now()) {
		return marketRate{}, ErrRateUnavailable
	}
	return r, nil
}

func signOKX(secret, timestamp, path string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = io.WriteString(mac, timestamp+http.MethodGet+path)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (s *sources) fetchOKX(ctx context.Context, path string, query url.Values, out any) error {
	if values := query.Encode(); values != "" {
		path += "?" + values
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.okx.host+path, nil)
	if err != nil {
		return errProviderNetwork
	}
	timestamp := s.now().UTC().Format("2006-01-02T15:04:05.000Z")
	req.Header.Set("OK-ACCESS-KEY", s.okx.key)
	req.Header.Set("OK-ACCESS-PASSPHRASE", s.okx.passphrase)
	req.Header.Set("OK-ACCESS-TIMESTAMP", timestamp)
	req.Header.Set("OK-ACCESS-SIGN", signOKX(s.okx.secret, timestamp, path))
	var envelope struct {
		Code string          `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := s.getJSON(req, &envelope); err != nil {
		return err
	}
	if envelope.Code != "0" || len(envelope.Data) == 0 || envelope.Data[0] != '[' || json.Unmarshal(envelope.Data, out) != nil {
		return errProviderData
	}
	return nil
}

func (s *sources) verifiedPool(ctx context.Context, pool []string) (canDeposit bool, minimum int64, err error) {
	query := url.Values{"ccy": {Asset}}
	var currencies []struct {
		Asset      string `json:"ccy"`
		Chain      string `json:"chain"`
		CanDeposit bool   `json:"canDep"`
		Min        string `json:"minDep"`
	}
	if err = s.fetchOKX(ctx, "/api/v5/asset/currencies", query, &currencies); err != nil {
		return
	}
	for _, c := range currencies {
		if c.Asset == Asset && c.Chain == Network && c.CanDeposit {
			minimum, err = parseUnits(c.Min, 6)
			if err != nil {
				return false, 0, errProviderData
			}
			break
		}
	}
	if minimum == 0 || len(pool) == 0 {
		return false, minimum, nil
	}
	var addresses []struct {
		Asset   string `json:"ccy"`
		Chain   string `json:"chain"`
		Address string `json:"addr"`
	}
	if err = s.fetchOKX(ctx, "/api/v5/asset/deposit-address", query, &addresses); err != nil {
		return false, 0, err
	}
	confirmed := make(map[string]bool)
	for _, a := range addresses {
		if a.Asset == Asset && a.Chain == Network {
			confirmed[a.Address] = true
		}
	}
	for _, addr := range pool {
		if !confirmed[addr] {
			return false, minimum, nil
		}
	}
	return true, minimum, nil
}

type historyItem struct {
	Asset              string `json:"ccy"`
	Chain              string `json:"chain"`
	Address            string `json:"to"`
	Amount             string `json:"amt"`
	ID                 string `json:"depId"`
	TxID               string `json:"txId"`
	Timestamp          string `json:"ts"`
	State              string `json:"state"`
	InternalWithdrawal string `json:"fromWdId"`
}

func (s *sources) deposits(ctx context.Context, tracked map[string]bool, since time.Time) ([]deposit, error) {
	receipts, nextCursor, err := s.scanDeposits(ctx, tracked, since, since, 0)
	if err != nil {
		return nil, err
	}
	if nextCursor != 0 {
		return nil, errProviderData
	}
	return receipts, nil
}

// scanDeposits returns the last covered millisecond as a continuation cursor
// when the page budget is exhausted or a later fetch fails. Invalid receipt
// data within a page aborts the batch. A catch-up can retain overlap
// receipts present on a page without retraversing completed history.
func (s *sources) scanDeposits(ctx context.Context, tracked map[string]bool, cutoff, receiptSince time.Time, cursor int64) ([]deposit, int64, error) {
	// Start from the latest account-wide records. A lone OKX "before"
	// cursor can return the records nearest the lower bound, not the
	// newest page. Stop locally at the order cutoff instead, and overlap
	// the millisecond boundary on every backward page.
	query := url.Values{"ccy": {Asset}, "type": {"4"}, "limit": {strconv.Itoa(historyPageSize)}}
	var lower, earliestReceipt int64
	if !cutoff.IsZero() {
		lower = cutoff.UnixMilli()
	}
	if !receiptSince.IsZero() {
		earliestReceipt = receiptSince.UnixMilli()
	}
	result := make([]deposit, 0)
	seen := make(map[string]deposit)
	prevOldest := cursor
	if cursor != 0 {
		query.Set("after", strconv.FormatInt(cursor+1, 10))
	}
	for page := 0; page < maxHistoryPages; page++ {
		var records []historyItem
		if err := s.fetchOKX(ctx, "/api/v5/asset/deposit-history", query, &records); err != nil {
			return result, prevOldest, err
		}
		if len(records) > historyPageSize {
			return nil, 0, errProviderData
		}
		var oldest int64
		for _, v := range records {
			ts, err := strconv.ParseInt(v.Timestamp, 10, 64)
			if err != nil || ts <= 0 || ts > s.now().Add(30*time.Second).UnixMilli() || (oldest > 0 && ts > oldest) || (prevOldest > 0 && ts > prevOldest) {
				return nil, 0, errProviderData
			}
			oldest = ts
			if ts < earliestReceipt || v.Asset != Asset || v.Chain != Network || !tracked[v.Address] || v.InternalWithdrawal != "" {
				continue
			}
			if v.ID == "" || len(v.ID) > 128 || !txIDPattern.MatchString(v.TxID) {
				return nil, 0, errProviderData
			}
			units, _ := parseUnits(v.Amount, 6) // zero is retained for manual review, never credited
			d := deposit{ID: v.ID, Address: v.Address, TxID: strings.ToLower(v.TxID), Time: time.UnixMilli(ts).UTC(), Units: units, State: v.State}
			if earlier, ok := seen[d.ID]; ok {
				if earlier.Address != d.Address || earlier.TxID != d.TxID || earlier.Time != d.Time || earlier.Units != d.Units {
					return nil, 0, errProviderData
				}
				continue
			}
			seen[d.ID] = d
			result = append(result, d)
		}
		if len(records) < historyPageSize || (lower > 0 && oldest < lower) {
			return result, 0, nil
		}
		// A full page stuck at one millisecond cannot be safely paginated.
		if oldest <= 0 || (prevOldest > 0 && oldest >= prevOldest) {
			return nil, 0, errProviderData
		}
		if page+1 == maxHistoryPages {
			return result, oldest, nil
		}
		prevOldest = oldest
		query.Set("after", strconv.FormatInt(oldest+1, 10))
		select {
		case <-ctx.Done():
			return result, prevOldest, ctx.Err()
		case <-time.After(s.pagePause):
		}
	}
	return nil, 0, errProviderData
}

// TRON addresses are Base58Check encodings of 0x41 followed by 20 bytes.
func validTronAddress(s string) bool {
	const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	if len(s) != 34 || s[0] != 'T' {
		return false
	}
	n, base, digit := new(big.Int), big.NewInt(58), new(big.Int)
	for _, c := range s {
		i := strings.IndexRune(alphabet, c)
		if i < 0 {
			return false
		}
		n.Mul(n, base).Add(n, digit.SetInt64(int64(i)))
	}
	data := n.Bytes()
	if len(data) != 25 || data[0] != 0x41 {
		return false
	}
	h := sha256.Sum256(data[:21])
	h = sha256.Sum256(h[:])
	return hmac.Equal(data[21:], h[:4])
}
