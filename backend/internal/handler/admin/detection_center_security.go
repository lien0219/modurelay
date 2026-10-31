package admin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	detectionAuthAPIKey     = "api_key"
	detectionAuthBearer     = "bearer"
	detectionAuthAzureKey   = "azure_api_key"
	detectionAuthAzureToken = "azure_bearer"
	detectionAuthAWSSigV4   = "aws_sigv4"
	detectionAuthBedrockKey = "bedrock_api_key"
)

type detectionAuthConfig struct {
	APIKey             string
	AuthType           string
	AzureAPIVersion    string
	AzureDeployment    string
	AWSRegion          string
	AWSAccessKeyID     string
	AWSSecretAccessKey string
	AWSSessionToken    string
	BedrockModelID     string
}

func normalizeDetectionAuthConfig(config detectionAuthConfig) (detectionAuthConfig, error) {
	config.APIKey = strings.TrimSpace(config.APIKey)
	config.AuthType = strings.ToLower(strings.TrimSpace(config.AuthType))
	config.AzureAPIVersion = strings.TrimSpace(config.AzureAPIVersion)
	config.AzureDeployment = strings.TrimSpace(config.AzureDeployment)
	config.AWSRegion = strings.TrimSpace(config.AWSRegion)
	config.AWSAccessKeyID = strings.TrimSpace(config.AWSAccessKeyID)
	config.AWSSecretAccessKey = strings.TrimSpace(config.AWSSecretAccessKey)
	config.AWSSessionToken = strings.TrimSpace(config.AWSSessionToken)
	config.BedrockModelID = strings.TrimSpace(config.BedrockModelID)
	if config.AuthType == "" {
		config.AuthType = detectionAuthAPIKey
	}
	switch config.AuthType {
	case detectionAuthAPIKey, detectionAuthBearer, detectionAuthAzureKey, detectionAuthAzureToken, detectionAuthBedrockKey:
		if config.APIKey == "" {
			return detectionAuthConfig{}, errors.New("api_key is required for the selected authentication mode")
		}
	case detectionAuthAWSSigV4:
		if config.AWSAccessKeyID == "" {
			return detectionAuthConfig{}, errors.New("aws_access_key_id is required for aws_sigv4")
		}
		if config.AWSSecretAccessKey == "" {
			return detectionAuthConfig{}, errors.New("aws_secret_access_key is required for aws_sigv4")
		}
		if config.AWSRegion == "" {
			config.AWSRegion = "us-east-1"
		}
	default:
		return detectionAuthConfig{}, fmt.Errorf("unsupported authentication mode: %s", config.AuthType)
	}
	return config, nil
}

func redactDetectionSecrets(value string, secrets ...string) string {
	for _, secret := range secrets {
		secret = strings.TrimSpace(secret)
		if secret == "" {
			continue
		}
		value = strings.ReplaceAll(value, secret, "[REDACTED]")
	}
	return value
}

func readDetectionBody(reader io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		return nil, errors.New("response size limit must be positive")
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("upstream response exceeds %d bytes", maxBytes)
	}
	return data, nil
}

type detectionLimiter struct {
	semaphore chan struct{}
}

func newDetectionLimiter(limit int) *detectionLimiter {
	if limit < 1 {
		limit = 1
	}
	return &detectionLimiter{semaphore: make(chan struct{}, limit)}
}

func (l *detectionLimiter) acquire(ctx context.Context) (func(), error) {
	if l == nil || l.semaphore == nil {
		return func() {}, nil
	}
	select {
	case l.semaphore <- struct{}{}:
		return func() { <-l.semaphore }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

var defaultDetectionLimiter = newDetectionLimiter(4)
