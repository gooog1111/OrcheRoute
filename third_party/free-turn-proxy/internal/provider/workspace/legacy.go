package workspace

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/google/uuid"
	"github.com/samosvalishe/free-turn-proxy/internal/provider"
)

// The classic WorkSpace guest client uses call/<id> and WIM allocation, not
// an encoded VK Calls joinLink. These parameters follow the shipped web client.
func (p *Provider) allocateLegacy(ctx context.Context, session string) (provider.Credentials, error) {
	query := url.Values{"t": {p.guestSN}, "type": {"voip"}, "ts": {strconv.FormatInt(p.guestTS, 10)},
		"k": {workspaceClientFields().Get("k")}, "aimsid": {session}, "r": {uuid.NewString()}, "f": {"json"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, workspaceAPI+"wim/webrtc/alloc?"+query.Encode(), nil)
	if err != nil {
		return provider.Credentials{}, fmt.Errorf("guest allocation request invalid")
	}
	response, err := p.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return provider.Credentials{}, ctx.Err()
		}
		return provider.Credentials{}, fmt.Errorf("guest allocation: %w", errTemporaryRequest)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		if response.StatusCode == 408 || response.StatusCode == 429 || response.StatusCode >= 500 {
			return provider.Credentials{}, fmt.Errorf("guest allocation HTTP %d: %w", response.StatusCode, errTemporaryRequest)
		}
		return provider.Credentials{}, fmt.Errorf("guest allocation HTTP %d", response.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, (512<<10)+1))
	if err != nil {
		return provider.Credentials{}, fmt.Errorf("guest allocation read: %w", errTemporaryRequest)
	}
	if len(raw) > 512<<10 {
		return provider.Credentials{}, fmt.Errorf("guest allocation response too large")
	}
	var result struct {
		Response struct {
			StatusCode int
			Data       struct {
				ICEConfig string `json:"ice_config"`
			}
		}
	}
	if json.Unmarshal(raw, &result) != nil {
		return provider.Credentials{}, fmt.Errorf("guest allocation response invalid")
	}
	if result.Response.StatusCode != 200 {
		return provider.Credentials{}, fmt.Errorf("guest allocation rejected, status %d", result.Response.StatusCode)
	}
	return legacyCredentials(result.Response.Data.ICEConfig, p.udp)
}

func legacyCredentials(raw string, udp bool) (provider.Credentials, error) {
	var entries []struct {
		URLs           json.RawMessage `json:"urls"`
		URL            string          `json:"url"`
		Username       string          `json:"username"`
		Credential     string          `json:"credential"`
		CredentialType string          `json:"credentialType"`
	}
	if json.Unmarshal([]byte(raw), &entries) != nil {
		return provider.Credentials{}, fmt.Errorf("guest ICE configuration invalid")
	}
	var result provider.Credentials
	for _, entry := range entries {
		if entry.Username == "" || entry.Credential == "" || (entry.CredentialType != "" && entry.CredentialType != "password") {
			continue
		}
		var urls []string
		if json.Unmarshal(entry.URLs, &urls) != nil {
			var single string
			if json.Unmarshal(entry.URLs, &single) == nil {
				urls = []string{single}
			}
		}
		if len(urls) == 0 && entry.URL != "" {
			urls = []string{entry.URL}
		}
		var reply callsReply
		reply.TURN.Username, reply.TURN.Credential, reply.TURN.URLs = entry.Username, entry.Credential, urls
		credentials, err := turnCredentials(reply, udp)
		if err != nil {
			continue
		}
		if result.User == "" {
			result = credentials
		} else if result.User == credentials.User && result.Pass == credentials.Pass {
			result.ServerAddrs = append(result.ServerAddrs, credentials.ServerAddrs...)
		}
	}
	if result.User == "" {
		return result, fmt.Errorf("guest allocation did not issue usable TURN credentials")
	}
	return result, nil
}
