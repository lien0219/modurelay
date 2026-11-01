package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// BedrockSigner 使用 AWS SigV4 对 Bedrock 请求签名
type BedrockSigner struct {
	credentials aws.Credentials
	region      string
	signer      *v4.Signer
}

// NewBedrockSigner 创建 BedrockSigner
func NewBedrockSigner(accessKeyID, secretAccessKey, sessionToken, region string) *BedrockSigner {
	return &BedrockSigner{
		credentials: aws.Credentials{
			AccessKeyID:     accessKeyID,
			SecretAccessKey: secretAccessKey,
			SessionToken:    sessionToken,
		},
		region: region,
		signer: v4.NewSigner(),
	}
}

// NewBedrockSignerFromAccount 从 Account 凭证创建 BedrockSigner
func NewBedrockSignerFromAccount(account *Account) (*BedrockSigner, error) {
	accessKeyID := account.GetCredential("aws_access_key_id")
	if accessKeyID == "" {
		return nil, fmt.Errorf("aws_access_key_id not found in credentials")
	}
	secretAccessKey := account.GetCredential("aws_secret_access_key")
	if secretAccessKey == "" {
		return nil, fmt.Errorf("aws_secret_access_key not found in credentials")
	}
	region := account.GetCredential("aws_region")
	if region == "" {
		region = defaultBedrockRegion
	}
	sessionToken := account.GetCredential("aws_session_token") // 可选

	return NewBedrockSigner(accessKeyID, secretAccessKey, sessionToken, region), nil
}

// SignRequest 对 HTTP 请求进行 SigV4 签名
// 重要约束：调用此方法前，req 应只包含 AWS 相关的 header（如 Content-Type、Accept）。
// 非 AWS header（如 anthropic-beta）会参与签名计算，如果 Bedrock 服务端不识别这些 header，
// 签名验证可能失败。litellm 通过 _filter_headers_for_aws_signature 实现头过滤，
// 当前实现中 buildUpstreamRequestBedrock 仅设置了 Content-Type 和 Accept，因此是安全的。
func (s *BedrockSigner) SignRequest(ctx context.Context, req *http.Request, body []byte) error {
	return s.SignRequestForService(ctx, req, body, "bedrock")
}

// SignRequestForService signs a request with the AWS SigV4 signing name used
// by the target service. Bedrock Runtime uses "bedrock" while the separate
// Bedrock Mantle endpoint uses "bedrock-mantle". Keeping the service name
// explicit prevents a valid Runtime signature from being replayed against a
// Mantle endpoint and lets callers verify the exact endpoint contract.
func (s *BedrockSigner) SignRequestForService(ctx context.Context, req *http.Request, body []byte, serviceName string) error {
	if s == nil || s.signer == nil {
		return fmt.Errorf("bedrock signer is unavailable")
	}
	serviceName = strings.TrimSpace(serviceName)
	if serviceName == "" {
		return fmt.Errorf("bedrock signing service is required")
	}
	payloadHash := sha256Hash(body)
	return s.signer.SignHTTP(ctx, s.credentials, req, payloadHash, serviceName, s.region, time.Now())
}

// CallerIdentity performs the explicitly authorized AWS-side identity check.
// It uses only the credentials supplied to this signer and never returns
// secret material. A successful response is authoritative caller evidence;
// it does not by itself prove that an arbitrary proxy endpoint is Bedrock.
func (s *BedrockSigner) CallerIdentity(ctx context.Context) (accountID, arn string, err error) {
	if s == nil || s.credentials.AccessKeyID == "" || s.credentials.SecretAccessKey == "" {
		return "", "", fmt.Errorf("bedrock signer credentials are unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cfg, err := awsconfig.LoadDefaultConfig(checkCtx,
		awsconfig.WithRegion(s.region),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(
			s.credentials.AccessKeyID,
			s.credentials.SecretAccessKey,
			s.credentials.SessionToken,
		)),
	)
	if err != nil {
		return "", "", fmt.Errorf("load AWS identity config: %w", err)
	}
	client := sts.NewFromConfig(cfg, func(options *sts.Options) {
		options.RetryMaxAttempts = 1
	})
	identity, err := client.GetCallerIdentity(checkCtx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return "", "", fmt.Errorf("AWS GetCallerIdentity failed: %w", err)
	}
	if identity.Account == nil || identity.Arn == nil || *identity.Account == "" || *identity.Arn == "" {
		return "", "", fmt.Errorf("AWS GetCallerIdentity returned incomplete identity")
	}
	return *identity.Account, *identity.Arn, nil
}

func sha256Hash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
