package mobileadapter

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge"
	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
)

type testProtector struct{}

func (testProtector) Protect(int) bool { return true }

func TestAdapterWaitsForHandshakeAndClearsCredentialsAtStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := wire.Profile{Room: "01234567890123", ClientID: strings.Repeat("12", 16), KeyHex: strings.Repeat("34", 32)}
		link, err := wire.Encode(wire.Entry{Profile: p}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		ready := make(chan struct{})
		defer close(ready)
		var protection, cleanup, protectedCredentials bool
		adapter := controller{
			installProtection: func(p SocketProtector) func() {
				protection = p.Protect(123)
				return func() { cleanup = true }
			},
			run: func(ctx context.Context, _ telemostbridge.Profile, user, pass string, notify func(string)) error {
				protectedCredentials = protection && len(user) == 32 && len(pass) == 32 && user != pass
				notify("192.0.2.1:19011") // an invalid callback must not publish the listener
				select {
				case <-ready:
				case <-ctx.Done():
					return ctx.Err()
				}
				notify("127.0.0.1:19011")
				<-ctx.Done()
				return ctx.Err()
			},
		}
		defer adapter.stop()
		if adapter.start(link, nil) != "telemost_socket_protection_required" {
			t.Fatal("transport started without VPN socket protection")
		}
		if msg := adapter.start(link, testProtector{}); msg != "" {
			t.Fatal(msg)
		}
		synctest.Wait()
		if s := adapter.status(); s != `{"status":"starting"}` || !protectedCredentials {
			t.Fatalf("listener was published early or unauthenticated: %s", s)
		}
		if adapter.start(link, testProtector{}) != "telemost_already_running" {
			t.Fatal("parallel transport changed the process socket protector")
		}
		ready <- struct{}{}
		synctest.Wait()
		var s state
		if json.Unmarshal([]byte(adapter.status()), &s) != nil || s.Status != "ready" || s.Address != "127.0.0.1:19011" || len(s.Password) != 32 {
			t.Fatal("authenticated endpoint was not reported")
		}
		adapter.stop()
		synctest.Wait()
		if adapter.status() != `{"status":"stopped"}` || !cleanup {
			t.Fatal("stop retained a listener credential or platform hook")
		}
	})
}

func TestLogFilterKeepsOtherDiagnostics(t *testing.T) {
	var output bytes.Buffer
	filter := logFilter{out: &output, redact: strings.NewReplacer("credential", "[hidden]")}
	line := []byte("provider opened credential\nother diagnostic\n")
	if n, err := filter.Write(line); err != nil || n != len(line) || output.String() != "provider opened [hidden]\nother diagnostic\n" {
		t.Fatal("log filter did not reliably remove the private value")
	}
}
