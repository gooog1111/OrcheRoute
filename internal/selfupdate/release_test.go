package selfupdate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type rewrite struct{ base string }

func (r rewrite) RoundTrip(q *http.Request) (*http.Response, error) {
	q.URL.Scheme = "http"
	q.URL.Host = strings.TrimPrefix(r.base, "http://")
	return http.DefaultTransport.RoundTrip(q)
}
func TestLatestSelectsDigestedServerDeb(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+Repository+"/releases/latest/download/server-update.json" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"version":"1.2.3","prerelease":false,"page_url":"https://github.com/x/release","assets":{"amd64":{"name":"OrcheRoute-Linux-Server-1.2.3-amd64.deb","url":"https://github.com/gooog1111/OrcheRoute/releases/download/v1.2.3/OrcheRoute-Linux-Server-1.2.3-amd64.deb","sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","size":42}}}`))
	}))
	defer s.Close()
	got, err := Latest(context.Background(), &http.Client{Transport: rewrite{s.URL}}, "amd64")
	if err != nil || got.Version != "1.2.3" || got.Asset.Digest != strings.Repeat("a", 64) {
		t.Fatalf("got=%#v err=%v", got, err)
	}
}

func TestLatestRejectsPrereleaseEvenWithTrustedHosting(t *testing.T) {
	for _, tc := range []struct {
		name, version, tag string
		prerelease         bool
	}{
		{"flagged", "1.2.3", "v1.2.3", true},
		{"prerelease version without flag", "1.2.3-beta.1", "v1.2.3-beta.1", false},
		{"prerelease asset with stable version", "1.2.3", "server-beta", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{"version": tc.version, "prerelease": tc.prerelease,
					"assets": map[string]any{"amd64": map[string]any{"name": "ok.deb", "size": 42,
						"url": "https://github.com/" + Repository + "/releases/download/" + tc.tag + "/ok.deb", "sha256": strings.Repeat("a", 64)}}})
			}))
			defer s.Close()
			if _, err := Latest(t.Context(), &http.Client{Transport: rewrite{s.URL}}, "amd64"); err == nil {
				t.Fatal("offered a prerelease as a stable update")
			}
		})
	}
}
