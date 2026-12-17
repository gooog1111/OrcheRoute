package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge"
	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
)

func TestCommandRejectsInvalidInputAndUnsafeEgress(t *testing.T) {
	for _, data := range []string{`{"ignored":true}`, `{} {}`, `{"room":"` + strings.Repeat("1", 8193) + `"}`} {
		if _, err := readConfig(strings.NewReader(data)); !errors.Is(err, errInvalidConfig) {
			t.Fatal("command accepted unexpected configuration")
		}
	}
	input := `{"room":"01234567890123","key":"` + strings.Repeat("aa", 32) + `","client_id":"` + strings.Repeat("01", 16) + `","address":"0.0.0.0:1080"}`
	if err := run(context.Background(), []string{"server"}, strings.NewReader(input), io.Discard); !errors.Is(err, telemostbridge.ErrLocalAddress) {
		t.Fatalf("unsafe server configuration did not fail before signaling: %v", err)
	}
}

func TestCommandAcceptsSubscriptionEntryOnlyForClient(t *testing.T) {
	profile := wire.Profile{Room: "01234567890123", KeyHex: strings.Repeat("aa", 32), ClientID: strings.Repeat("01", 16)}
	params, err := json.Marshal(config{Room: profile.Room, KeyHex: profile.KeyHex, ClientID: profile.ClientID, Name: "Телемост", ExpiresAt: time.Now().Add(time.Hour).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := run(t.Context(), []string{"profile"}, bytes.NewReader(params), &output); err != nil {
		t.Fatalf("could not issue the subscription entry: %v", err)
	}
	link := strings.TrimSpace(output.String())
	entry, err := wire.Decode(link, time.Now())
	if err != nil || entry.Name != "Телемост" || entry.ClientID != profile.ClientID {
		t.Fatal("issued subscription entry has unexpected contents")
	}
	data, err := json.Marshal(config{Profile: link, Address: "0.0.0.0:1080"})
	if err != nil {
		t.Fatal(err)
	}
	if err := run(t.Context(), []string{"client"}, strings.NewReader(string(data)), io.Discard); !errors.Is(err, telemostbridge.ErrLocalAddress) {
		t.Fatalf("client did not decode the entry before checking the listener: %v", err)
	}
	if err := run(t.Context(), []string{"server"}, strings.NewReader(string(data)), io.Discard); !errors.Is(err, errInvalidConfig) {
		t.Fatalf("server accepted a client subscription entry: %v", err)
	}
}

func TestCarrierReadinessMonitorEmitsOnlyKnownMilestone(t *testing.T) {
	calls := 0
	m := readyMonitor{ready: func() { calls++ }}
	for _, line := range []string{"2026/12/17 01:00 transient handshake error\n", "Link disconnected\n", "2026/12/17 01:00 Link connected\n"} {
		if n, err := m.Write([]byte(line)); n != len(line) || err != nil {
			t.Fatal("could not consume carrier lifecycle log")
		}
	}
	if calls != 1 {
		t.Fatal("an unrelated log was treated as room readiness")
	}
}
