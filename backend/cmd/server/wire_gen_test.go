package main

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestProvideServiceBuildInfo(t *testing.T) {
	in := handler.BuildInfo{
		Version:        "v-test",
		BuildType:      "release",
		DeploymentMode: "docker",
	}
	out := provideServiceBuildInfo(in)
	require.Equal(t, in.Version, out.Version)
	require.Equal(t, in.BuildType, out.BuildType)
	require.Equal(t, in.DeploymentMode, out.DeploymentMode)
}

func minimalTestCleanup(t *testing.T, collector *service.OpsMetricsCollector, usageWorkers *service.UsageRecordWorkerPool) func(context.Context) error {
	t.Helper()
	cfg := &config.Config{}

	oauthSvc := service.NewOAuthService(nil, nil)
	openAIOAuthSvc := service.NewOpenAIOAuthService(nil, nil)
	geminiOAuthSvc := service.NewGeminiOAuthService(nil, nil, nil, nil, cfg)
	antigravityOAuthSvc := service.NewAntigravityOAuthService(nil)

	tokenRefreshSvc := service.NewTokenRefreshService(
		nil,
		oauthSvc,
		openAIOAuthSvc,
		geminiOAuthSvc,
		antigravityOAuthSvc,
		nil,
		nil,
		cfg,
		nil,
	)
	accountExpirySvc := service.NewAccountExpiryService(nil, time.Second)
	codexVersionSyncSvc := service.NewOpenAICodexVersionSyncService(nil, nil, nil, time.Second)
	claudeCodeVersionSyncSvc := service.NewClaudeCodeVersionSyncService(nil, nil, nil, time.Second)
	proxyExpirySvc := service.NewProxyExpiryService(nil, time.Second)
	subscriptionExpirySvc := service.NewSubscriptionExpiryService(nil, time.Second)
	pricingSvc := service.NewPricingService(cfg, nil)
	emailQueueSvc := service.NewEmailQueueService(nil, 1)
	billingCacheSvc := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, cfg, nil)
	idempotencyCleanupSvc := service.NewIdempotencyCleanupService(nil, cfg)
	schedulerSnapshotSvc := service.NewSchedulerSnapshotService(nil, nil, nil, nil, cfg)
	opsSystemLogSinkSvc := service.NewOpsSystemLogSink(nil)

	lifecycle := provideAppLifecycle(
		nil, // entClient
		nil, // redis
		collector,
		nil, // concurrencyService
		&service.OpsAggregationService{},
		&service.OpsAlertEvaluatorService{},
		&service.OpsCleanupService{},
		&service.OpsScheduledReportService{},
		opsSystemLogSinkSvc,
		nil, // opsService
		nil, // opsIngressRejectAggregator
		nil, // apiKeyService
		nil, // contentModerationService
		nil, // groupWhitelistService
		nil, // authCacheInvalidationWorker
		schedulerSnapshotSvc,
		tokenRefreshSvc,
		accountExpirySvc,
		nil, // cnProviderBalanceCheck
		codexVersionSyncSvc,
		claudeCodeVersionSyncSvc,
		proxyExpirySvc,
		subscriptionExpirySvc,
		&service.UsageCleanupService{},
		idempotencyCleanupSvc,
		service.NewGeminiCachedContentService(nil, nil, cfg),
		&service.BatchImageCleanupService{},
		&service.CanvasService{},
		nil, // batchImageWorker
		pricingSvc,
		emailQueueSvc,
		nil, // emailVerificationWorker
		billingCacheSvc,
		usageWorkers,
		nil, // usageBillingLanes
		service.ProvideBalanceNotifyService(nil, nil, nil, nil),
		service.NewDigestSessionStore(),
		&service.SubscriptionService{},
		oauthSvc,
		openAIOAuthSvc,
		geminiOAuthSvc,
		antigravityOAuthSvc,
		nil, // grokOAuth
		nil, // openAIGateway
		nil, // scheduledTestRunner
		nil, // backupSvc
		nil, // paymentOrderExpiry
		nil, // cryptoRecharge
		nil, // channelMonitorRunner
		nil, // channelMonitorV2Aggregator
		nil, // quotaFlusher
		nil, // upstreamBillingProbe
		nil, // ollamaCloudUsage
		nil, // opencodeGoUsage
		nil, // auditLog
		nil, // openAIAutoReset
		nil, // promptAudit
		nil, // pluginManager
		nil, // settingService
	)

	return provideCleanupFromLifecycle(lifecycle)
}

