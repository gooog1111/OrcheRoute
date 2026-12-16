package workspace

import (
	"context"
	"encoding/json"
	"github.com/samosvalishe/free-turn-proxy/internal/logx"
	"github.com/samosvalishe/free-turn-proxy/internal/transport/turndial"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestLiveTURNAllocation(t *testing.T) {
	link := os.Getenv("ORCHEROUTE_TEST_WORKSPACE_INVITE")
	if link == "" {
		t.Skip("opt-in live allocation check")
	}
	udp := os.Getenv("ORCHEROUTE_TEST_WORKSPACE_TRANSPORT") == "udp"
	p, err := New(link, net.Dialer{Timeout: 5 * time.Second}, udp)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	credentials, err := p.GetCredentials(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	// This TEST-NET address selects the IPv4 allocation family only. Open does
	// not send tunnel payload to the peer; the allocation is closed immediately.
	peer := &net.UDPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 9}
	stream, err := turndial.Open(ctx, turndial.Config{TransportUDP: udp, DialTimeout: 5 * time.Second, Log: logx.Nop(), StreamID: 1}, peer, credentials.User, credentials.Pass, credentials.ServerAddrs[0])
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if stream.Relay == nil {
		t.Fatal("allocation has no relay")
	}
	t.Logf("Authenticated TURN allocation succeeded; UDP transport=%t", udp)
}

func TestLiveLegacyAllocationShape(t *testing.T) {
	link := os.Getenv("ORCHEROUTE_TEST_WORKSPACE_INVITE")
	if link == "" {
		t.Skip("opt-in live guest check")
	}
	p, err := New(link, net.Dialer{Timeout: 10 * time.Second}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	session, err := p.startGuestSession(ctx, "orcheroute-guest-test")
	if err != nil {
		t.Fatal(err)
	}
	query := url.Values{"t": {p.guestSN}, "type": {"voip"}, "ts": {strconv.FormatInt(p.guestTS, 10)}, "k": {workspaceClientFields().Get("k")}, "aimsid": {session}, "r": {"orcheroute-allocation-test"}, "f": {"json"}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, workspaceAPI+"wim/webrtc/alloc?"+query.Encode(), nil)
	response, err := p.client.Do(req)
	if err != nil {
		t.Fatal("allocation request failed")
	}
	defer response.Body.Close()
	var data any
	if err := json.NewDecoder(response.Body).Decode(&data); err != nil {
		t.Fatal("allocation returned invalid JSON")
	}
	var shape func(any) any
	shape = func(v any) any {
		switch v := v.(type) {
		case map[string]any:
			m := map[string]any{}
			for k, x := range v {
				if k == "statusCode" {
					m[k] = x
				} else {
					m[k] = shape(x)
				}
			}
			return m
		case []any:
			out := make([]any, 0, min(len(v), 8))
			for _, x := range v[:min(len(v), 8)] {
				out = append(out, shape(x))
			}
			return out
		case string:
			return "[string]"
		case float64:
			return "[number]"
		default:
			return nil
		}
	}
	output, _ := json.Marshal(shape(data))
	t.Logf("HTTP %d shape: %s", response.StatusCode, output)
	if root, ok := data.(map[string]any); ok {
		if response, ok := root["response"].(map[string]any); ok {
			if fields, ok := response["data"].(map[string]any); ok {
				if raw, ok := fields["ice_config"].(string); ok {
					var ice any
					if json.Unmarshal([]byte(raw), &ice) == nil {
						v, _ := json.Marshal(shape(ice))
						t.Logf("ICE shape: %s", v)
					} else {
						t.Log("ICE config is not JSON")
					}
				}
			}
		}
	}
}

func TestLiveGuestCredentials(t *testing.T) {
	link := os.Getenv("ORCHEROUTE_TEST_WORKSPACE_INVITE")
	if link == "" {
		t.Skip("opt-in live guest check")
	}
	p, err := New(link, net.Dialer{Timeout: 10 * time.Second}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	credentials, err := p.GetCredentials(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if credentials.User == "" || credentials.Pass == "" || len(credentials.ServerAddrs) == 0 {
		t.Fatal("no usable credentials")
	}
	t.Logf("Guest authorization completed; TURN endpoints: %d", len(credentials.ServerAddrs))
}
