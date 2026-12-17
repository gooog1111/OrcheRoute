package mobilecore

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gooog1111/orcheroute/components/telemostbridge/wire"
	mihomoadapter "github.com/metacubex/mihomo/adapter"
)

func TestBuildTelemostUsesOnlyLocalTCPAdapter(t *testing.T) {
	profile := wire.Profile{Room: "01234567890123", ClientID: strings.Repeat("12", 16), KeyHex: strings.Repeat("34", 32)}
	uri, err := wire.Encode(wire.Entry{Profile: profile, Name: "Телемост"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	routes := `{"default":"proxy","lists":{"direct":[],"proxy":[],"block":[]}}`
	dns := `{"direct":["1.1.1.1"],"proxy":["https://1.1.1.1/dns-query"],"vpn_underlay":["1.1.1.1"],"bootstrap":["1.1.1.1"]}`
	var response struct {
		OK     bool `json:"ok"`
		Result struct {
			Config string `json:"config"`
		} `json:"result"`
	}
	user, pass := strings.Repeat("56", 16), strings.Repeat("78", 16)
	adapter := `{"status":"ready","address":"127.0.0.1:19011","username":"` + user + `","password":"` + pass + `"}`
	answer := BuildTelemostProfileConfig(uri, adapter, routes, dns)
	if err := json.Unmarshal([]byte(answer), &response); err != nil || !response.OK {
		t.Fatalf("no config produced for the local adapter: %s", answer)
	}
	if strings.Contains(answer, profile.KeyHex) || strings.Contains(answer, profile.ClientID) || strings.Contains(answer, profile.Room) {
		t.Fatal("transport credentials are exposed in the Mihomo config")
	}
	var config struct {
		Proxies []map[string]any `json:"proxies"`
	}
	if err := json.Unmarshal([]byte(response.Result.Config), &config); err != nil || len(config.Proxies) != 1 {
		t.Fatal("configuration does not have exactly one proxy")
	}
	proxy := config.Proxies[0]
	if proxy["server"] != "127.0.0.1" || proxy["port"] != float64(19011) || proxy["type"] != "socks5" || proxy["udp"] != false || proxy["username"] != user || proxy["password"] != pass {
		t.Fatal("configuration did not use a local TCP-only SOCKS adapter")
	}
	if bad := BuildTelemostProfileConfig(uri, strings.Replace(adapter, "127.0.0.1", "192.0.2.1", 1), routes, dns); !strings.Contains(bad, "telemost_invalid_local_listener") {
		t.Fatal("non-loopback adapter was accepted")
	}
	if bad := BuildTelemostProfileConfig(uri, `{"status":"starting"}`, routes, dns); !strings.Contains(bad, "telemost_adapter_not_ready") {
		t.Fatal("an unready adapter was accepted")
	}
}

func TestParseTelemostOptInKeepsOrdinaryNodes(t *testing.T) {
	p := wire.Profile{Room: "01234567890123", ClientID: strings.Repeat("12", 16), KeyHex: strings.Repeat("34", 32)}
	uri, err := wire.Encode(wire.Entry{Profile: p}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	links, err := json.Marshal([]string{"vless://11111111-1111-4111-8111-111111111111@example.test:443?encryption=none#Test", uri, uri, wire.Prefix + "bad"})
	if err != nil {
		t.Fatal(err)
	}
	var response struct {
		OK     bool `json:"ok"`
		Result struct {
			Proxies []map[string]any `json:"proxies"`
			Errors  map[string]int   `json:"errors"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(ParseSubscriptionWithTelemost(string(links), "test")), &response); err != nil || !response.OK ||
		len(response.Result.Proxies) != 2 || response.Result.Proxies[0]["type"] != "vless" || response.Result.Proxies[1]["type"] != "telemost" || response.Result.Errors["telemost_invalid_or_expired_profile"] != 1 {
		t.Fatal("opt-in parser did not preserve the ordinary node and add only one validated Telemost connection")
	}
}

func TestBuildTelemostPinsServerAndChainsThroughLocalCarrier(t *testing.T) {
	p := wire.Profile{Room: "01234567890123", ClientID: strings.Repeat("12", 16), KeyHex: strings.Repeat("34", 32)}
	gateway := wire.Gateway{CertPin: strings.Repeat("56", 32), AuthKey: strings.Repeat("78", 32)}
	uri, err := wire.Encode(wire.Entry{Profile: p, Gateway: &gateway}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	localUser, localPassword := strings.Repeat("aa", 16), strings.Repeat("bb", 16)
	adapter := `{"status":"ready","address":"127.0.0.1:19011","username":"` + localUser + `","password":"` + localPassword + `"}`
	routes := `{"default":"proxy","lists":{"direct":[],"proxy":[],"block":[]}}`
	dns := `{"direct":["1.1.1.1"],"proxy":["https://1.1.1.1/dns-query"],"vpn_underlay":["1.1.1.1"],"bootstrap":["1.1.1.1"]}`
	var response struct {
		OK     bool `json:"ok"`
		Result struct {
			Config string `json:"config"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(BuildTelemostProfileConfig(uri, adapter, routes, dns)), &response); err != nil || !response.OK {
		t.Fatal("could not build the gateway chain")
	}
	var config struct {
		Proxies []map[string]any
	}
	if err := json.Unmarshal([]byte(response.Result.Config), &config); err != nil || len(config.Proxies) != 2 {
		t.Fatal("the gateway must have exactly two proxies")
	}
	main, local := config.Proxies[0], config.Proxies[1]
	if main["type"] != "http" || main["tls"] != true || main["fingerprint"] != gateway.CertPin || main["skip-cert-verify"] != false ||
		main["dialer-proxy"] != local["name"] || main["password"] != gateway.AuthKey || local["type"] != "socks5" || local["password"] != localPassword || local["server"] != "127.0.0.1" {
		t.Fatal("gateway pin, credential separation or carrier link is missing")
	}
	if strings.Contains(response.Result.Config, p.KeyHex) || strings.Contains(response.Result.Config, p.Room) {
		t.Fatal("outer transport credential entered Mihomo config")
	}
	for _, candidate := range config.Proxies {
		if _, err := mihomoadapter.ParseProxy(candidate); err != nil {
			t.Fatal("Mihomo rejected an adapter in the gateway chain")
		}
	}
}
