package admin

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Azure official Retail Prices API has structured, paginated, region-specific
// retail meter rates. They must NOT be mapped to per-token platform billing
// without validated meter/model/unit/region semantics.
type azureRetailPage struct {
	Items []struct {
		MeterID       string      `json:"meterId"`
		MeterName     string      `json:"meterName"`
		ProductName   string      `json:"productName"`
		SKUName       string      `json:"skuName"`
		Region        string      `json:"armRegionName"`
		Currency      string      `json:"currencyCode"`
		Unit          string      `json:"unitOfMeasure"`
		EffectiveDate string      `json:"effectiveStartDate"`
		PriceType     string      `json:"type"`
		RetailPrice   json.Number `json:"retailPrice"`
	} `json:"Items"`
	NextPageLink string `json:"NextPageLink"`
}
type azureMeter struct {
	MeterID       string `json:"meter_id"`
	MeterName     string `json:"meter_name"`
	ProductName   string `json:"product_name"`
	SKUName       string `json:"sku_name"`
	Region        string `json:"region"`
	Currency      string `json:"currency"`
	Unit          string `json:"unit"`
	EffectiveDate string `json:"effective_date"`
	Price         string `json:"price"`
}

func (h *OfficialPricingHandler) refreshAzure(ctx context.Context) (string, string, error) {
	if h == nil || h.db == nil {
		return "", "", errors.New("missing store")
	}
	q := url.Values{}
	q.Set("$filter", "contains(productName,'Azure OpenAI') and priceType eq 'Consumption'")
	q.Set("api-version", "2023-01-01-preview")
	next := "https://prices.azure.com/api/retail/prices?" + q.Encode()
	selected := make(map[string]azureMeter, 1000)
	now := time.Now().UTC()
	digest := sha256.New()
	const maxPages = 40 // Explicitly partial when more pages exist; do not imply complete model coverage.
	for pageNumber := 0; pageNumber < maxPages && next != ""; pageNumber++ {
		parsed, err := url.Parse(next)
		if err != nil || parsed.Scheme != "https" || !strings.EqualFold(parsed.Hostname(), "prices.azure.com") || parsed.Path != "/api/retail/prices" || parsed.User != nil {
			return "", "", errors.New("azure API pagination host/path rejected")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, next, nil)
		if err != nil {
			return "", "", err
		}
		resp, err := h.client.Do(req)
		if err != nil {
			return "", "", err
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if readErr != nil || resp.StatusCode != 200 {
			return "", "", fmt.Errorf("azure price request failed: status %d", resp.StatusCode)
		}
		_, _ = digest.Write(data)
		var payload azureRetailPage
		dec := json.NewDecoder(strings.NewReader(string(data)))
		dec.UseNumber()
		if err := dec.Decode(&payload); err != nil {
			return "", "", err
		}
		for _, item := range payload.Items {
			if item.MeterID == "" || item.Unit == "" || item.Currency != "USD" || item.EffectiveDate == "" || item.RetailPrice == "" {
				continue
			}
			amount, err := strconv.ParseFloat(item.RetailPrice.String(), 64)
			if err != nil || amount < 0 {
				continue
			}
			effective, parseErr := time.Parse(time.RFC3339, item.EffectiveDate)
			if parseErr != nil {
				effective, parseErr = time.Parse("2006-01-02T15:04:05", item.EffectiveDate)
			}
			if parseErr != nil {
				effective, parseErr = time.Parse("2006-01-02", item.EffectiveDate)
			}
			if parseErr != nil || effective.After(now) {
				continue
			}
			m := azureMeter{MeterID: item.MeterID, MeterName: item.MeterName, ProductName: item.ProductName, SKUName: item.SKUName,
				Region: item.Region, Currency: item.Currency, Unit: item.Unit, EffectiveDate: item.EffectiveDate, Price: item.RetailPrice.String()}
			key := azureMeterKey(m)
			if old, found := selected[key]; !found || m.EffectiveDate > old.EffectiveDate {
				selected[key] = m
			}
		}
		next = payload.NextPageLink
		if pageNumber == maxPages-1 && next != "" {
			return "", "", errors.New("azure pricing response exceeded page budget: refusing incomplete snapshot")
		}
	}
	if len(selected) == 0 {
		return "", "", errors.New("azure returned no validated retail meters")
	}
	keys := make([]string, 0, len(selected))
	for key := range selected {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	meters := make([]azureMeter, 0, len(keys))
	for _, key := range keys {
		meters = append(meters, selected[key])
	}
	blob, err := json.Marshal(meters)
	if err != nil {
		return "", "", err
	}
	fingerprint := hex.EncodeToString(digest.Sum(nil))
	_, err = h.db.ExecContext(ctx, `INSERT INTO official_pricing_snapshots(provider,source_url,source_sha256,status,records) VALUES($1,$2,$3,$4,$5::jsonb)`,
		"azure", "https://prices.azure.com/api/retail/prices", fingerprint, "structured", string(blob))
	if err != nil {
		return "", "", err
	}
	return "structured", fingerprint, nil
}
func (h *OfficialPricingHandler) AzureMeters(c *gin.Context) {
	if h == nil || h.db == nil {
		response.Error(c, 503, "official pricing unavailable")
		return
	}
	var data []byte
	var checked string
	err := h.db.QueryRowContext(c.Request.Context(), `SELECT records,checked_at::text FROM official_pricing_snapshots WHERE provider='azure' AND status='structured' ORDER BY id DESC LIMIT 1`).Scan(&data, &checked)
	if errors.Is(err, sql.ErrNoRows) {
		response.Success(c, gin.H{"items": []azureMeter{}, "checked_at": nil})
		return
	}
	if err != nil {
		response.Error(c, 503, "Azure snapshot unavailable")
		return
	}
	var records []azureMeter
	if json.Unmarshal(data, &records) != nil {
		response.Error(c, 500, "invalid Azure snapshot")
		return
	}
	response.Success(c, gin.H{"items": records, "checked_at": checked, "note": "Raw retail meters; model and region billing mapping not automatically verified"})
}
