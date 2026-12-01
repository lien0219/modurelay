package cryptorecharge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type providerTestTransport func(*http.Request) (*http.Response, error)

func (f providerTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func providerTestResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}
}

func TestCoinGeckoRateRequiresFreshSourceTimestamp(t *testing.T) {
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, body string
		status     int
		want       error
	}{
		{"fresh", fmt.Sprintf(`{"tether":{"cny":6.65104179297,"last_updated_at":%d}}`, now.Unix()-30), 200, nil},
		{"stale", fmt.Sprintf(`{"tether":{"cny":6.65104179297,"last_updated_at":%d}}`, now.Unix()-180), 200, ErrRateUnavailable},
		{"future timestamp", fmt.Sprintf(`{"tether":{"cny":6.65104179297,"last_updated_at":%d}}`, now.Unix()+31), 200, ErrRateUnavailable},
		{"missing timestamp", `{"tether":{"cny":6.65104179297}}`, 200, ErrRateUnavailable},
		{"missing currency", `{"tether":{"last_updated_at":1796029170}}`, 200, errProviderData},
		{"rate limited", `{"status":{"error_code":429}}`, 429, errProviderNetwork},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSources("fixture-market-key", providerCredentials{})
			s.now = func() time.Time { return now }
			s.client.Transport = providerTestTransport(func(r *http.Request) (*http.Response, error) {
				q := r.URL.Query()
				if r.Method != http.MethodGet || r.URL.Host != "api.coingecko.com" || r.URL.Path != "/api/v3/simple/price" ||
					q.Get("ids") != "tether" || q.Get("vs_currencies") != "cny" || q.Get("include_last_updated_at") != "true" ||
					r.Header.Get("x-cg-demo-api-key") != "fixture-market-key" {
					t.Error("unexpected CoinGecko request")
				}
				return providerTestResponse(tc.status, tc.body), nil
			})
			rate, err := s.fetchRate(context.Background())
			if !errors.Is(err, tc.want) {
				t.Fatalf("fetchRate: got %v, want %v", err, tc.want)
			}
			if tc.want == nil && (rate.Rate.String() != "6.65104179297" || !rate.UpdatedAt.Equal(now.Add(-30*time.Second))) {
				t.Fatalf("source changed quote precision or timestamp: %+v", rate)
			}
		})
	}
}

func TestOKXAPIDomainAllowlist(t *testing.T) {
	for _, tc := range []struct {
		host, resolved string
		allowed        bool
	}{
		{"", "https://openapi.okx.com", true},
		{"https://openapi.okx.com", "https://openapi.okx.com", true},
		{"https://www.okx.com", "https://www.okx.com", true},
		{"https://us.okx.com", "https://us.okx.com", true},
		{"https://eea.okx.com", "https://eea.okx.com", true},
		{"https://other.example", "https://other.example", false},
		{"http://openapi.okx.com", "http://openapi.okx.com", false},
	} {
		s := NewService(nil, Options{OKXHost: tc.host, OKXAPIKey: "fixture-key", OKXSecret: "fixture-secret", OKXPassphrase: "fixture-passphrase"}, nil, nil, nil)
		if s.sources.okx.host != tc.resolved || s.canQueryOKX != tc.allowed {
			t.Errorf("config %q resolved to %q (allowed: %t), want %q (allowed: %t)", tc.host, s.sources.okx.host, s.canQueryOKX, tc.resolved, tc.allowed)
		}
	}
}

