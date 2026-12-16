package workspace

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestClassicGuestUsesWIMAllocationWithoutVKJoin(t *testing.T) {
	p, err := New("https://call.myteam.mail.ru/Guest_1", net.Dialer{}, true)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	p.client.Transport = challengeTransport(func(r *http.Request) (*http.Response, error) {
		count++
		var body string
		switch {
		case strings.HasSuffix(r.URL.Path, "auth/guest"):
			var input struct{ Params struct{ Scopes []string } }
			if json.NewDecoder(r.Body).Decode(&input) != nil || len(input.Params.Scopes) != 1 || input.Params.Scopes[0] != "call/Guest_1" {
				t.Fatal("wrong guest scope")
			}
			body = `{"status":{"code":20000},"results":{"token":"guest","sn":"guest-id","ts":123}}`
		case strings.HasSuffix(r.URL.Path, "startSession"):
			body = `{"response":{"statusCode":200,"data":{"aimsid":"session"}}}`
		case strings.HasSuffix(r.URL.Path, "webrtc/alloc"):
			q := r.URL.Query()
			if r.Method != "GET" || q.Get("aimsid") != "session" || q.Get("t") != "guest-id" || q.Get("type") != "voip" {
				t.Fatal("wrong allocation parameters")
			}
			body = `{"response":{"statusCode":200,"data":{"ice_config":"[{\"urls\":[\"stun:relay.test:3478\"]},{\"username\":\"user\",\"credential\":\"password\",\"credentialType\":\"password\",\"urls\":[\"turn:relay.test:3478?transport=udp\"]}]"}}}`
		default:
			t.Fatalf("unexpected method %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	for stream := 1; stream <= 2; stream++ {
		credentials, err := p.GetCredentials(context.Background(), stream)
		if err != nil || credentials.User != "user" || credentials.Pass != "password" || len(credentials.ServerAddrs) != 1 {
			t.Fatal(credentials.User, err)
		}
	}
	if count != 3 {
		t.Fatalf("credential cache was not shared: %d requests", count)
	}
}
