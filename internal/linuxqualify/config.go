package linuxqualify

import "strings"

type Config struct {
	MihomoBinary string
	Interface    string
	Mark         int
	DNS          DNSConfig
	URLTests     []URLTarget
	TraceURL     string
	SpeedURL     string
	SpeedURLs    []string
	TCPWorkers   int
	URLWorkers   int
	SpeedWorkers int
	CoreProcs    int
	LocalOnly    bool
	OpeningURL   string
	OpeningMode  string
}

// Each URL/speed worker starts its own Mihomo process. Scale the budget to the
// CPU allocation, leaving one logical CPU outside the URL worker budget.
func ConfigForCPU(cpus int) Config {
	config := DefaultConfig()
	cpus = max(1, cpus)
	config.TCPWorkers = min(config.TCPWorkers, min(cpus, config.TCPWorkers)*8)
	config.URLWorkers = min(config.URLWorkers, max(1, cpus-1))
	config.SpeedWorkers = min(config.SpeedWorkers, max(1, cpus/2))
	config.CoreProcs = 1
	return config
}

// A manual limit replaces the automatic worker counts, not the one-CPU cap
// of each child process. The speed stage never exceeds its global budget.
func ConfigForWorkers(cpus, limit int) Config {
	config := ConfigForCPU(cpus)
	if limit > 0 {
		config.TCPWorkers, config.URLWorkers = limit, limit
		config.SpeedWorkers = min(DefaultConfig().SpeedWorkers, limit)
	}
	return config
}

type URLTarget struct {
	URL        string
	StatusCode int
}

type DNSConfig struct {
	CacheAlgorithm string
	Bootstrap      []string
	Proxy          []string
	VPNUnderlay    []string
}

func DefaultConfig() Config {
	return Config{
		MihomoBinary: "/opt/orcheroute/bin/mihomo",
		URLTests: []URLTarget{
			{URL: "https://www.gstatic.com/generate_204", StatusCode: 204},
			{URL: "https://cp.cloudflare.com/generate_204", StatusCode: 204},
			{URL: "https://www.msftconnecttest.com/connecttest.txt", StatusCode: 200},
		},
		TraceURL: "https://www.cloudflare.com/cdn-cgi/trace",
		SpeedURL: "https://cachefly.cachefly.net/10mb.test", TCPWorkers: 128, URLWorkers: 80, SpeedWorkers: 6,
		SpeedURLs: []string{"https://speed.cloudflare.com/__down?bytes={bytes}", "https://proof.ovh.net/files/100Mb.dat"},
	}
}

func CoreConfig(config Config, proxy map[string]any, port int) map[string]any {
	if config.LocalOnly {
		return map[string]any{
			"mixed-port": port, "bind-address": "127.0.0.1", "allow-lan": false, "mode": "rule", "log-level": "silent",
			"dns": map[string]any{"enable": false}, "find-process-mode": "off",
			"rules": []string{"IP-CIDR,127.0.0.1/32,DIRECT,no-resolve", "MATCH,REJECT"},
		}
	}
	candidate := cloneMap(proxy)
	candidate["interface-name"] = config.Interface
	candidate["routing-mark"] = config.Mark
	underlayName := "QUALIFY-UNDERLAY-DNS"
	return map[string]any{
		"mixed-port": port, "bind-address": "127.0.0.1", "allow-lan": false, "mode": "rule", "log-level": "silent", "ipv6": false,
		"dns":     map[string]any{"enable": true, "ipv6": false, "cache-algorithm": cacheAlgorithm(config.DNS.CacheAlgorithm), "default-nameserver": config.DNS.Bootstrap, "nameserver": bindResolvers(config.DNS.Proxy, candidate["name"].(string)), "proxy-server-nameserver": bindResolvers(config.DNS.VPNUnderlay, underlayName)},
		"proxies": []map[string]any{{"name": underlayName, "type": "direct", "udp": true, "ip-version": "ipv4", "interface-name": config.Interface, "routing-mark": config.Mark}, candidate},
		"rules":   []string{"MATCH," + candidate["name"].(string)},
	}
}

func bindResolvers(values []string, outbound string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			result = append(result, value+"#"+outbound)
		}
	}
	return result
}
func cacheAlgorithm(value string) string {
	if value == "" {
		return "arc"
	}
	return value
}
func cloneMap(value map[string]any) map[string]any {
	result := make(map[string]any, len(value))
	for key, item := range value {
		result[key] = item
	}
	return result
}
