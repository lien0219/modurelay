package cryptorecharge

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const cpCNY = "4373"
const cpInvoices = "/api/v2/merchant/invoices"
const cpTimestamp = "2006-01-02T15:04:05"

var (
	errNoInvoice        = errors.New("no matching merchant invoice yet")
	errCPInvoiceMissing = errors.New("merchant invoice lookup returned not found")
	errCPPayoutMissing  = errors.New("merchant payout lookup returned not found")
)

type cpHTTPError struct{ status int }

func (e cpHTTPError) Error() string { return fmt.Sprintf("%s (HTTP %d)", errProviderNetwork, e.status) }
func (e cpHTTPError) Unwrap() error { return errProviderNetwork }

type coinPayments struct {
	host, clientID, secret string
	client                 *http.Client
	now                    func() time.Time
}

func coinPaymentsHost(instance string) string {
	switch instance {
	case "a", "b", "c":
		return "https://" + instance + "-api.coinpayments.net"
	default:
		return ""
	}
}

func coinPaymentsSignature(method, endpoint, clientID, timestamp, secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = io.WriteString(mac, "\ufeff"+method+endpoint+clientID+timestamp)
	_, _ = mac.Write(payload)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (c coinPayments) request(ctx context.Context, method, path string, query url.Values, body any, out any) error {
	if c.host == "" || c.clientID == "" || c.secret == "" {
		return ErrNotReady
	}
	endpoint := c.host + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	var payload []byte
	var reader io.Reader
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return errProviderData
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return errProviderNetwork
	}
	stamp := c.now().UTC().Format(cpTimestamp)
	req.Header.Set("Accept", "application/json")
	if len(payload) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-CoinPayments-Client", c.clientID)
	req.Header.Set("X-CoinPayments-Timestamp", stamp)
	req.Header.Set("X-CoinPayments-Signature", coinPaymentsSignature(method, req.URL.String(), c.clientID, stamp, c.secret, payload))
	// Do not return a response body, request URL, or http.Client error to logs.
	resp, err := c.client.Do(req)
	if err != nil {
		return errProviderNetwork
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return cpHTTPError{status: resp.StatusCode}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxProviderBody+1))
	if err != nil || len(raw) > maxProviderBody || json.Unmarshal(raw, out) != nil {
		return errProviderData
	}
	return nil
}

type cpCurrency struct {
	ID                string   `json:"id"`
	Status            string   `json:"status"`
	DecimalPlaces     int      `json:"decimalPlaces"`
	Capabilities      []string `json:"capabilities"`
	EnabledForPayment *bool    `json:"isEnabledForPayment"`
}

type cpMerchantCurrency struct {
	Currency       cpCurrency `json:"currency"`
	SwitcherStatus string     `json:"switcherStatus"`
	Payout         []struct {
		CurrencyID string `json:"currencyId"`
	} `json:"payoutConfigurations"`
}

func (c coinPayments) verify(ctx context.Context, codes []string) error {
	var currencies struct {
		Items []cpMerchantCurrency `json:"items"`
	}
	if err := c.request(ctx, http.MethodGet, "/api/v1/merchant/currencies", nil, nil, &currencies); err != nil {
		return err
	}
	for _, code := range codes {
		n := networks[code]
		i := slices.IndexFunc(currencies.Items, func(entry cpMerchantCurrency) bool { return entry.Currency.ID == n.currency })
		if i < 0 {
			return ErrNetworkUnavailable
		}
		entry := currencies.Items[i]
		if !strings.EqualFold(entry.SwitcherStatus, "enabled") || entry.Currency.DecimalPlaces != int(n.decimals) ||
			!strings.EqualFold(entry.Currency.Status, "active") || !slices.Contains(entry.Currency.Capabilities, "payments") ||
			(entry.Currency.EnabledForPayment != nil && !*entry.Currency.EnabledForPayment) {
			return ErrNetworkUnavailable
		}
		for _, dest := range entry.Payout {
			if dest.CurrencyID != n.currency {
				return ErrNetworkUnavailable
			}
		}
	}
	var list struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := c.request(ctx, http.MethodGet, cpInvoices, url.Values{"limit": {"1"}}, nil, &list); err != nil {
		return err
	}
	if list.Items == nil || len(list.Items) > 1 {
		return errProviderData
	}
	return nil
}