func TestProvideCleanup_WithMinimalDependencies_NoPanic(t *testing.T) {
	cleanup := minimalTestCleanup(t, &service.OpsMetricsCollector{}, &service.UsageRecordWorkerPool{})
	require.NotPanics(t, func() {
		require.NoError(t, cleanup(context.Background()))
		require.NoError(t, cleanup(context.Background())) // idempotent across drain + final cleanup
	})
}

type cleanupBillingObservationRepository struct {
	service.OpsRepository
	closed  chan bool
	drained *atomic.Bool
}

func (r *cleanupBillingObservationRepository) CloseBillingObservations(context.Context) {
	r.closed <- r.drained.Load()
}

func (r *cleanupBillingObservationRepository) FlushBillingRecordingGaps(context.Context) {}

func TestProvideCleanupDrainsFinancialUsageBeforeFinalObservationClose(t *testing.T) {
	var drained atomic.Bool
	repo := &cleanupBillingObservationRepository{closed: make(chan bool, 1), drained: &drained}
	collector := service.NewOpsMetricsCollector(repo, nil, nil, nil, nil, nil, &config.Config{})
	collector.Start()
	workers := service.NewUsageRecordWorkerPoolWithOptions(service.UsageRecordWorkerPoolOptions{
		WorkerCount: 1, QueueSize: 4, TaskTimeout: 10 * time.Second, OverflowPolicy: "drop",
	})
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(func() { unblock(); workers.Stop(); collector.Stop() })
	require.Equal(t, service.UsageRecordSubmitModeEnqueued, workers.Submit(func(context.Context) {
		close(entered)
		<-release
		drained.Store(true)
	}))
	<-entered
	cleanup := minimalTestCleanup(t, collector, workers)
	finished := make(chan error, 1)
	go func() { finished <- cleanup(context.Background()) }()
	// Rejected admission proves shutdown has entered the still-blocked usage
	// drain stage, without relying on scheduling or elapsed-time assumptions.
	require.Eventually(t, func() bool {
		return workers.Submit(func(context.Context) {}) == service.UsageRecordSubmitModeDroppedStopped
	}, time.Second, time.Millisecond)
	select {
	case <-repo.closed:
		t.Error("billing observations closed before the financial usage queue drained")
	default:
	}
	unblock()
	select {
	case err := <-finished:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("cleanup did not finish after financial usage drained")
	}
	select {
	case closedAfterDrain := <-repo.closed:
		require.True(t, closedAfterDrain)
	default:
		if !t.Failed() {
			t.Error("cleanup did not close billing observations after draining usage")
		}
	}
}

func TestAppLifecycleJoinsBackgroundOnceBeforeClosingDependencies(t *testing.T) {
	var stops, closes atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	lc := newAppLifecycle([]cleanupStep{{"worker", func() error {
		stops.Add(1)
		close(started)
		<-release
		return nil
	}}}, func(context.Context) error { closes.Add(1); return nil })
	go lc.StopBackground()
	<-started
	done := make(chan error, 1)
	go func() { done <- lc.Cleanup(context.Background()) }()
	select {
	case <-done:
		t.Fatal("cleanup returned while a background job was still running")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	require.NoError(t, <-done)
	lc.StopBackground()
	require.NoError(t, lc.Cleanup(context.Background()))
	require.EqualValues(t, 1, stops.Load())
	require.EqualValues(t, 1, closes.Load())
}
