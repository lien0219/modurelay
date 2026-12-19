package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAPIKeyPoolAndRejectDuplicateCredentials(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keys.txt")
	if err := os.WriteFile(path, []byte("\n key-a \nkey-b\n"), 0600); err != nil {
		t.Fatal(err)
	}
	keys, err := loadAPIKeyPool("", path)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0] != "key-a" || keys[1] != "key-b" {
		t.Fatalf("unexpected normalized key pool: %#v", keys)
	}
	if err := os.WriteFile(path, []byte("key-a\nkey-a\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAPIKeyPool("", path); err == nil {
		t.Fatal("duplicate API keys must be rejected")
	}
}

func TestAPIKeyPoolSelectionIsDisjointAcrossLoadTestShards(t *testing.T) {
	const shards = 5
	const concurrency = 100_000
	const perShard = concurrency / shards
	keys := make([]string, concurrency)
	for i := range keys {
		keys[i] = fmt.Sprintf("credential-%d", i)
	}
	selected := make(map[string]struct{}, concurrency)
	for shard := 0; shard < shards; shard++ {
		for worker := 0; worker < perShard; worker++ {
			key := apiKeyForWorker(keys, shards, shard, worker)
			if _, exists := selected[key]; exists {
				t.Fatalf("credential reused before all unique users were selected: %q", key)
			}
			selected[key] = struct{}{}
		}
	}
	if len(selected) != concurrency {
		t.Fatalf("selected %d unique credentials; want %d", len(selected), concurrency)
	}
}

func TestValidateAPIKeyPoolRequiresOneCredentialPerConcurrentUser(t *testing.T) {
	if err := validateAPIKeyPool([]string{"a", "b"}, 3); err == nil {
		t.Fatal("short pool must fail before a 3-user uniqueness run")
	}
	if err := validateAPIKeyPool([]string{"a", "b", "c"}, 3); err != nil {
		t.Fatalf("complete pool rejected: %v", err)
	}
}
