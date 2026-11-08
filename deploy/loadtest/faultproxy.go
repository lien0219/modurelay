package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

type FaultConfig struct {
	Listen         string        `json:"listen"`
	Upstream       string        `json:"upstream"`
	Mode           string        `json:"mode"`
	Latency        time.Duration `json:"per_chunk_per_direction_latency_ns"`
	FaultAfter     time.Duration `json:"fault_after_ns"`
	FaultDuration  time.Duration `json:"fault_duration_ns"`
	Duration       time.Duration `json:"duration_ns"`
	MaxConnections int           `json:"max_connections"`
}

type FaultReport struct {
	Evidence     string      `json:"evidence"`
	Config       FaultConfig `json:"config"`
	StartedAt    time.Time   `json:"started_at"`
	FinishedAt   time.Time   `json:"finished_at"`
	Accepted     uint64      `json:"accepted"`
	Rejected     uint64      `json:"rejected_by_connection_budget"`
	Disconnected uint64      `json:"disconnected_during_fault"`
	DialFailures uint64      `json:"upstream_dial_failures"`
	Bytes        uint64      `json:"bytes_relayed"`
	Interrupted  bool        `json:"interrupted"`
	Recovery     string      `json:"application_recovery"`
}

func faultProxy(ctx context.Context, listener net.Listener, c FaultConfig) FaultReport {
	r := FaultReport{Evidence: "optional_isolated_tcp_fault_fixture", Config: c, StartedAt: time.Now().UTC(),
		Recovery: "unverified_requires_gateway_metrics_and_external_billing_audit"}
	proxyCtx, cancel := context.WithTimeout(ctx, c.Duration)
	defer cancel()
	var fault atomic.Bool
	var accepted, rejected, disconnected, dialFailures, bytesRelayed atomic.Uint64
	var mu sync.Mutex
	active := make(map[net.Conn]net.Conn)
	closeActive := func() {
		mu.Lock()
		defer mu.Unlock()
		for client, upstream := range active {
			client.Close()
			if upstream != nil {
				upstream.Close()
			}
		}
	}
	var lifecycle sync.WaitGroup
	lifecycle.Add(2)
	go func() { defer lifecycle.Done(); <-proxyCtx.Done(); listener.Close(); closeActive() }()
	go func() {
		defer lifecycle.Done()
		if !waitUntil(proxyCtx, r.StartedAt.Add(c.FaultAfter)) {
			return
		}
		fault.Store(true)
		if c.Mode == "disconnect" {
			closeActive()
		}
		if !waitUntil(proxyCtx, r.StartedAt.Add(c.FaultAfter+c.FaultDuration)) {
			return
		}
		fault.Store(false)
	}()
	capacity := make(chan struct{}, c.MaxConnections)
	var workers sync.WaitGroup
	for {
		client, err := listener.Accept()
		if err != nil {
			break
		}
		if c.Mode == "disconnect" && fault.Load() {
			disconnected.Add(1)
			client.Close()
			continue
		}
		select {
		case capacity <- struct{}{}:
		default:
			rejected.Add(1)
			client.Close()
			continue
		}
		accepted.Add(1)
		mu.Lock()
		active[client] = nil
		mu.Unlock()
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer func() { <-capacity }()
			defer client.Close()
			defer func() { mu.Lock(); delete(active, client); mu.Unlock() }()
			upstream, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(proxyCtx, "tcp", c.Upstream)
			if err != nil {
				dialFailures.Add(1)
				return
			}
			defer upstream.Close()
			mu.Lock()
			active[client] = upstream
			mu.Unlock()
			if proxyCtx.Err() != nil || (c.Mode == "disconnect" && fault.Load()) {
				disconnected.Add(1)
				return
			}
			relay := func(dst, src net.Conn) {
				buffer := make([]byte, 32<<10)
				for {
					n, readErr := src.Read(buffer)
					if n > 0 {
						if c.Mode == "delay" && fault.Load() && !waitUntil(proxyCtx, time.Now().Add(c.Latency)) {
							return
						}
						pending := buffer[:n]
						for len(pending) > 0 {
							written, writeErr := dst.Write(pending)
							bytesRelayed.Add(uint64(written))
							pending = pending[written:]
							if writeErr != nil || written == 0 {
								return
							}
						}
					}
					if readErr != nil {
						return
					}
				}
			}
			done := make(chan struct{})
			go func() { relay(client, upstream); client.Close(); upstream.Close(); close(done) }()
			relay(upstream, client)
			client.Close()
			upstream.Close()
			<-done
			if c.Mode == "disconnect" && fault.Load() {
				disconnected.Add(1)
			}
		}()
	}
	cancel()
	closeActive()
	workers.Wait()
	lifecycle.Wait()
	r.FinishedAt = time.Now().UTC()
	r.Accepted, r.Rejected, r.Disconnected, r.DialFailures, r.Bytes = accepted.Load(), rejected.Load(), disconnected.Load(), dialFailures.Load(), bytesRelayed.Load()
	r.Interrupted = ctx.Err() != nil
	return r
}

