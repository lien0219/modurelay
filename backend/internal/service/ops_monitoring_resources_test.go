//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpsMonitoringResourcesDiscoverWithoutKubeStateMetrics(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	t.Setenv("POD_NAMESPACE", "production")
	s := monitoringTestService(t, func(w http.ResponseWriter, r *http.Request) {
		expr := r.URL.Query().Get("query")
		require.Contains(t, expr, `up{job="modurelay-instance",cluster="modurelay",namespace="production"}`)
		require.NotContains(t, expr, "kube_pod_info")
		fmt.Fprintf(w, `{"status":"success","data":{"resultType":"vector","result":[{"metric":{"cluster":"modurelay","namespace":"production","service":"modurelay-metrics","pod":"relay-b","uid":"b"},"value":[%d,"0"]},{"metric":{"cluster":"modurelay","namespace":"production","service":"modurelay-metrics","pod":"relay-a","uid":"a"},"value":[%d,"1"]}]}}`, time.Now().Unix(), time.Now().Unix())
	})
	s.cfg.Log.ServiceName = "wrong-log-service"
	result, err := s.ListMonitoringResources(context.Background())
	require.NoError(t, err)
	require.Equal(t, OpsMonitoringAvailable, result.State)
	require.Equal(t, "production", result.Scope.Namespace)
	require.Equal(t, "modurelay-metrics", result.Scope.Service)
	require.Len(t, result.Pods, 2)
	require.Equal(t, "relay-a", result.Pods[0].Pod)
	require.Equal(t, "a", result.Pods[0].UID)
	require.Equal(t, "relay-b", result.Pods[1].Pod)
}

func TestOpsMonitoringResourcesKubernetesPaginationAndWorkloadScope(t *testing.T) {
	pages := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages++
		require.Equal(t, "/api/v1/namespaces/production/pods", r.URL.Path)
		require.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
		require.Equal(t, "500", r.URL.Query().Get("limit"))
		if pages == 1 {
			fmt.Fprint(w, `{"metadata":{"continue":"next page"},"items":[{"metadata":{"name":"relay-old","namespace":"production","uid":"old","labels":{"app.kubernetes.io/name":"relay","app.kubernetes.io/instance":"main"}}},{"metadata":{"name":"redis","namespace":"production","uid":"redis","labels":{"app.kubernetes.io/name":"redis"}}}]}`)
			return
		}
		require.Equal(t, "next page", r.URL.Query().Get("continue"))
		fmt.Fprint(w, `{"items":[{"metadata":{"name":"relay-current","namespace":"production","uid":"current","labels":{"app.kubernetes.io/name":"relay","app.kubernetes.io/instance":"main"}}},{"metadata":{"name":"other-install","namespace":"production","uid":"other","labels":{"app.kubernetes.io/name":"relay","app.kubernetes.io/instance":"other"}}},{"metadata":{"name":"cross-namespace","namespace":"other","uid":"cross","labels":{"app.kubernetes.io/name":"relay","app.kubernetes.io/instance":"main"}}}]}`)
	}))
	defer server.Close()
	all, err := fetchMonitoringDiscoveryPods(context.Background(), server.Client(), server.URL+"/api/v1/namespaces/production/pods", "test-token")
	require.NoError(t, err)
	pods := selectMonitoringWorkloadPods(all, OpsMonitoringResourceScope{Cluster: "c", Namespace: "production"}, "relay-current", "current")
	require.Len(t, pods, 2)
	require.Equal(t, "old", pods[0].UID)
	require.Equal(t, "current", pods[1].UID)
	require.Empty(t, pods[0].Service)
	require.Empty(t, pods[0].Deployment)
	require.Empty(t, selectMonitoringWorkloadPods(all, OpsMonitoringResourceScope{Namespace: "production"}, "relay-current", "stale-uid"))
}

func TestOpsMonitoringResourcesLegacyAppLabelsAndControllerFallback(t *testing.T) {
	var pods []monitoringDiscoveryPod
	require.NoError(t, json.Unmarshal([]byte(`[{"metadata":{"name":"self","namespace":"n","uid":"a","labels":{"app":"relay"}}},{"metadata":{"name":"peer","namespace":"n","uid":"b","labels":{"app":"relay"}}},{"metadata":{"name":"other","namespace":"n","uid":"c","labels":{"app":"database"}}}]`), &pods))
	scope := OpsMonitoringResourceScope{Namespace: "n"}
	require.Len(t, selectMonitoringWorkloadPods(pods, scope, "self", ""), 2)
	require.NoError(t, json.Unmarshal([]byte(`[{"metadata":{"name":"self","namespace":"n","uid":"a","ownerReferences":[{"uid":"owner","controller":true}]}},{"metadata":{"name":"peer","namespace":"n","uid":"b","ownerReferences":[{"uid":"owner","controller":true}]}},{"metadata":{"name":"other","namespace":"n","uid":"c","ownerReferences":[{"uid":"other-owner","controller":true}]}}]`), &pods))
	require.Len(t, selectMonitoringWorkloadPods(pods, scope, "self", ""), 2)
}

func TestOpsMonitoringResourcesPermissionFailureIsSanitized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, "private token and control-plane details")
	}))
	defer server.Close()
	pods, err := fetchMonitoringDiscoveryPods(context.Background(), server.Client(), server.URL, "test-token")
	require.ErrorIs(t, err, errMonitoringDiscoveryForbidden)
	require.Nil(t, pods)
	require.NotContains(t, err.Error(), "private")
}
