//go:build linux

package serverruntime

import (
	"context"
	"crypto/sha256"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"

	madapter "github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/component/geodata"
	mconstant "github.com/metacubex/mihomo/constant"
	mrules "github.com/metacubex/mihomo/rules"
)

var errTelemostRouteUnavailable = errors.New("telemost_route_policy_unavailable")
var errTelemostRouteRejected = errors.New("telemost_route_rejected")
var telemostTransportRule = regexp.MustCompile(`^\(\(NETWORK,(TCP|UDP)\),\(DST-PORT,[0-9][0-9-]*\)\)$`)

var telemostRuleSets = []struct{ file, target string }{
	{"block", "REJECT"}, {"direct", "DIRECT-EGRESS"}, {"proxy", "ACTIVE"},
}

type telemostRouter struct {
	runtime *Runtime
	mu      sync.Mutex
	hash    [32]byte
	rules   []mconstant.Rule
}

type telemostMihomoConfig struct {
	Mode           string           `json:"mode"`
	Rules          []string         `json:"rules"`
	Proxies        []map[string]any `json:"proxies"`
	ProxyProviders map[string]struct {
		Type     string         `json:"type"`
		Path     string         `json:"path"`
		Override map[string]any `json:"override"`
	} `json:"proxy-providers"`
	RuleProviders map[string]struct {
		Type     string `json:"type"`
		Behavior string `json:"behavior"`
		Format   string `json:"format"`
		Path     string `json:"path"`
	} `json:"rule-providers"`
}

func (r *telemostRouter) dial(ctx context.Context, host string, address netip.AddrPort) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if !address.IsValid() || address.Port() == 0 {
		return nil, errTelemostRouteUnavailable
	}
	runtime := r.runtime
	configured, err := runtime.mihomo(ctx, http.MethodGet, "/configs", nil)
	if err != nil || !strings.EqualFold(stringValue(configured["mode"]), "rule") {
		return nil, errTelemostRouteUnavailable
	}
	var config telemostMihomoConfig
	if err := readJSON(filepath.Join(runtime.Config.ConfigDirectory, "config.json"), &config); err != nil || !validTelemostMihomoConfig(config, runtime.Config.StateDirectory) {
		return nil, errTelemostRouteUnavailable
	}
	rules, err := r.loadRules(config)
	if err != nil {
		return nil, err
	}
	target := matchTelemostRule(rules, host, address)
	// Consult the live selectors rather than the defaults on disk. A stopped
	// core or missing selection is not permission to fall back to direct.
	for i := 0; target == "DEFAULT" || target == "ACTIVE"; i++ {
		if i >= 2 {
			return nil, errTelemostRouteUnavailable
		}
		group, err := runtime.mihomo(ctx, http.MethodGet, "/proxies/"+target, nil)
		if err != nil {
			return nil, errTelemostRouteUnavailable
		}
		target = stringValue(group["now"])
	}
	if target == "REJECT" || target == "REJECT-DROP" {
		return nil, errTelemostRouteRejected
	}
	proxy, err := r.outbound(config, target)
	if err != nil {
		return nil, err
	}
	// Keep the checked IP through the outbound handshake. In particular do
	// not send Host, so neither the provider nor a direct dial can re-resolve.
	return proxy.DialContext(ctx, &mconstant.Metadata{NetWork: mconstant.TCP, DstIP: address.Addr(), DstPort: address.Port()})
}

func validTelemostMihomoConfig(config telemostMihomoConfig, stateDir string) bool {
	if config.Mode != "rule" || len(config.Rules) != len(telemostRuleSets)+1 || config.Rules[len(config.Rules)-1] != "MATCH,DEFAULT" {
		return false
	}
	for i, rule := range telemostRuleSets {
		if config.Rules[i] != "RULE-SET,routes-"+rule.file+","+rule.target {
			return false
		}
		p := config.RuleProviders["routes-"+rule.file]
		if p.Type != "file" || p.Format != "text" || p.Behavior != "classical" ||
			filepath.Clean(p.Path) != filepath.Join(stateDir, "rules", rule.file+".txt") {
			return false
		}
	}
	return true
}

