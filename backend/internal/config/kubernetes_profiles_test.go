package config

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// Render without an API server and pass the resulting Pod environment through
// the real config loader. This catches misspelled env vars, missing refs, stale
// hashes, unusable budgets and probe drift at the deployment boundary.
func TestKubernetesDeploymentProfiles(t *testing.T) {
	kubectl, err := exec.LookPath("kubectl")
	if err != nil && os.Getenv("MODURELAY_REQUIRE_KUBECTL") != "1" {
		t.Skip("kubectl is required to render the example deployment profiles")
	}
	require.NoError(t, err)
	root := filepath.Join("..", "..", "..", "deploy", "kubernetes", "app")
	hashes := map[string]string{}
	for _, profile := range []string{"base", "cluster"} {
		t.Run(profile, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, kubectl, "kustomize", filepath.Join(root, profile)).CombinedOutput()
			require.NoError(t, err, string(out))
			decoder := yaml.NewDecoder(bytes.NewReader(out))
			byKind := map[string]map[string]any{}
			for {
				var doc map[string]any
				err = decoder.Decode(&doc)
				if errors.Is(err, io.EOF) {
					break
				}
				require.NoError(t, err)
				kind, ok := doc["kind"].(string)
				require.True(t, ok)
				require.NotContains(t, byKind, kind)
				byKind[kind] = doc
			}
			for _, kind := range []string{"ConfigMap", "Deployment", "Service"} {
				require.Contains(t, byKind, kind)
			}
			cm, deployment := byKind["ConfigMap"], byKind["Deployment"]
			data := yamlPathAs[map[string]any](t, cm, "data")
			name := yamlPathAs[string](t, cm, "metadata", "name")
			require.NotEqual(t, "modurelay-config", name, "configuration edits must roll new Pods")
			hashes[profile] = name
			spec := yamlPathAs[map[string]any](t, deployment, "spec", "template", "spec")
			require.Equal(t, false, spec["automountServiceAccountToken"])
			containers := yamlPathAs[[]any](t, spec, "containers")
			require.NotEmpty(t, containers)
			container := yamlValueAs[map[string]any](t, containers[0], "containers[0]")
			envFrom := yamlPathAs[[]any](t, container, "envFrom")
			require.NotEmpty(t, envFrom)
			from := yamlValueAs[map[string]any](t, envFrom[0], "envFrom[0]")
			require.Equal(t, name, yamlPath(t, from, "configMapRef", "name"))
			require.Equal(t, "/ready", yamlPath(t, container, "readinessProbe", "httpGet", "path"))
			require.Equal(t, "/ready", yamlPath(t, container, "startupProbe", "httpGet", "path"))
			require.Equal(t, "/health", yamlPath(t, container, "livenessProbe", "httpGet", "path"))
			require.NotContains(t, container, "lifecycle", "no redundant preStop sleep consuming the drain budget")
			require.Equal(t, yamlPath(t, deployment, "spec", "selector", "matchLabels"), yamlPath(t, byKind["Service"], "spec", "selector"))
			require.Equal(t, 0, yamlPath(t, deployment, "spec", "strategy", "rollingUpdate", "maxUnavailable"))
			surge := yamlPathAs[int](t, deployment, "spec", "strategy", "rollingUpdate", "maxSurge")
			require.Equal(t, 1, surge)

			resetViperWithJWTSecret(t)
			for key, value := range data {
				require.NotContains(t, []string{"JWT_SECRET", "TOTP_ENCRYPTION_KEY", "DATABASE_PASSWORD", "REDIS_PASSWORD", "OPS_METRICS_TOKEN", "ADMIN_PASSWORD"}, key)
				t.Setenv(key, yamlValueAs[string](t, value, "ConfigMap data."+key))
			}
			env := map[string]map[string]any{}
			for _, item := range yamlPathAs[[]any](t, container, "env") {
				entry := yamlValueAs[map[string]any](t, item, "container env entry")
				key := yamlPathAs[string](t, entry, "name")
				require.NotContains(t, env, key)
				env[key] = entry
			}
			require.NotContains(t, env, "ADMIN_PASSWORD", "initializer credentials must not enter the fleet")
			for _, key := range []string{"JWT_SECRET", "TOTP_ENCRYPTION_KEY", "DATABASE_PASSWORD", "REDIS_PASSWORD"} {
				require.Equal(t, "modurelay-runtime", yamlPath(t, env[key], "valueFrom", "secretKeyRef", "name"))
				require.Equal(t, key, yamlPath(t, env[key], "valueFrom", "secretKeyRef", "key"))
			}
			require.Equal(t, "metadata.uid", yamlPath(t, env["POD_UID"], "valueFrom", "fieldRef", "fieldPath"))
			require.Equal(t, "true", env["SKIP_SETUP"]["value"])
			require.Equal(t, "false", env["AUTO_SETUP"]["value"])
			t.Setenv("TOTP_ENCRYPTION_KEY", strings.Repeat("01", 32))
			t.Setenv("OPS_METRICS_TOKEN", "test-metrics-token")
			cfg, err := LoadForBootstrap()
			require.NoError(t, err)
			require.Equal(t, RunModeStandard, cfg.RunMode, "low load still uses the normal billing path")
			appDrain := cfg.Server.DrainDelaySeconds + cfg.Server.ShutdownTimeoutSeconds + cfg.Server.ForceCloseTimeoutSeconds + cfg.Server.CleanupTimeoutSeconds
			require.GreaterOrEqual(t, yamlPathAs[int](t, spec, "terminationGracePeriodSeconds"), appDrain+15)
			replicas := yamlPathAs[int](t, deployment, "spec", "replicas")
			require.NotContains(t, byKind, "HorizontalPodAutoscaler", "do not autoscale beyond a verified grant/connection budget")
			if profile == "base" {
				require.Equal(t, 1, replicas)
				require.False(t, cfg.Deployment.IsCluster())
				require.False(t, cfg.Gateway.Admission.Enabled)
				require.False(t, cfg.Billing.DurableUsageSettlement.Enabled)
				return
			}
			require.True(t, cfg.Deployment.IsCluster())
			require.Equal(t, "metrics-token", yamlPath(t, env["OPS_METRICS_TOKEN"], "valueFrom", "secretKeyRef", "key"))
			require.Equal(t, 3, replicas)
			require.Len(t, spec["topologySpreadConstraints"], 2)
			require.Equal(t, yamlPath(t, deployment, "spec", "selector", "matchLabels"), yamlPath(t, byKind["PodDisruptionBudget"], "spec", "selector", "matchLabels"))
			require.Equal(t, 1, yamlPath(t, byKind["PodDisruptionBudget"], "spec", "maxUnavailable"))
			a := cfg.Gateway.Admission
			require.GreaterOrEqual(t, a.SiteRegularLimit, (replicas+surge+2)*a.InstanceRegularLimit, "example has one draining Pod and one unreclaimed grant of extra room")
			require.Positive(t, cfg.Redis.PoolTimeoutMilliseconds)
			require.Less(t, cfg.PrimaryBusinessMaxOpenConns(), cfg.Database.MaxOpenConns)
		})
	}
	require.NotEqual(t, hashes["base"], hashes["cluster"])
}

func yamlPath(t *testing.T, data map[string]any, keys ...string) any {
	t.Helper()
	var v any = data
	for _, k := range keys {
		m, ok := v.(map[string]any)
		require.True(t, ok, "not a YAML mapping for %s", keys)
		require.Contains(t, m, k, "missing %s", keys)
		v = m[k]
	}
	return v
}

func yamlPathAs[T any](t *testing.T, data map[string]any, keys ...string) T {
	t.Helper()
	return yamlValueAs[T](t, yamlPath(t, data, keys...), strings.Join(keys, "."))
}

func yamlValueAs[T any](t *testing.T, v any, label string) T {
	t.Helper()
	typed, ok := v.(T)
	require.True(t, ok, "%s: expected %T, got %T", label, typed, v)
	return typed
}
