package service

import (
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
)

// ClientLinksByEmail returns sing-box share links for every inbound the name
// is attached to, so a panel client can expose both cores in one place.
func (s *SingboxService) ClientLinksByEmail(host, name string) ([]string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, nil
	}
	var clients []model.SingboxClient
	if err := database.GetDB().
		Where("name = ? AND enable = ?", name, true).
		Find(&clients).Error; err != nil {
		return nil, err
	}
	seen := map[int]bool{}
	links := make([]string, 0, len(clients))
	for index := range clients {
		inboundID := clients[index].InboundId
		if seen[inboundID] {
			continue
		}
		seen[inboundID] = true
		inbound, err := s.GetInbound(inboundID)
		if err != nil || !inbound.Enable {
			continue
		}
		rendered, err := s.ClientLinks(inboundID, host)
		if err != nil {
			continue
		}
		for _, link := range rendered {
			if link.Name != name {
				continue
			}
			if link.Link != "" {
				links = append(links, link.Link)
			}
		}
	}
	return links, nil
}