func (r *telemostRouter) loadRules(config telemostMihomoConfig) ([]mconstant.Rule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var data [][]byte
	h := sha256.New()
	for _, list := range telemostRuleSets {
		path := config.RuleProviders["routes-"+list.file].Path
		raw, err := os.ReadFile(path)
		if err != nil || len(raw) > 4<<20 {
			return nil, errTelemostRouteUnavailable
		}
		_, _ = h.Write([]byte(list.file + "\x00"))
		_, _ = h.Write(raw)
		data = append(data, raw)
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	if r.rules != nil && sum == r.hash {
		return r.rules, nil
	}
	result := make([]mconstant.Rule, 0)
	for i, list := range telemostRuleSets {
		for _, raw := range strings.Split(string(data[i]), "\n") {
			line := strings.TrimSpace(raw)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			typ, payload, ok := strings.Cut(line, ",")
			if !ok || payload == "" {
				return nil, errTelemostRouteUnavailable
			}
			if typ == "GEOIP" || typ == "GEOSITE" {
				// Use the very files loaded by the configured Mihomo instance;
				// do not silently initialize or download replacements here.
				filename, kind := "geoip.dat", mconstant.GeoipName
				if typ == "GEOSITE" {
					filename, kind = "geosite.dat", mconstant.GeositeName
				}
				if _, err := os.Stat(filepath.Join(r.runtime.Config.StateDirectory, filename)); err != nil {
					return nil, errTelemostRouteUnavailable
				}
				if err := geodata.Verify(kind); err != nil {
					return nil, errTelemostRouteUnavailable
				}
			}
			switch typ {
			case "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD", "DOMAIN-WILDCARD", "DOMAIN-REGEX", "IP-CIDR", "IP-CIDR6", "GEOIP", "GEOSITE", "NETWORK", "DST-PORT":
			case "AND":
				if !telemostTransportRule.MatchString(payload) {
					return nil, errTelemostRouteUnavailable
				}
			default:
				return nil, errTelemostRouteUnavailable
			}
			rule, err := mrules.ParseRule(typ, payload, list.target, nil, nil)
			if err != nil {
				return nil, errTelemostRouteUnavailable
			}
			result = append(result, rule)
		}
	}
	r.hash, r.rules = sum, result
	return result, nil
}

func matchTelemostRule(rules []mconstant.Rule, host string, address netip.AddrPort) string {
	if _, err := netip.ParseAddr(host); err == nil {
		host = ""
	}
	md := &mconstant.Metadata{NetWork: mconstant.TCP, Host: strings.TrimSuffix(strings.ToLower(host), "."), DstIP: address.Addr(), DstPort: address.Port()}
	for _, rule := range rules {
		if matched, proxy := rule.Match(md, mconstant.RuleMatchHelper{}); matched {
			return proxy
		}
	}
	return "DEFAULT"
}

func (r *telemostRouter) outbound(config telemostMihomoConfig, name string) (mconstant.Proxy, error) {
	if name == "" {
		return nil, errTelemostRouteUnavailable
	}
	var selected map[string]any
	for _, candidate := range config.Proxies {
		if candidate["name"] == name {
			selected = candidate
			break
		}
	}
	if selected == nil {
		for _, pool := range []string{"primary", "emergency", "whitelist"} {
			provider := config.ProxyProviders[pool]
			path := filepath.Join(r.runtime.Config.StateDirectory, "providers", pool+".json")
			if provider.Type != "file" || filepath.Clean(provider.Path) != path {
				return nil, errTelemostRouteUnavailable
			}
			var state struct {
				Proxies []map[string]any `json:"proxies"`
			}
			if err := readJSON(path, &state); err != nil {
				return nil, errTelemostRouteUnavailable
			}
			for _, candidate := range state.Proxies {
				if candidate["name"] != name {
					continue
				}
				for k, v := range provider.Override {
					candidate[k] = v
				}
				if selected != nil && !reflect.DeepEqual(selected, candidate) {
					return nil, errTelemostRouteUnavailable
				}
				selected = candidate
			}
		}
	}
	if selected == nil || stringValue(selected["dialer-proxy"]) != "" {
		return nil, errTelemostRouteUnavailable
	}
	// Reproduce the configured proxy completely, not a local mixed-port
	// connection that could sniff and rewrite the pinned destination again.
	return madapter.ParseProxy(selected)
}

func initTelemostGeo(directory string) {
	mconstant.SetHomeDir(directory)
	geodata.SetGeodataMode(true)
}
