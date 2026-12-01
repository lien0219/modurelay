package cryptorecharge

import (
	"context"
	"testing"
)

func TestCryptoWorkerStartsWithCredentialsEvenWhenEntryAndNewOrdersAreOff(t *testing.T) {
	for _, configured := range []bool{false, true} {
		var opts Options
		if configured {
			opts = Options{OKXAPIKey: "fixture-key", OKXSecret: "fixture-secret", OKXPassphrase: "fixture-passphrase"}
		}
		s := NewService(nil, opts, nil, nil, func(context.Context) (func(), bool) { return nil, false })
		s.Start()
		started := s.done != nil
		s.Stop()
		if started != configured {
			t.Errorf("credentials configured=%t: reconciliation started=%t", configured, started)
		}
	}
}
