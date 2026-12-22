//go:build wireinject
// +build wireinject

package main

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/cryptorecharge"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/securityaudit"
	"github.com/Wei-Shaw/sub2api/internal/server"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/google/wire"
	"github.com/redis/go-redis/v9"
)

type AppLifecycle struct {
	// StopBackground stops periodic schedulers and queue consumers immediately when
	// a retiring worker begins draining, while keeping request-serving dependencies
	// (DB, Redis, usage/billing worker pools, audit sinks) alive until all streams end.
	StopBackground func()
	Cleanup        func(context.Context) error
}

type Application struct {
	Server           *http.Server
	PromptAudit      *securityaudit.PromptService
	PluginManager    *service.PluginManager
	GatewayAdmission *service.GatewayAdmission
	Lifecycle        *AppLifecycle
	Cleanup          func(context.Context) error
}

func initializeApplication(ctx context.Context, buildInfo handler.BuildInfo) (*Application, error) {
	wire.Build(
		// Infrastructure layer ProviderSets
		config.ProviderSet,

		// Business layer ProviderSets
		repository.ProviderSet,
		service.ProviderSet,
		securityaudit.ProviderSet,
		payment.ProviderSet,
		middleware.ProviderSet,
		handler.ProviderSet,

		// Server layer ProviderSet
		server.ProviderSet,

		// Privacy client factory for OpenAI training opt-out
		providePrivacyClientFactory,

		// BuildInfo provider
		provideServiceBuildInfo,
		providePluginHostInfo,

		// Lifecycle and cleanup function providers
		provideAppLifecycle,
		provideCleanupFromLifecycle,

		// Application struct
		wire.Struct(new(Application), "Server", "PromptAudit", "PluginManager", "GatewayAdmission", "Lifecycle", "Cleanup"),
	)
	return nil, nil
}

func providePrivacyClientFactory() service.PrivacyClientFactory {
	return repository.CreatePrivacyReqClient
}

func provideServiceBuildInfo(buildInfo handler.BuildInfo) service.BuildInfo {
	return service.BuildInfo{
		Version:        buildInfo.Version,
		BuildType:      buildInfo.BuildType,
		DeploymentMode: buildInfo.DeploymentMode,
	}
}

func providePluginHostInfo(buildInfo handler.BuildInfo) service.PluginHostInfo {
	return service.PluginHostInfo{
		Version:   buildInfo.Version,
		BuildType: buildInfo.BuildType,
	}
}

func provideCleanupFromLifecycle(lifecycle *AppLifecycle) func(context.Context) error {
	return lifecycle.Cleanup
}

