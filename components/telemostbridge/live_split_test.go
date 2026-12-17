package telemostbridge

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// TestLiveRoomSplit is compiled separately for each test host. The test runner
// must feed the same ephemeral input on stdin, not via a process argument.
// The server permits only a reserved test name that it maps to loopback.
func TestLiveRoomSplit(t *testing.T) {
	role := os.Getenv("ORCHEROUTE_TEST_TELEMOST_ROLE")
	if role == "" {
		t.Skip("requires an explicit split-test role")
	}
	if role != "client" && role != "server" {
		t.Fatal("unknown split-test role")
	}
	if os.Getenv("ORCHEROUTE_TEST_TELEMOST_DIRECT") != "" {
		if role != "server" {
			t.Fatal("direct egress is only configured for the isolated Linux receiver")
		}
		cleanup, err := splitDirectEgress()
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup()
	}
	p, payload, err := readSplitInput(os.Stdin)
	if err != nil {
		t.Fatal(err)
	}
	// Do not return third-party diagnostic text, guest session data or secret
	// identifying information to the orchestration stdout stream.
	previous := log.Writer()
	idle := time.Duration(0)
	if raw := os.Getenv("ORCHEROUTE_TEST_TELEMOST_IDLE"); raw != "" {
		idle, err = time.ParseDuration(raw)
		if role != "server" || err != nil || idle < time.Second || idle > 30*time.Minute {
			t.Fatal("invalid split idle observation interval")
		}
	}
	probe := &idleLifecycleLog{joined: make(chan struct{}, 1)}
	if idle > 0 {
		log.SetOutput(probe)
	} else {
		log.SetOutput(io.Discard)
	}
	defer log.SetOutput(previous)
	ctx, cancel := context.WithTimeout(t.Context(), 105*time.Second+idle)
	defer cancel()
	const fixtureName = "orcheroute-echo.invalid:42113"
	if role == "client" {
		fmt.Println("TELEMOST_STAND client_starting")
		if err := roundTripRoom(ctx, p, fixtureName, payload, nil, make(chan error, 1)); err != nil {
			t.Fatal(err)
		}
		fmt.Println("TELEMOST_STAND exact_reply_received")
		return
	}
	var sessions, socks, requests, matched atomic.Int64
	echo := newLoopback(t)
	policy := newLoopback(t)
	httpServer := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/probe" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 65))
		if err != nil || !bytes.Equal(b, payload) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if _, err := w.Write(b); err == nil {
			matched.Add(1)
			fmt.Println("TELEMOST_STAND fixture_replied")
		}
	})}
	defer httpServer.Close()
	go func() { _ = httpServer.Serve(echo) }()
	go serveFixtureSOCKS(policy, fixtureName, echo.Addr().String(), func() { socks.Add(1) })
	fmt.Println("TELEMOST_STAND fixture_ready")
	opened := func(_, _ string, _ map[string]any) {
		sessions.Add(1)
		fmt.Println("TELEMOST_STAND session_opened")
	}
	if idle > 0 {
		observeSplitIdle(t, ctx, p, policy.Addr().String(), opened, &matched, probe, idle)
		return
	}
	err = runServer(ctx, p, policy.Addr().String(), opened)
	fmt.Printf("TELEMOST_STAND counts sessions=%d socks=%d http=%d matched=%d\n", sessions.Load(), socks.Load(), requests.Load(), matched.Load())
	if matched.Load() == 0 {
		t.Fatal("test payload did not reach the server fixture")
	}
	if err != nil && ctx.Err() == nil {
		t.Fatal("Telemost server stopped unexpectedly")
	}
}

var errSplitInput = errors.New("invalid split-test configuration")

func readSplitInput(r io.Reader) (Profile, []byte, error) {
	const limit = 4096
	raw, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(raw) > limit {
		return Profile{}, nil, errSplitInput
	}
	var cfg struct {
		Room    string `json:"room"`
		Key     string `json:"key"`
		ID      string `json:"client_id"`
		Payload string `json:"payload"`
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&cfg) != nil || d.Decode(new(json.RawMessage)) != io.EOF {
		return Profile{}, nil, errSplitInput
	}
	p, err := (Profile{Room: cfg.Room, KeyHex: cfg.Key, ClientID: cfg.ID}).validated()
	if err != nil {
		return Profile{}, nil, errSplitInput
	}
	b, err := hex.DecodeString(cfg.Payload)
	if err != nil || len(b) != 64 {
		return Profile{}, nil, errSplitInput
	}
	return p, b, nil
}
