package session

import (
	"fmt"
	"net"

	"github.com/samosvalishe/free-turn-proxy/internal/config"
	"github.com/samosvalishe/free-turn-proxy/internal/logx"
	"github.com/samosvalishe/free-turn-proxy/internal/provider"
	"github.com/samosvalishe/free-turn-proxy/internal/provider/multi"
	"github.com/samosvalishe/free-turn-proxy/internal/provider/vk"
	"github.com/samosvalishe/free-turn-proxy/internal/provider/workspace"
)

// buildProvider создаёт экземпляр provider.Provider в зависимости от конфигурации.
func buildProvider(
	cfg *config.Client,
	dialer net.Dialer,
	solver vk.ManualSolverFunc,
	logger logx.Logger,
	total int,
) (provider.Provider, error) {
	switch cfg.Provider.Name {
	case config.ProviderWorkspace:
		if len(cfg.VK.Links) == 0 {
			return nil, fmt.Errorf("workspace: no links configured")
		}
		providers := make([]provider.Provider, 0, len(cfg.VK.Links))
		for _, link := range cfg.VK.Links {
			p, err := workspace.New(link, dialer, cfg.TURN.TransportUDP)
			if err != nil {
				for _, previous := range providers {
					previous.(*workspace.Provider).Close()
				}
				return nil, err
			}
			p.SetCaptchaSolver(vk.WorkspaceChallengeSolver(solver, dialer, string(cfg.VK.Platform), cfg.ClientID))
			providers = append(providers, p)
		}
		logger.Infof("workspace-provider: %d guest links, %d total streams", len(providers), total)
		if len(providers) == 1 {
			return providers[0], nil
		}
		return multi.New(providers), nil
	case config.ProviderVK:
		return nil, ErrWorkspaceRequired
	default:
		return nil, fmt.Errorf("unknown provider %q", cfg.Provider.Name)
	}
}