type cpInvoiceAmount struct {
	Total string `json:"total"`
}
type cpPayment struct {
	CurrencyID    string    `json:"paymentCurrencyId"`
	Address       string    `json:"paymentAddress"`
	Expected      string    `json:"expectedAmount"`
	Actual        string    `json:"actualAmount"`
	State         string    `json:"state"`
	Active        bool      `json:"isActive"`
	Confirmed     time.Time `json:"confirmedAt"`
	Completed     time.Time `json:"completedAt"`
	Confirmations int       `json:"confirmations"`
	Required      int       `json:"requiredConfirmations"`
}
type cpInvoice struct {
	ID            string          `json:"id"`
	PO            string          `json:"poNumber"`
	Integration   string          `json:"merchantClientId"`
	Status        string          `json:"status"`
	Created       time.Time       `json:"created"`
	PaymentExpiry time.Time       `json:"expires"`
	Currency      cpCurrency      `json:"currency"`
	Amount        cpInvoiceAmount `json:"amount"`
	Payments      []cpPayment     `json:"payments"`
}

func (c coinPayments) create(ctx context.Context, order uuid.UUID, payableCents int64, refundEmail string, network paymentNetwork) (uuid.UUID, error) {
	text := centsText(payableCents)
	// CNY is the invoice denomination; the exact USDT amount is established
	// by the signed invoice read before publishing the payment instructions.
	body := map[string]any{
		"currency": cpCNY, "clientId": c.clientID, "invoiceId": order.String(), "poNumber": order.String(),
		"items":   []any{map[string]any{"name": "ModuRelay API balance recharge", "quantity": map[string]int{"value": 1, "type": 2}, "amount": text}},
		"amount":  map[string]any{"breakdown": map[string]string{"subtotal": text}, "total": text},
		"payment": map[string]string{"refundEmail": refundEmail, "paymentCurrency": network.currency},
	}
	var result struct {
		Invoices []struct {
			ID string `json:"id"`
		} `json:"invoices"`
	}
	if err := c.request(ctx, http.MethodPost, cpInvoices, nil, body, &result); err != nil {
		return uuid.Nil, err
	}
	if len(result.Invoices) != 1 {
		return uuid.Nil, errProviderData
	}
	id, err := uuid.Parse(result.Invoices[0].ID)
	if err != nil || id == uuid.Nil {
		return uuid.Nil, errProviderData
	}
	return id, nil
}

func (c coinPayments) invoice(ctx context.Context, id uuid.UUID) (cpInvoice, error) {
	var invoice cpInvoice
	err := c.request(ctx, http.MethodGet, cpInvoices+"/"+id.String(), url.Values{"include_full_details": {"true"}}, nil, &invoice)
	var status cpHTTPError
	if errors.As(err, &status) && status.status == http.StatusNotFound {
		return cpInvoice{}, fmt.Errorf("%w: %w", errCPInvoiceMissing, err)
	}
	return invoice, err
}

// recoverInvoice never replays an indeterminate POST. List search is not an
// exact lookup or a uniqueness guarantee. Require one exact candidate and
// then use the direct authenticated detail request to validate it.
func (c coinPayments) recoverInvoice(ctx context.Context, order uuid.UUID, created time.Time) (uuid.UUID, error) {
	const take, maxPages = 50, 5
	query := url.Values{"q": {order.String()}, "integration": {c.clientID}, "limit": {strconv.Itoa(take)}, "from": {created.Add(-time.Minute).UTC().Format(time.RFC3339)}}
	var id uuid.UUID
	seen := make(map[string]bool, maxPages)
	for range maxPages {
		var page struct {
			Items  []cpInvoice     `json:"items"`
			Paging json.RawMessage `json:"paging"`
		}
		if err := c.request(ctx, http.MethodGet, cpInvoices, query, nil, &page); err != nil {
			return uuid.Nil, err
		}
		if page.Items == nil || len(page.Items) > take {
			return uuid.Nil, errProviderData
		}
		for _, v := range page.Items {
			if v.PO != order.String() {
				continue
			}
			candidate, err := uuid.Parse(v.ID)
			if err != nil || candidate == uuid.Nil || id != uuid.Nil || v.Integration != c.clientID {
				return uuid.Nil, errProviderData
			}
			id = candidate
		}
		cursor, err := cpAfterCursor(page.Paging)
		if err != nil {
			return uuid.Nil, err
		}
		if cursor == "" {
			if len(page.Items) == take {
				return uuid.Nil, errProviderData
			}
			if id == uuid.Nil {
				return id, errNoInvoice
			}
			return id, nil
		}
		if seen[cursor] {
			return uuid.Nil, errProviderData
		}
		seen[cursor] = true
		query.Set("after", cursor)
	}
	return uuid.Nil, errProviderData
}

func cpAfterCursor(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return "", nil
	}
	var pg map[string]json.RawMessage
	if json.Unmarshal(raw, &pg) != nil {
		return "", errProviderData
	}
	next, ok := pg["after"]
	if !ok {
		if len(pg) == 0 {
			return "", nil
		}
		// Do not treat unrecognized nonempty pagination metadata as the end.
		return "", errProviderData
	}
	var cursor string
	if json.Unmarshal(next, &cursor) != nil || !boundedSecret(cursor, 512, false) {
		return "", errProviderData
	}
	return cursor, nil
}

