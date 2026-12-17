package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strings"
)

const (
	maxAPIKeyPoolSize = 500_000
	maxAPIKeyFileSize = 64 << 20
	maxAPIKeyLength   = 1024
)

// loadAPIKeyPool reads either one API key from the configured environment
// variable or a protected one-key-per-line file. Secrets are never returned in
// errors, logs, or report configuration.
func loadAPIKeyPool(environmentKey, path string) ([]string, error) {
	if path == "" {
		key := strings.TrimSpace(environmentKey)
		if !validAPIKey(key) {
			return nil, errors.New("gateway_api_key_environment_variable_missing_or_invalid")
		}
		return []string{key}, nil
	}

	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxAPIKeyFileSize {
		return nil, errors.New("api_key_file_requires_a_bounded_regular_file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot_open_api_key_file")
	}
	defer file.Close()
	keys := make([]string, 0, 1024)
	seen := make(map[string]struct{})
	limited := &io.LimitedReader{R: file, N: maxAPIKeyFileSize + 1}
	scanner := bufio.NewScanner(limited)
	scanner.Buffer(make([]byte, 512), maxAPIKeyLength+2)
	for scanner.Scan() {
		key := strings.TrimSpace(scanner.Text())
		if key == "" {
			continue
		}
		if !validAPIKey(key) {
			return nil, errors.New("api_key_file_contains_invalid_entry")
		}
		if _, exists := seen[key]; exists {
			return nil, errors.New("api_key_file_contains_duplicate_credentials")
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
		if len(keys) > maxAPIKeyPoolSize {
			return nil, errors.New("api_key_file_exceeds_maximum_credentials")
		}
	}
	if scanner.Err() != nil || limited.N == 0 {
		return nil, errors.New("cannot_read_api_key_file")
	}
	if len(keys) == 0 {
		return nil, errors.New("api_key_file_contains_no_credentials")
	}
	return keys, nil
}

func validAPIKey(key string) bool {
	if len(key) == 0 || len(key) > maxAPIKeyLength {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < 0x21 || key[i] > 0x7e {
			return false
		}
	}
	return true
}

func validateAPIKeyPool(keys []string, concurrency int) error {
	if len(keys) == 0 || len(keys) > maxAPIKeyPoolSize || concurrency < 1 {
		return errors.New("invalid_api_key_pool_or_concurrency")
	}
	if len(keys) < concurrency {
		return errors.New("unique_user_test_requires_at_least_one_api_key_per_concurrent_request")
	}
	return nil
}

// apiKeyForWorker assigns one stable credential to each generator worker and
// interleaves shard indices so every shard receives a disjoint key range.
func apiKeyForWorker(keys []string, shards, shardIndex, workerIndex int) string {
	if len(keys) == 0 || shards <= 0 || shardIndex < 0 || shardIndex >= shards || workerIndex < 0 {
		return ""
	}
	if len(keys) == 1 {
		return keys[0]
	}
	index := workerIndex*shards + shardIndex
	if index >= len(keys) {
		return "" // Configuration validation prevents silent key reuse.
	}
	return keys[index]
}
