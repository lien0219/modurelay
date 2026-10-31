package detection

import "context"

type ProbeAdapter interface {
	Protocol() Protocol
	Discover(ctx context.Context, request RunRequest) ([]string, error)
	Run(ctx context.Context, request RunRequest) ([]ProbeResult, SourceSignals)
}

type Registry struct {
	byProtocol map[Protocol]ProbeAdapter
}

func NewRegistry(adapters ...ProbeAdapter) *Registry {
	registry := &Registry{byProtocol: make(map[Protocol]ProbeAdapter, len(adapters))}
	for _, adapter := range adapters {
		if adapter == nil {
			continue
		}
		registry.byProtocol[adapter.Protocol()] = adapter
	}
	return registry
}

func (r *Registry) Adapter(protocol Protocol) (ProbeAdapter, bool) {
	if r == nil {
		return nil, false
	}
	adapter, ok := r.byProtocol[protocol]
	return adapter, ok
}