func faultProxyCommand(args []string) error {
	f := newFlags("fault-proxy")
	c := FaultConfig{}
	f.StringVar(&c.Listen, "listen", "127.0.0.1:15433", "loopback-only proxy listener")
	f.StringVar(&c.Upstream, "upstream", "", "isolated test DB/Redis host:port; never a DSN")
	f.StringVar(&c.Mode, "mode", "delay", "delay or disconnect")
	f.DurationVar(&c.Latency, "latency", 100*time.Millisecond, "delay each TCP chunk in each direction during fault")
	f.DurationVar(&c.FaultAfter, "fault-after", 10*time.Second, "start fault after this delay")
	f.DurationVar(&c.FaultDuration, "fault-duration", 10*time.Second, "automatically remove fault after this period")
	f.DurationVar(&c.Duration, "duration", time.Minute, "stop proxy (and close its connections) after this period")
	f.IntVar(&c.MaxConnections, "max-connections", 64, "bounded live TCP connections")
	out := f.String("out", "-", "new JSON fault report")
	if f.Parse(args) != nil || f.NArg() != 0 {
		return errors.New("invalid_fault_proxy_arguments")
	}
	host, _, err := net.SplitHostPort(c.Listen)
	ip := net.ParseIP(host)
	if err != nil || ip == nil || !ip.IsLoopback() {
		return errors.New("fault_proxy_listen_must_be_explicit_loopback_ip_and_port")
	}
	upstreamHost, _, err := net.SplitHostPort(c.Upstream)
	if err != nil || upstreamHost == "" {
		return errors.New("fault_proxy_requires_isolated_upstream_host_port_not_a_DSN")
	}
	if (c.Mode != "delay" && c.Mode != "disconnect") || c.Latency < 0 || c.Latency > time.Second || c.FaultAfter < 0 ||
		c.FaultDuration <= 0 || c.Duration <= c.FaultAfter+c.FaultDuration || c.Duration > time.Hour || c.MaxConnections < 1 || c.MaxConnections > 4096 {
		return errors.New("invalid_fault_proxy_mode_duration_latency_or_connection_budget")
	}
	var output io.Writer = os.Stdout
	var file *os.File
	if *out != "" && *out != "-" {
		file, err = os.OpenFile(*out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return errors.New("cannot_create_fault_output_use_a_new_path")
		}
		defer file.Close()
		output = file
	}
	listener, err := net.Listen("tcp", c.Listen)
	if err != nil {
		return errors.New("cannot_listen_on_fault_proxy_address")
	}
	defer listener.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	r := faultProxy(ctx, listener, c)
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	if encoder.Encode(r) != nil {
		return errors.New("cannot_write_fault_report")
	}
	if file != nil {
		if file.Sync() != nil {
			return errors.New("cannot_sync_fault_report")
		}
	}
	if r.Interrupted {
		return errAlreadyReported
	}
	return nil
}