func TestOKXReadOnlyDepositReconciliationInput(t *testing.T) {
	now := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	creds := providerCredentials{host: "https://openapi.okx.com", key: "fixture-key", secret: "fixture-secret", passphrase: "fixture-passphrase"}
	s := newSources("", creds)
	s.now = func() time.Time { return now }
	const address = "fixture-trc20-address"
	txID := strings.Repeat("a1", 32)
	var paths []string
	s.client.Transport = providerTestTransport(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		if r.Method != http.MethodGet || r.URL.Scheme+"://"+r.URL.Host != creds.host || r.URL.Query().Get("ccy") != "USDT" ||
			r.Header.Get("OK-ACCESS-KEY") != creds.key || r.Header.Get("OK-ACCESS-PASSPHRASE") != creds.passphrase ||
			r.Header.Get("OK-ACCESS-TIMESTAMP") != "2026-11-30T09:00:00.000Z" {
			t.Error("unexpected OKX request method, domain, query or auth headers")
		}
		switch r.URL.Path {
		case "/api/v5/asset/currencies":
			return providerTestResponse(200, `{"code":"0","data":[{"ccy":"USDT","chain":"USDT-ERC20","canDep":true,"minDep":"10"},{"ccy":"USDT","chain":"USDT-TRC20","canDep":true,"minDep":"1"}]}`), nil
		case "/api/v5/asset/deposit-address":
			return providerTestResponse(200, fmt.Sprintf(`{"code":"0","data":[{"ccy":"USDT","chain":"USDT-TRC20","addr":%q}]}`, address)), nil
		case "/api/v5/asset/deposit-history":
			const expectedSignature = "PrrSj/klezedAvURXS/iYEbDM4BwXSRLDSSIOJg7eEE="
			if r.URL.RawQuery != "ccy=USDT&limit=100&type=4" || r.Header.Get("OK-ACCESS-SIGN") != expectedSignature {
				t.Error("deposit history must request on-chain deposits and sign the complete GET path with query")
			}
			ts := now.Add(-time.Second).UnixMilli()
			return providerTestResponse(200, fmt.Sprintf(`{"code":"0","data":[
				{"ccy":"USDT","chain":"USDT-TRC20","to":%q,"depId":"chain-1","txId":%q,"amt":"7.520000","ts":"%d","state":"2","fromWdId":""},
				{"ccy":"USDT","chain":"USDT-TRC20","to":%q,"depId":"internal-1","amt":"7.52","ts":"%d","state":"2","fromWdId":"withdrawal-1"},
				{"ccy":"USDT","chain":"USDT-ERC20","to":%q,"depId":"other-chain","amt":"7.52","ts":"%d","state":"2"}
			]}`, address, txID, ts, address, ts, address, ts)), nil
		default:
			return nil, errors.New("unexpected OKX API call")
		}
	})

	ready, min, err := s.verifiedPool(context.Background(), []string{address})
	if err != nil || !ready || min != 1_000_000 {
		t.Fatalf("bad verification result: %v, %d, %v", ready, min, err)
	}
	receipts, err := s.deposits(context.Background(), map[string]bool{address: true}, time.Time{})
	if err != nil || len(receipts) != 1 {
		t.Fatalf("want only the on-chain receipt, got %v, %v", receipts, err)
	}
	want := deposit{ID: "chain-1", Address: address, TxID: txID, State: "2", Units: 7_520_000, Time: now.Add(-time.Second)}
	if got := receipts[0]; got != want {
		t.Fatalf("receipt changed: got %+v, want %+v", got, want)
	}
	if len(paths) != 3 {
		t.Fatalf("unexpected upstream paths: %v", paths)
	}
}

func TestOKXHistoryOverlapsTheMillisecondAndStopsAtOrderCutoff(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	cutoff := now.Add(-time.Minute)
	wallet := "fixture-address"
	receipt := func(id, tx string, at time.Time) historyItem {
		return historyItem{Asset: Asset, Chain: Network, Address: wallet, Amount: "7.52", ID: id,
			TxID: strings.Repeat(tx, 64), Timestamp: fmt.Sprint(at.UnixMilli()), State: "2"}
	}
	boundary := receipt("boundary-a", "a", cutoff)
	other := receipt("boundary-b", "b", cutoff)
	older := receipt("older-than-order", "c", cutoff.Add(-time.Millisecond))
	for _, disagree := range []bool{false, true} {
		s := newSources("", providerCredentials{host: "https://openapi.okx.com"})
		s.now, s.pagePause = func() time.Time { return now }, 0
		reads := 0
		s.client.Transport = providerTestTransport(func(req *http.Request) (*http.Response, error) {
			reads++
			q := req.URL.Query()
			var page []historyItem
			switch reads {
			case 1:
				if q.Get("after") != "" || q.Get("before") != "" {
					t.Error("must start with the newest page")
				}
				for i := historyPageSize - 1; i > 0; i-- {
					page = append(page, historyItem{Timestamp: fmt.Sprint(cutoff.Add(time.Duration(i) * time.Millisecond).UnixMilli())})
				}
				page = append(page, boundary)
			case 2:
				if q.Get("after") != fmt.Sprint(cutoff.UnixMilli()+1) {
					t.Error("must overlap the entire last millisecond")
				}
				repeated := boundary
				if disagree {
					repeated.Amount = "6.52"
				}
				page = []historyItem{repeated, other, older}
			default:
				return nil, errors.New("unexpected additional history page")
			}
			var data strings.Builder
			// Marshal below in the fixture transport, not in the production path.
			if err := json.NewEncoder(&data).Encode(map[string]any{"code": "0", "data": page}); err != nil {
				return nil, err
			}
			return providerTestResponse(200, data.String()), nil
		})
		deposits, err := s.deposits(t.Context(), map[string]bool{wallet: true}, cutoff)
		if disagree {
			if !errors.Is(err, errProviderData) || len(deposits) != 0 {
				t.Fatalf("conflicting repeated receipt: %v, %v", deposits, err)
			}
		} else if err != nil || len(deposits) != 2 || deposits[0].ID != boundary.ID || deposits[1].ID != other.ID {
			t.Fatalf("want both boundary receipts, with one deduplicated and no pre-cutoff receipt: %v, %v", deposits, err)
		}
		if reads != 2 {
			t.Fatalf("history pages=%d, want 2", reads)
		}
	}
}
