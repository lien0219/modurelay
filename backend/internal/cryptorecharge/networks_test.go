package cryptorecharge

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestBEP20SettlementKeepsEveryNativeUnit(t *testing.T) {
	network := networks["bep20"]
	created := time.Now().UTC()
	addr := "0x12345678901234567890123456789012345678ab"
	amount := "25.398765432198765432"
	raw := "25398765432198765432"
	due := decimal.RequireFromString(raw)
	v := cpInvoice{Status: "Completed", Payments: []cpPayment{{
		CurrencyID: network.currency, Address: addr, Expected: amount, Actual: amount, State: "Completed",
		Confirmations: 24, Required: 20, Confirmed: created.Add(2 * time.Minute), Completed: created.Add(3 * time.Minute),
	}}}
	hash := "0x" + strings.Repeat("A", 64)
	payout := cpPayout{SourceCurrencyID: network.currency, DestinationCurrencyID: network.currency, CompletedID: "settled",
		Paid:  []cpPaid{{Hash: hash, PaidAt: created.Add(time.Minute), Amount: cpMoney{CurrencyID: network.currency, Display: amount, Value: json.Number(raw)}}},
		Items: []cpPayoutItem{{Net: cpMoney{CurrencyID: network.currency, Display: "25.398765432198765431", Value: "25398765432198765431"}}},
	}
	receipt, err := cpSettlement(network, v, payout, addr, due, created, created.Add(time.Hour))
	if err != nil || !receipt.units.Equal(due) || receipt.net.String() != "25398765432198765431" || receipt.txHash != strings.Repeat("a", 64) {
		t.Fatalf("valid exact payout: %+v %v", receipt, err)
	}
	payout.Paid[0].Amount.Value = "25398765432198765431"
	if _, err = cpSettlement(network, v, payout, addr, due, created, created.Add(time.Hour)); err == nil {
		t.Fatal("accepted a mismatch of one base unit")
	}
	payout.Paid[0].Amount.Value = json.Number(raw)
	payout.DestinationCurrencyID = networks["erc20"].currency
	if _, err = cpSettlement(network, v, payout, addr, due, created, created.Add(time.Hour)); err == nil {
		t.Fatal("accepted a different settlement network")
	}
}

func TestSolanaIdentifiersRespectBase58LengthAndCase(t *testing.T) {
	n := networks["solana"]
	address := "Es9vMFrzaCERmJfrF4H2FYD4KCoNkY11McCe8BenwNYB"
	if n.address(address) != address || n.address("11111111111111111111111111111111") != "" || n.address(address+"O") != "" {
		t.Fatal("bad Solana address validation")
	}
	hash := "2dy1auGN5gQwQMgMYSXhZsMEGtAumLjUb58fNs6Q1nfwqLZVSc3khixcwFicRoiFtqN46MEgKHSGek8rw4NAoHnS"
	if n.hash(hash) != hash || n.hash(address) != "" {
		t.Fatal("Solana signature must retain case and decode to 64 bytes")
	}
}