func validateCPInvoice(v cpInvoice, client string, localID, invoiceID uuid.UUID, cents int64, created time.Time) error {
	amt, err := parseUnits(v.Amount.Total, 2)
	if err != nil || amt != cents || v.Currency.ID != cpCNY || v.PO != localID.String() || v.ID != invoiceID.String() ||
		v.Integration != client || v.Created.IsZero() || v.Created.Before(created.Add(-30*time.Second)) || v.Created.After(created.Add(orderTTL)) {
		return errProviderData
	}
	return nil
}

func (c coinPayments) expiry(ctx context.Context, id uuid.UUID, network paymentNetwork) (time.Time, error) {
	// Status (not the address-generation endpoint) cannot allocate a fresh
	// payment address. The merchant invoice is the authority for the address.
	var response struct {
		Expires time.Time `json:"expires"`
	}
	err := c.request(ctx, http.MethodGet, "/api/v1/invoices/"+id.String()+"/payment-currencies/"+network.currency+"/status", nil, nil, &response)
	if err == nil && response.Expires.IsZero() {
		err = errProviderData
	}
	return response.Expires, err
}

type cpMoney struct {
	CurrencyID string      `json:"currencyId"`
	Display    string      `json:"displayValue"`
	Value      json.Number `json:"value"`
}

func (m cpMoney) units(n paymentNetwork) (decimal.Decimal, error) {
	if m.CurrencyID != n.currency {
		return decimal.Zero, errProviderData
	}
	if m.Value == "" {
		return n.units(m.Display)
	}
	if !nativeInteger.MatchString(string(m.Value)) {
		return decimal.Zero, errProviderData
	}
	value, err := decimal.NewFromString(string(m.Value))
	if err != nil || !value.IsPositive() {
		return decimal.Zero, errProviderData
	}
	if m.Display != "" {
		display, err := n.units(m.Display)
		if err != nil || !display.Equal(value) {
			return decimal.Zero, errProviderData
		}
	}
	return value, nil
}

type cpPaid struct {
	Hash   string    `json:"hash"`
	Amount cpMoney   `json:"amount"`
	PaidAt time.Time `json:"paidDate"`
}
type cpPayoutItem struct {
	Net cpMoney `json:"payoutAmount"`
}
type cpPayout struct {
	Paid                  []cpPaid       `json:"paidTransactions"`
	SourceCurrencyID      string         `json:"sourceCurrencyId"`
	DestinationCurrencyID string         `json:"destinationCurrencyId"`
	CompletedID           string         `json:"completedTxId"`
	Conversion            bool           `json:"isConversion"`
	ErrorCode             int            `json:"settlementModeErrorCode"`
	Items                 []cpPayoutItem `json:"items"`
}

func (c coinPayments) payout(ctx context.Context, id uuid.UUID) (cpPayout, error) {
	var p cpPayout
	err := c.request(ctx, http.MethodGet, cpInvoices+"/"+id.String()+"/payouts", nil, nil, &p)
	var status cpHTTPError
	if errors.As(err, &status) && status.status == http.StatusNotFound {
		return cpPayout{}, fmt.Errorf("%w: %w", errCPPayoutMissing, err)
	}
	return p, err
}

type merchantReceipt struct {
	txHash     string
	units, net decimal.Decimal
	received   time.Time
}

func cpSettlement(n paymentNetwork, i cpInvoice, p cpPayout, address string, units decimal.Decimal, created, expiry time.Time) (merchantReceipt, error) {
	if !strings.EqualFold(i.Status, "completed") || len(i.Payments) != 1 || len(p.Paid) != 1 || len(p.Items) != 1 ||
		p.Conversion || p.ErrorCode != 0 || p.CompletedID == "" || p.SourceCurrencyID != n.currency || p.DestinationCurrencyID != n.currency {
		return merchantReceipt{}, errProviderData
	}
	v, d := i.Payments[0], p.Paid[0]
	expected, e1 := n.units(v.Expected)
	actual, e2 := n.units(v.Actual)
	gross, e3 := d.Amount.units(n)
	net, e4 := p.Items[0].Net.units(n)
	hash := n.hash(d.Hash)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || !expected.Equal(units) || !actual.Equal(units) || !gross.Equal(units) || net.GreaterThan(gross) ||
		v.CurrencyID != n.currency || address == "" || n.address(v.Address) != address || !strings.EqualFold(v.State, "completed") ||
		v.Required <= 0 || v.Confirmations < v.Required || hash == "" || d.PaidAt.Before(created) || !d.PaidAt.Before(expiry) ||
		v.Confirmed.Before(d.PaidAt) || v.Completed.Before(v.Confirmed) {
		return merchantReceipt{}, errProviderData
	}
	return merchantReceipt{txHash: hash, units: gross, net: net, received: d.PaidAt}, nil
}
