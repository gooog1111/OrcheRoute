//go:build linux

package serverruntime

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gooog1111/orcheroute/internal/callserver"
)

func TestTelemostMirrorsMihomoGroupsWithoutChangingPinnedTarget(t *testing.T) {
	dir := t.TempDir()
	for _, part := range []string{"rules", "providers"} {
		if err := os.Mkdir(filepath.Join(dir, part), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	seen := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Host
		c, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = rw.Flush()
		_, _ = io.Copy(c, rw.Reader)
	}))
	defer upstream.Close()
	proxyAddr := netip.MustParseAddrPort(strings.TrimPrefix(upstream.URL, "http://"))
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/configs":
			_, _ = io.WriteString(w, `{"mode":"rule"}`)
		case "/proxies/ACTIVE":
			_, _ = io.WriteString(w, `{"now":"published-node"}`)
		case "/proxies/DEFAULT":
			_, _ = io.WriteString(w, `{"now":"REJECT"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer api.Close()
	providers, ruleProviders := map[string]any{}, map[string]any{}
	for _, list := range telemostRuleSets {
		path := filepath.Join(dir, "rules", list.file+".txt")
		payload := map[string]string{"block": "DOMAIN-SUFFIX,blocked.test\nAND,((NETWORK,TCP),(DST-PORT,25))\n", "direct": "DOMAIN-SUFFIX,direct.test\n", "proxy": "DOMAIN-SUFFIX,proxy.test\n"}[list.file]
		if err := os.WriteFile(path, []byte(payload), 0o600); err != nil {
			t.Fatal(err)
		}
		ruleProviders["routes-"+list.file] = map[string]string{"type": "file", "format": "text", "behavior": "classical", "path": path}
	}
	for _, pool := range []string{"primary", "emergency", "whitelist"} {
		path := filepath.Join(dir, "providers", pool+".json")
		entries := []map[string]any{}
		if pool == "primary" {
			entries = append(entries, map[string]any{"name": "published-node", "type": "http", "server": "127.0.0.1", "port": proxyAddr.Port()})
		}
		if err := atomicJSON(path, map[string]any{"proxies": entries}); err != nil {
			t.Fatal(err)
		}
		providers[pool] = map[string]string{"type": "file", "path": path}
	}
	path := filepath.Join(dir, "config.json")
	if err := atomicJSON(path, map[string]any{
		"mode": "rule", "rules": []string{"RULE-SET,routes-block,REJECT", "RULE-SET,routes-direct,DIRECT-EGRESS", "RULE-SET,routes-proxy,ACTIVE", "MATCH,DEFAULT"},
		"rule-providers": ruleProviders, "proxy-providers": providers,
		"proxies": []map[string]any{{"name": "DIRECT-EGRESS", "type": "direct"}},
	}); err != nil {
		t.Fatal(err)
	}
	router := &telemostRouter{runtime: &Runtime{Config: Config{StateDirectory: dir, ConfigDirectory: dir, MihomoAPI: api.URL}, client: api.Client()}}
	for _, example := range []struct{ host, destination string }{
		{"blocked.test", "203.0.113.8:443"}, {"proxy.test", "203.0.113.8:25"}, {"unknown.test", "203.0.113.8:443"},
	} {
		if _, err := router.dial(t.Context(), example.host, netip.MustParseAddrPort(example.destination)); !errors.Is(err, errTelemostRouteRejected) {
			t.Fatalf("%s did not get blocked: %v", example.host, err)
		}
	}
	conn, err := router.dial(t.Context(), "proxy.test", netip.MustParseAddrPort("203.0.113.8:443"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if got := <-seen; got != "203.0.113.8:443" {
		t.Fatalf("proxy was allowed to re-resolve address: %q", got)
	}
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	if _, err := io.WriteString(conn, "ping"); err != nil {
		t.Fatal(err)
	}
	var echo [4]byte
	if _, err := io.ReadFull(conn, echo[:]); err != nil || string(echo[:]) != "ping" {
		t.Fatalf("proxy egress failed: %v", err)
	}
	var config telemostMihomoConfig
	if err := readJSON(path, &config); err != nil {
		t.Fatal(err)
	}
	rules, err := router.loadRules(config)
	if err != nil || matchTelemostRule(rules, "direct.test", netip.MustParseAddrPort("203.0.113.8:443")) != "DIRECT-EGRESS" {
		t.Fatalf("DIRECT policy did not match: %v", err)
	}
}

func TestTelemostSettingsRemainSeparateAndPrivate(t *testing.T) {
	dir := t.TempDir()
	manager, err := callserver.Open(filepath.Join(dir, "call-server.json"))
	if err != nil {
		t.Fatal(err)
	}
	runtime := Runtime{Config: Config{StateDirectory: dir, TelemostBinary: "/missing/orcheroute-telemost"}, CallServer: manager}
	room := "https://telemost.yandex.ru/j/01234567890123"
	if status, _ := runtime.saveTelemost(map[string]any{"enabled": true}); status != http.StatusBadRequest {
		t.Fatal("room not required")
	}
	before, _ := json.Marshal(manager.PublicConfig())
	if status, _ := runtime.saveTelemost(map[string]any{"enabled": true, "room": room}); status != http.StatusAccepted {
		t.Fatal("valid configuration was rejected")
	}
	after, _ := json.Marshal(manager.PublicConfig())
	if string(before) != string(after) {
		t.Fatal("Telemost modified WorkSpace settings")
	}
	status := runtime.getTelemost()
	encoded, _ := json.Marshal(status)
	if !status.Enabled || !status.RoomConfigured || status.Joined || strings.Contains(string(encoded), room) {
		t.Fatal("invalid or secret-bearing public status")
	}
	runtime.reconcileTelemostOnce(t.Context(), &telemostRouter{runtime: &runtime})
	if runtime.getTelemost().Error != "telemost_dependency_missing" {
		t.Fatal("missing carrier was not reported")
	}
}
