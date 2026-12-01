package cryptorecharge

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestChainProfilesEncryptSanitizeAndBindSecrets(t *testing.T) {
	key := bytes.Repeat([]byte{0x42}, 32)
	p := profile{ProfileSummary: ProfileSummary{ID: uuid.New(), Provider: ProviderCoinPayments, Region: "a"}}
	secrets := profileSecrets{ClientID: cpFixtureClient, ClientSecret: "coinpayments-fixture-secret", MarketKey: "fixture-market"}
	sealed, err := sealProfile(key, p, secrets)
	if err != nil || strings.Contains(sealed, secrets.ClientSecret) || strings.Contains(sealed, secrets.MarketKey) {
		t.Fatalf("secret write: %v", err)
	}
	unsealed, err := openProfile(key, p, sealed)
	if err != nil || unsealed.ClientSecret != secrets.ClientSecret || unsealed.MarketKey != secrets.MarketKey {
		t.Fatalf("unseal: %v", err)
	}
	p.ID = uuid.New()
	if _, err := openProfile(key, p, sealed); err == nil {
		t.Fatal("ciphertext open under wrong profile")
	}
	if _, err := sealProfile(nil, p, secrets); err == nil {
		t.Fatal("ephemeral/nil key must not save")
	}
	public, err := json.Marshal(p.ProfileSummary)
	if err != nil || strings.Contains(string(public), secrets.ClientSecret) || strings.Contains(string(public), secrets.ClientID) {
		t.Fatal("redaction failed")
	}
}

func TestChainProfileInputCannotUseArbitraryHostOrEvasion(t *testing.T) {
	in := ProfileInput{Provider: ProviderCoinPayments, Region: "a", Name: "Store", ClientID: cpFixtureClient, ClientSecret: "fixture-secret", MinCNY: "1.00", MaxCNY: "100.00", DailyCNY: "1000.00", PilotUserIDs: []int64{1}}
	if _, _, err := normalizeProfile(in); err != nil {
		t.Fatal(err)
	}
	in.Region = "https://attacker.invalid"
	if _, _, err := normalizeProfile(in); err == nil {
		t.Fatal("arbitrary domain accepted")
	}
}
