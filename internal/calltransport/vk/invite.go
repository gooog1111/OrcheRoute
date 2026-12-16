package vk

import (
	"fmt"
	"net/url"
	"strings"
)

type Invitation struct {
	Token        string
	CanonicalURL string
	Provider     string
}

func ParseInvitation(raw string) (Invitation, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme != "https" {
		return Invitation{}, fmt.Errorf("call_transport_vk_invalid_invitation")
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "calls.myteam.mail.ru" || host == "call.myteam.mail.ru" || host == "myteam.mail.ru" {
		if parsed.User != nil || parsed.Port() != "" {
			return Invitation{}, fmt.Errorf("call_transport_workspace_invalid_invitation")
		}
		code := ""
		switch {
		case host == "calls.myteam.mail.ru" && strings.HasPrefix(parsed.Path, "/join/"): code = strings.TrimPrefix(parsed.Path, "/join/")
		case host == "call.myteam.mail.ru": code = strings.TrimPrefix(parsed.Path, "/")
		case host == "myteam.mail.ru" && parsed.Path == "/webim/call.html":
			if values := parsed.Query()["call_id"]; len(values) == 1 { code = values[0] }
		}
		if code == "" || strings.ContainsFunc(code, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
		}) {
			return Invitation{}, fmt.Errorf("call_transport_workspace_invalid_invitation")
		}
		canonical := "https://call.myteam.mail.ru/" + code
		if host == "calls.myteam.mail.ru" { canonical = "https://calls.myteam.mail.ru/join/" + code }
		return Invitation{Token: code, CanonicalURL: canonical, Provider: "workspace"}, nil
	}
	if host != "vk.com" && host != "www.vk.com" && host != "vk.ru" && host != "www.vk.ru" {
		return Invitation{}, fmt.Errorf("call_transport_vk_invalid_invitation_host")
	}
	const prefix = "/call/join/"
	if !strings.HasPrefix(parsed.EscapedPath(), prefix) {
		return Invitation{}, fmt.Errorf("call_transport_vk_invalid_invitation_path")
	}
	token, err := url.PathUnescape(strings.TrimPrefix(parsed.EscapedPath(), prefix))
	if err != nil || token == "" || strings.ContainsAny(token, "/\\?#") {
		return Invitation{}, fmt.Errorf("call_transport_vk_invalid_invitation_token")
	}
	return Invitation{Token: token, CanonicalURL: "https://vk.com/call/join/" + url.PathEscape(token), Provider: "vk"}, nil
}
