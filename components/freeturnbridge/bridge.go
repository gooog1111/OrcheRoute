// Package freeturnbridge is the isolated gomobile boundary for the optional
// VK TURN transport. It deliberately exposes only primitives and JSON so the
// upstream dependency can evolve without becoming part of OrcheRoute's core
// API or dependency graph.
package freeturnbridge

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	callprofile "github.com/gooog1111/orcheroute/internal/calltransport/profile"
	_ "github.com/gooog1111/orcheroute/mobilecore"
	upstream "github.com/samosvalishe/free-turn-proxy/mobile"
)

type EventSink interface {
	OnState(state string, streams, total int, errMsg string)
	OnLog(level, msg string, unixMillis int64)
	OnCaptcha(url string)
}

type Protector interface {
	Protect(fd int) bool
}

func Version() string { return upstream.Version() }

func DefaultConfigJSON() string { return upstream.DefaultConfigJSON() }

func ValidateConfig(configJSON string) string { return upstream.ValidateConfig(configJSON) }

func ConfigFromOrcheRouteProfile(encodedProfile, listenAddress string) (string, error) {
	profile, err := callprofile.Decode(encodedProfile, time.Now())
	if err != nil {
		return "", err
	}
	if profile.Provider != callprofile.WorkspaceProvider {
		return "", fmt.Errorf("call_transport_workspace_required")
	}
	if strings.TrimSpace(listenAddress) == "" {
		listenAddress = "127.0.0.1:19000"
	}
	var config map[string]any
	if err := json.Unmarshal([]byte(upstream.DefaultConfigJSON()), &config); err != nil {
		return "", err
	}
	config["peer"] = profile.PeerAddress
	config["clientId"] = profile.VLESSUUID
	config["provider"] = profile.Provider
	config["routes"] = false
	if profile.UsesPacketTunnel() {
		key, decodeErr := base64.RawURLEncoding.DecodeString(profile.PacketTunnel.ObfuscationKey)
		if decodeErr != nil {
			return "", fmt.Errorf("packet tunnel obfuscation key: %w", decodeErr)
		}
		config["proxy"] = map[string]any{"mode": "udp", "listen": listenAddress, "bond": false}
		config["obf"] = map[string]any{"profile": profile.PacketTunnel.ObfuscationProfile, "key": hex.EncodeToString(key)}
		config["tunnel"] = map[string]any{"mode": profile.PacketTunnel.Mode, "config": profile.PacketTunnel.Config, "mtu": 1280}
	} else {
		config["proxy"] = map[string]any{"mode": "tcp", "listen": listenAddress, "bond": true}
	}
	config["vk"] = map[string]any{
		"links": profile.AllInvitationURLs(), "manualCaptcha": false,
		"platform": "mobile", "streamsPerCred": 10,
	}
	payload, err := json.Marshal(config)
	if err != nil {
		return "", err
	}
	return string(payload), nil
}

func Start(configJSON string) error { return upstream.Start(configJSON) }

func StartTunnel(configJSON string, tunFD int) error { return upstream.StartTunnel(configJSON, tunFD) }

func Restart(configJSON string) error { return upstream.Restart(configJSON, 0) }

func RestartTunnel(configJSON string, tunFD int) error { return upstream.Restart(configJSON, tunFD) }

func UsesPacketTunnel(encodedProfile string) bool {
	profile, err := callprofile.Decode(encodedProfile, time.Now())
	return err == nil && profile.UsesPacketTunnel()
}

func TunnelParamsJSON(encodedProfile string) (string, error) {
	profile, err := callprofile.Decode(encodedProfile, time.Now())
	if err != nil {
		return "", err
	}
	if !profile.UsesPacketTunnel() {
		return "", fmt.Errorf("packet tunnel is not configured")
	}
	params, err := upstream.ParseTunnelConfig(profile.PacketTunnel.Config, 1280)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(map[string]any{
		"addresses": params.Addresses, "dns": params.DNS,
		"allowed_ips": params.AllowedIPs, "mtu": params.MTU,
	})
	return string(payload), err
}

func TunnelStatsJSON() string {
	stats := upstream.TunnelStats()
	payload, err := json.Marshal(map[string]any{
		"up": stats.Up, "rx_bytes": stats.RxBytes, "tx_bytes": stats.TxBytes,
		"handshake_age_sec": stats.HandshakeAgeSec,
	})
	if err != nil {
		return `{"up":false,"handshake_age_sec":-1}`
	}
	return string(payload)
}

func Stop() { upstream.Stop() }

func Wake() { upstream.Wake() }

func Reconnect() { upstream.Reconnect() }

func SetStateDir(path string) { upstream.SetStateDir(path) }

func SetDNSServers(servers string) { upstream.SetDNSServers(servers) }

func SetEventSink(s EventSink) { upstream.SetEventSink(s) }

func SetProtect(p Protector) { upstream.SetProtect(p) }

func DumpLogs() string { return upstream.DumpLogs() }

func ClearLogs() { upstream.ClearLogs() }

func StateJSON() string {
	state := upstream.GetState()
	payload, err := json.Marshal(map[string]any{
		"state": state.State, "streams": state.Streams, "total": state.Total,
		"error": state.ErrMsg, "tx_total": state.TxTotal, "rx_total": state.RxTotal,
		"tx_rate": state.TxRate, "rx_rate": state.RxRate,
	})
	if err != nil {
		return `{"state":"error","error":"state_encode_failed"}`
	}
	return string(payload)
}
