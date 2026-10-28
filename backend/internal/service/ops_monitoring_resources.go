package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
)

// Discovery always stays in the application's namespace. The event collector's
// optional cross-namespace setting must not broaden the dashboard's scope.
func monitoringResourceScope(c config.OpsMonitoringConfig) *OpsMonitoringResourceScope {
	if c.Mode != "kubernetes" {
		return nil
	}
	namespace := strings.TrimSpace(os.Getenv("POD_NAMESPACE"))
	if namespace == "" {
		value, _ := os.ReadFile("/var/run/secrets/kubernetes.io/serviceaccount/namespace")
		namespace = strings.TrimSpace(string(value))
	}
	if len(namespace) > 253 || strings.ContainsAny(namespace, "/\\\x00\r\n*") {
		namespace = ""
	}
	// service is a Prometheus target label, not LOG_SERVICE_NAME. Only actual
	// discovery can supply it; guessing it would silently filter out all data.
	return &OpsMonitoringResourceScope{Cluster: c.ClusterName, Namespace: namespace}
}

type monitoringDiscoveryPod struct {
	Metadata struct {
		Name, Namespace, UID string
		Labels               map[string]string
		OwnerReferences      []struct {
			UID        string
			Controller bool
		}
	} `json:"metadata"`
}

var errMonitoringDiscoveryForbidden = errors.New("kubernetes discovery forbidden")

func fetchMonitoringDiscoveryPods(ctx context.Context, client *http.Client, endpoint, token string) ([]monitoringDiscoveryPod, error) {
	out := []monitoringDiscoveryPod{}
	continuation := ""
	for page := 0; page < 20; page++ {
		u, err := url.Parse(endpoint)
		if err != nil {
			return nil, err
		}
		params := url.Values{"limit": {"500"}}
		if continuation != "" {
			params.Set("continue", continuation)
		}
		u.RawQuery = params.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024+1))
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
			return nil, errMonitoringDiscoveryForbidden
		}
		if resp.StatusCode != http.StatusOK || readErr != nil || len(body) > 8*1024*1024 {
			return nil, errors.New("kubernetes discovery response unavailable")
		}
		var list struct {
			Metadata struct{ Continue string } `json:"metadata"`
			Items    []monitoringDiscoveryPod  `json:"items"`
		}
		if json.Unmarshal(body, &list) != nil || len(list.Items) > 500 {
			return nil, errors.New("invalid kubernetes discovery response")
		}
		out = append(out, list.Items...)
		continuation = list.Metadata.Continue
		if continuation == "" {
			return out, nil
		}
	}
	return nil, errors.New("kubernetes discovery page limit exceeded")
}

func selectMonitoringWorkloadPods(all []monitoringDiscoveryPod, scope OpsMonitoringResourceScope, podName, podUID string) []OpsMonitoringPodResource {
	var self *monitoringDiscoveryPod
	for i := range all {
		p := &all[i]
		if p.Metadata.Namespace == scope.Namespace && ((podUID != "" && p.Metadata.UID == podUID) || (podUID == "" && p.Metadata.Name == podName)) {
			self = p
			break
		}
	}
	out := []OpsMonitoringPodResource{}
	if self == nil {
		return out
	}
	labels := map[string]string{}
	if name := self.Metadata.Labels["app.kubernetes.io/name"]; name != "" {
		labels["app.kubernetes.io/name"] = name
	} else if app := self.Metadata.Labels["app"]; app != "" {
		labels["app"] = app
	}
	if len(labels) > 0 {
		for _, key := range []string{"app.kubernetes.io/instance", "app.kubernetes.io/component"} {
			if value := self.Metadata.Labels[key]; value != "" {
				labels[key] = value
			}
		}
	}
	controller := func(p monitoringDiscoveryPod) string {
		for _, owner := range p.Metadata.OwnerReferences {
			if owner.Controller {
				return owner.UID
			}
		}
		return ""
	}
	owner := controller(*self)
	for _, p := range all {
		if p.Metadata.Namespace != scope.Namespace || p.Metadata.Name == "" || p.Metadata.UID == "" {
			continue
		}
		matches := p.Metadata.UID == self.Metadata.UID || (owner != "" && controller(p) == owner)
		if len(labels) > 0 {
			matches = true
			for key, value := range labels {
				if p.Metadata.Labels[key] != value {
					matches = false
					break
				}
			}
		}
		if matches {
			out = append(out, OpsMonitoringPodResource{OpsMonitoringResourceScope: scope, Pod: p.Metadata.Name, UID: p.Metadata.UID})
		}
	}
	return out
}

