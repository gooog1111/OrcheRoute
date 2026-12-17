package mobilecore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/netip"
	"strings"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
	mobileparser "github.com/gooog1111/orcheroute/internal/core/parser"
)

// ParseSubscriptionWithTelemost is for clients that can start the native
// transport. Resulting nodes require activation and are not Mihomo proxies.
func ParseSubscriptionWithTelemost(linksJSON, source string) string {
	var links []string
	if json.Unmarshal([]byte(linksJSON), &links) != nil || strings.TrimSpace(source) == "" {
		return encode(map[string]any{"ok": false, "error": map[string]string{"error": "invalid_request"}})
	}
	var ordinary []string
	var special []map[string]any
	bad := 0
	seen := make(map[[32]byte]bool)
	now := time.Now()
	for _, link := range links {
		link = strings.TrimSpace(link)
		if !strings.HasPrefix(strings.ToLower(link), wire.Prefix) {
			ordinary = append(ordinary, link)
			continue
		}
		entry, err := wire.Decode(link, now)
		if err != nil {
			bad++
			continue
		}
		fingerprint := sha256.Sum256([]byte(entry.Room + "\x00" + entry.ClientID))
		if seen[fingerprint] {
			continue
		}
		seen[fingerprint] = true
		name := entry.Name
		if name == "" {
			name = "Телемост"
		}
		special = append(special, map[string]any{
			"name": strings.ToUpper(source) + "-" + hex.EncodeToString(fingerprint[:6]) + " " + name,
			"type": "telemost", "profile": link,
		})
	}
	result, err := mobileparser.ParseSubscription(ordinary, source)
	if err != nil {
		return encode(map[string]any{"ok": false, "error": map[string]string{"error": err.Error()}})
	}
	result.Proxies = append(result.Proxies, special...)
	if bad > 0 {
		result.Errors["telemost_invalid_or_expired_profile"] = bad
	}
	return encode(map[string]any{"ok": true, "result": result})
}

// BuildTelemostProfileConfig connects Mihomo to a native Telemost adapter on
// loopback. A platform must start the adapter and verify its readiness first.
// The provider room and its credentials never enter the Mihomo configuration.
func BuildTelemostProfileConfig(profile, adapterJSON, routesJSON, dnsJSON string) string {
	entry, err := wire.Decode(profile, time.Now())
	if err != nil {
		return encode(map[string]any{"ok": false, "error": map[string]string{"error": err.Error()}})
	}
	var endpoint struct {
		Status   string `json:"status"`
		Address  string `json:"address"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if json.Unmarshal([]byte(adapterJSON), &endpoint) != nil || endpoint.Status != "ready" || !localTelemostCredential(endpoint.Username) || !localTelemostCredential(endpoint.Password) {
		return encode(map[string]any{"ok": false, "error": map[string]string{"error": "telemost_adapter_not_ready"}})
	}
	address, err := netip.ParseAddrPort(endpoint.Address)
	if err != nil || address.Addr() != netip.MustParseAddr("127.0.0.1") || address.Port() == 0 {
		return encode(map[string]any{"ok": false, "error": map[string]string{"error": "telemost_invalid_local_listener"}})
	}
	name := entry.Name
	if name == "" {
		name = "Телемост"
	}
	local := map[string]any{
		"name": name, "type": "socks5", "server": address.Addr().String(), "port": address.Port(), "udp": false,
		"username": endpoint.Username, "password": endpoint.Password,
	}
	if entry.Gateway != nil {
		return buildTelemostGatewayConfig(entry, name, local, routesJSON, dnsJSON)
	}
	proxy, err := json.Marshal(local)
	if err != nil {
		return encode(map[string]any{"ok": false, "error": map[string]string{"error": "telemost_proxy_encode_failed"}})
	}
	return buildMobileProxyConfig(string(proxy), routesJSON, dnsJSON)
}

func buildTelemostGatewayConfig(entry wire.Entry, name string, local map[string]any, routesJSON, dnsJSON string) string {
	host, _, _ := strings.Cut(wire.GatewayAddress, ":")
	// This generated name differs even if the user's label collides with it.
	carrierName := name + " [Telemost carrier]"
	local["name"] = carrierName
	proxy, _ := json.Marshal(map[string]any{
		"name": name, "type": "http", "server": host, "port": 443, "tls": true,
		"fingerprint": entry.Gateway.CertPin, "skip-cert-verify": false,
		"username": entry.ClientID, "password": entry.Gateway.AuthKey, "dialer-proxy": carrierName,
	})
	var result struct {
		OK     bool `json:"ok"`
		Result struct {
			Config string `json:"config"`
			Node   any    `json:"node"`
		} `json:"result"`
	}
	raw := buildMobileProxyConfig(string(proxy), routesJSON, dnsJSON)
	if json.Unmarshal([]byte(raw), &result) != nil || !result.OK {
		return raw
	}
	var config map[string]any
	if json.Unmarshal([]byte(result.Result.Config), &config) != nil {
		return encode(map[string]any{"ok": false, "error": map[string]string{"error": "telemost_proxy_encode_failed"}})
	}
	proxies, ok := config["proxies"].([]any)
	if !ok || len(proxies) != 1 {
		return encode(map[string]any{"ok": false, "error": map[string]string{"error": "telemost_proxy_encode_failed"}})
	}
	config["proxies"] = append(proxies, local)
	payload, err := json.Marshal(config)
	if err != nil {
		return encode(map[string]any{"ok": false, "error": map[string]string{"error": "telemost_proxy_encode_failed"}})
	}
	return encode(map[string]any{"ok": true, "result": map[string]any{"config": string(payload), "node": result.Result.Node}})
}

func localTelemostCredential(value string) bool {
	decoded, err := hex.DecodeString(value)
	return err == nil && len(decoded) == 16
}
