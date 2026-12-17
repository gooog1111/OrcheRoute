package telemostbridge

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/openlibrecommunity/olcrtc/pkg/olcrtc/tunnel"
)

// TestLiveRoomIdle observes one carrier session with no clients. It must not
// use ServeRoom: a successful rejoin would conceal the failure under test.
func TestLiveRoomIdle(t *testing.T) {
	raw := os.Getenv("ORCHEROUTE_TEST_TELEMOST_IDLE")
	if raw == "" {
		t.Skip("requires an explicit idle observation interval and a private test room on stdin")
	}
	idle, err := time.ParseDuration(raw)
	if err != nil || idle < time.Second || idle > 30*time.Minute {
		t.Fatal("invalid idle observation interval")
	}
	p, _, err := readSplitInput(os.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	policy := newLoopback(t) // no SOCKS handler; this probe never forwards traffic
	probe := &idleLifecycleLog{joined: make(chan struct{}, 1)}
	previous := log.Writer()
	log.SetOutput(probe)
	defer log.SetOutput(previous)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- runServer(ctx, p, policy.Addr().String(), nil) }()
	startup := time.NewTimer(25 * time.Second)
	defer startup.Stop()
	select {
	case <-result:
		t.Fatal("server stopped before joining the conference")
	case <-startup.C:
		cancel()
		<-result
		t.Fatal("could not establish the conference before the startup deadline")
	case <-probe.joined:
		t.Log("server joined; observing without clients")
	}

	timer := time.NewTimer(idle)
	defer timer.Stop()
	select {
	case <-result:
		t.Fatalf("session stopped while idle (provider end=%t, rejoining=%t)", probe.ended.Load(), probe.rejoining.Load())
	case <-timer.C:
		cancel()
		<-result
	}
	if probe.ended.Load() || probe.rejoining.Load() {
		t.Fatalf("session did not remain continuous (provider end=%t, rejoining=%t)", probe.ended.Load(), probe.rejoining.Load())
	}
	t.Logf("one uninterrupted conference for %s without clients", idle)
}

func observeSplitIdle(t *testing.T, parent context.Context, p Profile, address string, opened func(string, string, map[string]any), matched *atomic.Int64, probe *idleLifecycleLog, idle time.Duration) {
	t.Helper()
	cfg, err := serverConfig(p, address, opened)
	if err != nil {
		t.Fatal("invalid split server config")
	}
	left := make(chan struct{}, 1)
	cfg.OnSessionClose = func(_, _ string) {
		if matched.Load() > 0 {
			select {
			case left <- struct{}{}:
			default:
			}
		}
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- tunnel.New(cfg).Run(ctx) }()
	startup := time.NewTimer(95 * time.Second)
	defer startup.Stop()
	select {
	case <-result:
		fmt.Println("TELEMOST_STAND conference_stopped")
		t.Fatal("conference stopped before a tested client left")
	case <-startup.C:
		cancel()
		<-result
		t.Fatal("client traffic or disconnect was not observed")
	case <-left:
		fmt.Println("TELEMOST_STAND idle_started")
	}
	timer := time.NewTimer(idle)
	defer timer.Stop()
	select {
	case <-result:
		fmt.Println("TELEMOST_STAND conference_stopped")
		t.Fatalf("session stopped after client left (provider end=%t)", probe.ended.Load())
	case <-timer.C:
		cancel()
		<-result
	}
	if probe.ended.Load() || probe.rejoining.Load() {
		fmt.Println("TELEMOST_STAND conference_interrupted")
		t.Fatal("conference was not continuous")
	}
	fmt.Println("TELEMOST_STAND idle_verified")
}

// Keep only known lifecycle events, never raw invitation data or tokens.
type idleLifecycleLog struct {
	joined    chan struct{}
	ended     atomic.Bool
	rejoining atomic.Bool
}

func (l *idleLifecycleLog) Write(p []byte) (int, error) {
	switch {
	case bytes.HasSuffix(p, []byte(" Link connected\n")):
		select {
		case l.joined <- struct{}{}:
		default:
		}
	case bytes.Contains(p, []byte("Server link reported conference end:")):
		l.ended.Store(true)
	case bytes.Contains(p, []byte("goolom: full reconnect triggered")):
		l.rejoining.Store(true)
	}
	return len(p), nil
}
