package admin

import (
	"encoding/json"
	"math/big"
	"sort"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/gin-gonic/gin"
)

type azureMeterChange struct {
	Key           string     `json:"key"`
	Meter         azureMeter `json:"meter"`
	PreviousPrice string     `json:"previous_price,omitempty"`
	LatestPrice   string     `json:"latest_price,omitempty"`
	Kind          string     `json:"kind"`
}

func azureMeterKey(m azureMeter) string {
	return strings.Join([]string{m.MeterID, m.SKUName, m.Region, m.Unit, m.Currency}, "|")
}

// compareAzureMeters compares identical billing meters. Region, unit and SKU
// remain in the key so unlike SKUs can never be compared as price changes.
func compareAzureMeters(previous, current []azureMeter) []azureMeterChange {
	prior := make(map[string]azureMeter, len(previous))
	fresh := make(map[string]azureMeter, len(current))
	for _, m := range previous {
		prior[azureMeterKey(m)] = m
	}
	for _, m := range current {
		fresh[azureMeterKey(m)] = m
	}
	changes := make([]azureMeterChange, 0)
	for k, m := range fresh {
		old, ok := prior[k]
		if !ok {
			changes = append(changes, azureMeterChange{Key: k, Meter: m, LatestPrice: m.Price, Kind: "new_meter"})
			continue
		}
		a, goodA := new(big.Rat).SetString(old.Price)
		b, goodB := new(big.Rat).SetString(m.Price)
		if !goodA || !goodB {
			continue
		}
		if a.Cmp(b) != 0 {
			changes = append(changes, azureMeterChange{Key: k, Meter: m, PreviousPrice: old.Price, LatestPrice: m.Price, Kind: "price_changed"})
		}
	}
	for k, m := range prior {
		if _, ok := fresh[k]; !ok {
			changes = append(changes, azureMeterChange{Key: k, Meter: m, PreviousPrice: m.Price, Kind: "meter_missing"})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Key < changes[j].Key })
	return changes
}
func (h *OfficialPricingHandler) AzureChanges(c *gin.Context) {
	if h == nil || h.db == nil {
		response.Error(c, 503, "official pricing unavailable")
		return
	}
	rows, err := h.db.QueryContext(c.Request.Context(), `SELECT records FROM official_pricing_snapshots WHERE provider='azure' AND status='structured' ORDER BY id DESC LIMIT 2`)
	if err != nil {
		response.Error(c, 503, "snapshot history unavailable")
		return
	}
	defer func() { _ = rows.Close() }()
	datasets := make([][]azureMeter, 0, 2)
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			response.Error(c, 500, "snapshot read failed")
			return
		}
		var meters []azureMeter
		if err := json.Unmarshal(data, &meters); err != nil {
			response.Error(c, 500, "snapshot decode failed")
			return
		}
		datasets = append(datasets, meters)
	}
	if err := rows.Err(); err != nil {
		response.Error(c, 500, "snapshot iteration failed")
		return
	}
	if len(datasets) < 2 {
		response.Success(c, gin.H{"items": []azureMeterChange{}, "comparable": false, "note": "Two verified Azure meter snapshots required"})
		return
	}
	changes := compareAzureMeters(datasets[1], datasets[0])
	response.Success(c, gin.H{"items": changes, "comparable": true, "total": len(changes)})
}
