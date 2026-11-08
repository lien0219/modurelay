package main

import (
	"context"
	"io"
	"net"
	"testing"
	"time"
)

func echoServer(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); io.Copy(c, c) }()
		}
	}()
	return l
}

func echoRoundtrip(address string) (time.Duration, error) {
	c, err := net.DialTimeout("tcp", address, time.Second)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(time.Second))
	start := time.Now()
	if _, err := c.Write([]byte("ping")); err != nil {
		return 0, err
	}
	_, err = io.ReadFull(c, make([]byte, 4))
	return time.Since(start), err
}

func TestFaultProxyDelaysAndAutomaticallyRecovers(t *testing.T) {
	upstream := echoServer(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := FaultConfig{Upstream: upstream.Addr().String(), Mode: "delay", Latency: 30 * time.Millisecond,
		FaultAfter: 0, FaultDuration: 140 * time.Millisecond, Duration: time.Second, MaxConnections: 2}
	done := make(chan FaultReport, 1)
	go func() { done <- faultProxy(ctx, l, c) }()
	time.Sleep(10 * time.Millisecond)
	delay, err := echoRoundtrip(l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if delay < 50*time.Millisecond {
		t.Fatalf("latency not injected: %v", delay)
	}
	time.Sleep(100 * time.Millisecond)
	delay, err = echoRoundtrip(l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if delay > 40*time.Millisecond {
		t.Fatalf("latency did not recover: %v", delay)
	}
	cancel()
	if r := <-done; r.Accepted != 2 || r.Bytes != 16 {
		t.Fatalf("bad relay accounting: %+v", r)
	}
}

func TestFaultProxyDisconnectsAndAcceptsAfterRecovery(t *testing.T) {
	upstream := echoServer(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := FaultConfig{Upstream: upstream.Addr().String(), Mode: "disconnect", FaultAfter: 0,
		FaultDuration: 70 * time.Millisecond, Duration: time.Second, MaxConnections: 2}
	done := make(chan FaultReport, 1)
	go func() { done <- faultProxy(ctx, l, c) }()
	time.Sleep(10 * time.Millisecond)
	if _, err := echoRoundtrip(l.Addr().String()); err == nil {
		t.Fatal("connection not cut during fault")
	}
	time.Sleep(90 * time.Millisecond)
	if _, err := echoRoundtrip(l.Addr().String()); err != nil {
		t.Fatal("connection not recovered")
	}
	cancel()
	if r := <-done; r.Disconnected == 0 {
		t.Fatal("disconnect not recorded")
	}
}