// ListMonitoringResources does not depend on cAdvisor, kube-state-metrics or
// effective-limit collection. Its Kubernetes calls need only namespace pods/list.
func (s *OpsService) ListMonitoringResources(ctx context.Context) (*OpsMonitoringResources, error) {
	if s == nil {
		return nil, errors.New("ops service unavailable")
	}
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return nil, err
	}
	c := s.monitoringConfig()
	out := &OpsMonitoringResources{State: OpsMonitoringUnknown, Scope: OpsMonitoringResourceScope{}, Pods: []OpsMonitoringPodResource{}}
	scope := monitoringResourceScope(c)
	if scope == nil {
		out.State, out.Reason = OpsMonitoringNotApplicable, "kubernetes_unavailable"
		return out, nil
	}
	out.Scope = *scope
	ctx, cancel := context.WithTimeout(ctx, time.Duration(c.TimeoutSeconds)*time.Second)
	defer cancel()
	select {
	case monitoringQuerySlots <- struct{}{}:
		defer func() { <-monitoringQuerySlots }()
	default:
		out.Reason = "query_capacity_exceeded"
		return out, nil
	}
	out.Reason = "kubernetes_discovery_unavailable"
	if scope.Namespace != "" {
		local := c
		local.EventsNamespace = scope.Namespace
		client, base, token, close, err := monitoringKubernetesAPI(local)
		if err == nil {
			defer close()
			// Reserve time for the Prometheus inventory fallback when the API
			// server is unreachable, rather than exhausting the shared deadline.
			apiBudget := time.Duration(c.TimeoutSeconds) * time.Second
			if strings.TrimSpace(c.PrometheusURL) != "" {
				apiBudget /= 2
			}
			apiCtx, stop := context.WithTimeout(ctx, apiBudget)
			all, fetchErr := fetchMonitoringDiscoveryPods(apiCtx, client, base+"/pods", token)
			stop()
			if errors.Is(fetchErr, errMonitoringDiscoveryForbidden) {
				out.Reason = "kubernetes_discovery_forbidden"
			}
			if fetchErr == nil {
				name := strings.TrimSpace(os.Getenv("POD_NAME"))
				if name == "" {
					name, _ = os.Hostname()
				}
				out.Pods = selectMonitoringWorkloadPods(all, *scope, name, strings.TrimSpace(os.Getenv("POD_UID")))
				out.Reason = "pod_discovery_empty"
			}
		}
	}
	// The application scrape inventory is also useful when Kubernetes read
	// access has not been granted. up=0 still identifies a real scrape target.
	if strings.TrimSpace(c.PrometheusURL) != "" && c.Validate() == nil {
		q := OpsMonitoringQuery{Cluster: scope.Cluster, Namespace: scope.Namespace, evaluationTime: time.Now().UTC().Truncate(time.Second)}
		expr := "max by (cluster,namespace,service,pod,uid) (" + monitoringFresh("up"+monitoringScrapeSelector(q)) + ")"
		series, err := fetchMonitoringSeries(ctx, c, q, expr)
		if err == nil {
			inventory := []OpsMonitoringPodResource{}
			seen := map[string]bool{}
			for _, item := range series {
				labels := item.Labels
				if labels["namespace"] == "" || labels["pod"] == "" || labels["uid"] == "" {
					continue
				}
				key := labels["namespace"] + "/" + labels["uid"]
				if seen[key] {
					continue
				}
				seen[key] = true
				inventory = append(inventory, OpsMonitoringPodResource{OpsMonitoringResourceScope: OpsMonitoringResourceScope{Cluster: labels["cluster"], Namespace: labels["namespace"], Service: labels["service"]}, Pod: labels["pod"], UID: labels["uid"]})
			}
			if len(out.Pods) == 0 {
				out.Pods = inventory
			} else {
				for i := range out.Pods {
					for _, pod := range inventory {
						if out.Pods[i].Namespace == pod.Namespace && out.Pods[i].UID == pod.UID {
							out.Pods[i].Service = pod.Service
							break
						}
					}
				}
			}
		}
	}
	if len(out.Pods) > monitoringMaxSeries {
		out.Pods = []OpsMonitoringPodResource{}
		out.Reason = "pod_discovery_limit_exceeded"
		return out, nil
	}
	if len(out.Pods) > 0 {
		out.State, out.Reason = OpsMonitoringAvailable, ""
		common := out.Pods[0].OpsMonitoringResourceScope
		for _, pod := range out.Pods[1:] {
			if pod.Namespace != common.Namespace {
				common.Namespace = ""
			}
			if pod.Service != common.Service {
				common.Service = ""
			}
		}
		if out.Scope.Namespace == "" {
			out.Scope.Namespace = common.Namespace
		}
		out.Scope.Service = common.Service
		sort.Slice(out.Pods, func(i, j int) bool {
			if out.Pods[i].Namespace != out.Pods[j].Namespace {
				return out.Pods[i].Namespace < out.Pods[j].Namespace
			}
			return out.Pods[i].Pod < out.Pods[j].Pod
		})
	}
	return out, nil
}