func provideAppLifecycle(
	entClient *ent.Client,
	rdb redis.UniversalClient,
	opsMetricsCollector *service.OpsMetricsCollector,
	concurrencyService *service.ConcurrencyService,
	opsAggregation *service.OpsAggregationService,
	opsAlertEvaluator *service.OpsAlertEvaluatorService,
	opsCleanup *service.OpsCleanupService,
	opsScheduledReport *service.OpsScheduledReportService,
	opsSystemLogSink *service.OpsSystemLogSink,
	opsService *service.OpsService,
	opsIngressReject *service.OpsIngressRejectAggregator,
	apiKeyService *service.APIKeyService,
	contentModerationService *service.ContentModerationService,
	groupWhitelist *service.GroupWhitelistService,
	authCacheInvalidationWorker *service.AuthCacheInvalidationWorker,
	schedulerSnapshot *service.SchedulerSnapshotService,
	tokenRefresh *service.TokenRefreshService,
	accountExpiry *service.AccountExpiryService,
	cnProviderBalanceCheck *service.CNProviderBalanceCheckService,
	codexVersionSync *service.OpenAICodexVersionSyncService,
	claudeCodeVersionSync *service.ClaudeCodeVersionSyncService,
	proxyExpiry *service.ProxyExpiryService,
	subscriptionExpiry *service.SubscriptionExpiryService,
	usageCleanup *service.UsageCleanupService,
	idempotencyCleanup *service.IdempotencyCleanupService,
	geminiCachedContent *service.GeminiCachedContentService,
	batchImageCleanup *service.BatchImageCleanupService,
	canvasService *service.CanvasService,
	batchImageWorker *service.BatchImageWorkerRuntime,
	pricing *service.PricingService,
	emailQueue *service.EmailQueueService,
	emailVerificationWorker *service.EmailVerificationWorker,
	billingCache *service.BillingCacheService,
	usageRecordWorkerPool *service.UsageRecordWorkerPool,
	usageBillingLanes *service.UsageBillingLaneCombiner,
	balanceNotify *service.BalanceNotifyService,
	digestSessions *service.DigestSessionStore,
	subscriptionService *service.SubscriptionService,
	oauth *service.OAuthService,
	openaiOAuth *service.OpenAIOAuthService,
	geminiOAuth *service.GeminiOAuthService,
	antigravityOAuth *service.AntigravityOAuthService,
	grokOAuth *service.GrokOAuthService,
	openAIGateway *service.OpenAIGatewayService,
	scheduledTestRunner *service.ScheduledTestRunnerService,
	backupSvc *service.BackupService,
	paymentOrderExpiry *service.PaymentOrderExpiryService,
	cryptoRecharge *cryptorecharge.Service,
	channelMonitorRunner *service.ChannelMonitorRunner,
	channelMonitorV2Aggregator *service.ChannelMonitorV2Aggregator,
	quotaFlusher *service.UserPlatformQuotaUsageFlusher,
	upstreamBillingProbe *service.UpstreamBillingProbeService,
	ollamaCloudUsage *service.OllamaCloudUsageService,
	opencodeGoUsage *service.OpenCodeGoUsageService,
	auditLog *service.AuditLogService,
	openAIAutoReset *service.OpenAIQuotaAutoResetService,
	promptAudit *securityaudit.PromptService,
	pluginManager *service.PluginManager,
	settingService *service.SettingService,
) *AppLifecycle {
	// Timers and consumers hand over to the replacement worker immediately.
	background := []cleanupStep{
		{"OpenAIQuotaAutoResetService", func() error {
			if openAIAutoReset != nil {
				openAIAutoReset.Stop()
			}
			return nil
		}},
		{"OpsScheduledReportService", func() error {
			if opsScheduledReport != nil {
				opsScheduledReport.Stop()
			}
			return nil
		}},
		{"OpsCleanupService", func() error {
			if opsCleanup != nil {
				opsCleanup.Stop()
			}
			return nil
		}},
		{"OpsAlertEvaluatorService", func() error {
			if opsAlertEvaluator != nil {
				opsAlertEvaluator.Stop()
			}
			return nil
		}},
		{"OpsAggregationService", func() error {
			if opsAggregation != nil {
				opsAggregation.Stop()
			}
			return nil
		}},
		{"UsageCleanupService", func() error {
			if usageCleanup != nil {
				usageCleanup.Stop()
			}
			return nil
		}},
		{"IdempotencyCleanupService", func() error {
			if idempotencyCleanup != nil {
				idempotencyCleanup.Stop()
			}
			return nil
		}},
		{"BatchImageCleanupService", func() error {
			if batchImageCleanup != nil {
				batchImageCleanup.Stop()
			}
			return nil
		}},
		{"CanvasAssetCleanupService", func() error {
			if canvasService != nil {
				canvasService.StopCleanup()
			}
			return nil
		}},
		{"BatchImageWorkerRuntime", func() error {
			if batchImageWorker != nil {
				batchImageWorker.Stop()
			}
			return nil
		}},
		{"AccountExpiryService", func() error {
			accountExpiry.Stop()
			return nil
		}},
		{"CNProviderBalanceCheckService", func() error {
			if cnProviderBalanceCheck != nil {
				cnProviderBalanceCheck.Stop()
			}
			return nil
		}},
		{"OpenAICodexVersionSyncService", func() error {
			codexVersionSync.Stop()
			return nil
		}},
		{"ClaudeCodeVersionSyncService", func() error {
			claudeCodeVersionSync.Stop()
			return nil
		}},
		{"ProxyExpiryService", func() error {
			proxyExpiry.Stop()
			return nil
		}},
		{"SubscriptionExpiryService", func() error {
			subscriptionExpiry.Stop()
			return nil
		}},
		{"EmailVerificationWorker", func() error {
			if emailVerificationWorker != nil {
				emailVerificationWorker.Stop()
			}
			return nil
		}},
		{"ScheduledTestRunnerService", func() error {
			if scheduledTestRunner != nil {
				scheduledTestRunner.Stop()
			}
			return nil
		}},
		{"BackupService", func() error {
			if backupSvc != nil {
				backupSvc.Stop()
			}
			return nil
		}},
		{"CryptoRechargeService", func() error {
			if cryptoRecharge != nil {
				cryptoRecharge.Stop()
			}
			return nil
		}},
		{"PaymentOrderExpiryService", func() error {
			if paymentOrderExpiry != nil {
				paymentOrderExpiry.Stop()
			}
			return nil
		}},
		{"ChannelMonitorV2Aggregator", func() error {
			if channelMonitorV2Aggregator != nil {
				channelMonitorV2Aggregator.Stop()
			}
			return nil
		}},
		{"ChannelMonitorRunner", func() error {
			if channelMonitorRunner != nil {
				channelMonitorRunner.Stop()
			}
			return nil
		}},
		{"UpstreamBillingProbeService", func() error {
			if upstreamBillingProbe != nil {
				upstreamBillingProbe.Stop()
			}
			return nil
		}},
		{"OllamaCloudUsageService", func() error {
			if ollamaCloudUsage != nil {
				ollamaCloudUsage.Stop()
			}
			return nil
		}},
		{"OpenCodeGoUsageService", func() error {
			if opencodeGoUsage != nil {
				opencodeGoUsage.Stop()
			}
			return nil
		}},
	}
	return newAppLifecycle(background, func(ctx context.Context) error {
		// Request support services must outlive HTTP, SSE and upgraded connections.
		requestSupport := []cleanupStep{
			{"ConcurrencyService", func() error { concurrencyService.Stop(); return nil }},
			{"SiteConcurrency", func() error { settingService.StopSiteConcurrency(); return nil }},
			{"ContentModerationService", func() error {
				if contentModerationService != nil {
					contentModerationService.Stop()
				}
				return nil
			}},
			{"DigestSessionStore", func() error {
				if digestSessions != nil {
					digestSessions.Close()
				}
				return nil
			}},
			{"BalanceNotifyService", func() error {
				if balanceNotify != nil {
					balanceNotify.Stop()
				}
				return nil
			}},
			{"PluginManager", func() error {
				if pluginManager != nil {
					pluginManager.Stop()
				}
				return nil
			}},
			{"OpsIngressRejectAggregator", func() error {
				if opsIngressReject != nil {
					opsIngressReject.Stop()
				}
				return nil
			}},
			{"AuthCacheInvalidationWorker", func() error {
				if authCacheInvalidationWorker != nil {
					authCacheInvalidationWorker.Stop()
				}
				return nil
			}},
			{"APIKeyLastUsedBatch", func() error {
				apiKeyService.StopLastUsedBatch()
				return nil
			}},
			{"AuthCacheInvalidationSubscriber", func() error {
				if apiKeyService != nil {
					apiKeyService.StopAuthCacheInvalidationSubscriber()
				}
				return nil
			}},
			{"OpsRuntimeSettingsRefresh", func() error {
				if opsService != nil {
					opsService.StopRuntimeSettingsRefresh()
				}
				return nil
			}},
			{"PromptAuditService", func() error {
				if promptAudit != nil {
					return promptAudit.Shutdown(ctx)
				}
				return nil
			}},
			{"SchedulerSnapshotService", func() error {
				if schedulerSnapshot != nil {
					schedulerSnapshot.Stop()
				}
				return nil
			}},
			{"GroupWhitelistService", func() error {
				groupWhitelist.Stop()
				return nil
			}},
			{"GeminiCachedContentService", func() error {
				if geminiCachedContent != nil {
					geminiCachedContent.Stop()
				}
				return nil
			}},
			{"TokenRefreshService", func() error {
				tokenRefresh.Stop()
				return nil
			}},
			{"PricingService", func() error {
				pricing.Stop()
				return nil
			}},
			{"EmailQueueService", func() error {
				emailQueue.Stop()
				return nil
			}},
			{"OAuthService", func() error {
				oauth.Stop()
				return nil
			}},
			{"OpenAIOAuthService", func() error {
				openaiOAuth.Stop()
				return nil
			}},
			{"GeminiOAuthService", func() error {
				geminiOAuth.Stop()
				return nil
			}},
			{"AntigravityOAuthService", func() error {
				antigravityOAuth.Stop()
				return nil
			}},
			{"GrokOAuthService", func() error {
				if grokOAuth != nil {
					grokOAuth.Stop()
				}
				return nil
			}},
			{"OpenAIWSPool", func() error {
				if openAIGateway != nil {
					openAIGateway.CloseOpenAIWSPool()
				}
				return nil
			}},
		}

		queueSteps := []cleanupStep{
			{"UsageRecordWorkerPool", func() error {
				if usageRecordWorkerPool != nil {
					stats := usageRecordWorkerPool.Stats()
					log.Printf("[Cleanup] usage_queue waiting=%d running=%d", stats.WaitingTasks, stats.RunningWorkers)
					usageRecordWorkerPool.Stop()
				}
				return nil
			}},
			{"UsageBillingLaneCombiner", func() error {
				if usageBillingLanes != nil {
					usageBillingLanes.Stop()
				}
				return nil
			}},
			// Observer close follows financial usage drain. Stop also joins the
			// periodic publisher so it cannot reopen the stopped registration.
			{"OpsMetricsCollector", func() error {
				if opsMetricsCollector != nil {
					opsMetricsCollector.Stop()
				}
				return nil
			}},
			{"OpsErrorLogWorkers", func() error {
				log.Printf("[Cleanup] ops_error_queue waiting=%d bytes=%d", handler.OpsErrorLogQueueLength(), handler.OpsErrorLogQueueBytes())
				if !handler.StopOpsErrorLogWorkers() {
					return errors.New("ops error log queue did not drain")
				}
				return nil
			}},
			{"AuditLogService", func() error {
				if auditLog != nil {
					auditLog.Stop()
				}
				return nil
			}},
		}

		sinkSteps := []cleanupStep{
			{"BillingCacheService", func() error {
				billingCache.Stop()
				return nil
			}},
			{"SubscriptionService", func() error {
				if subscriptionService != nil {
					subscriptionService.Stop()
				}
				return nil
			}},
			{"UserPlatformQuotaUsageFlusher", func() error {
				if quotaFlusher != nil {
					quotaFlusher.Stop()
				}
				return nil
			}},
			{"OpsSystemLogSink", func() error {
				if opsSystemLogSink != nil {
					opsSystemLogSink.Stop()
				}
				return nil
			}},
		}

		infraSteps := []cleanupStep{
			{"Redis", func() error {
				if rdb == nil {
					return nil
				}
				return rdb.Close()
			}},
			{"Ent", func() error {
				if entClient == nil {
					return nil
				}
				return entClient.Close()
			}},
		}

		return runCleanupStages(ctx,
			cleanupStage{"request support", true, requestSupport},
			cleanupStage{"queues", false, queueSteps},
			cleanupStage{"sinks", false, sinkSteps},
			cleanupStage{"infrastructure", false, infraSteps},
		)
	})
}
