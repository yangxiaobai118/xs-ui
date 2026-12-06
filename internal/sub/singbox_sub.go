package sub

import (
	"encoding/json"
	"strings"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/singbox"
	"github.com/yangxiaobai118/xs-ui/v3/internal/xray"
)

// singboxSubLinks renders the raw subscription links of every sing-box client
// that shares the subscription id, and folds its stored counters into the
// traffic snapshot the subscription page shows.
func (s *SubService) singboxSubLinks(subId, host string) ([]string, []string, int64, xray.ClientTraffic) {
	var traffic xray.ClientTraffic
	subId = strings.TrimSpace(subId)
	if subId == "" {
		return nil, nil, 0, traffic
	}
	var clients []model.SingboxClient
	if err := database.GetDB().Where("sub_id = ?", subId).Order("id ASC").Find(&clients).Error; err != nil {
		return nil, nil, 0, traffic
	}
	if len(clients) == 0 {
		return nil, nil, 0, traffic
	}
	inbounds := map[int]*model.SingboxInbound{}
	var links []string
	var emails []string
	hasEnabled := false
	for _, client := range clients {
		if client.ExpiryTime > 0 && (traffic.ExpiryTime == 0 || client.ExpiryTime < traffic.ExpiryTime) {
			traffic.ExpiryTime = client.ExpiryTime
		}
		traffic.Up += client.Up
		traffic.Down += client.Down
		inbound, ok := inbounds[client.InboundId]
		if !ok {
			var row model.SingboxInbound
			if err := database.GetDB().First(&row, client.InboundId).Error; err == nil {
				inbound = &row
			}
			inbounds[client.InboundId] = inbound
		}
		if inbound == nil || !inbound.Enable {
			continue
		}
		var tlsClient map[string]any
		if inbound.TlsId != nil {
			var row model.SingboxTLS
			if err := database.GetDB().First(&row, *inbound.TlsId).Error; err == nil {
				_ = json.Unmarshal([]byte(row.Client), &tlsClient)
			}
		}
		linkHost := host
		if inbound.FrontDomain != "" {
			linkHost = inbound.FrontDomain
		}
		for _, entry := range singbox.BuildLinks(inbound, []model.SingboxClient{client}, linkHost, tlsClient) {
			if entry.Link == "" {
				continue
			}
			links = append(links, entry.Link)
			emails = append(emails, client.Name)
			if client.Enable {
				hasEnabled = true
			}
			traffic.Up += client.Up
			traffic.Down += client.Down
			if client.ExpiryTime > 0 && (traffic.ExpiryTime == 0 || client.ExpiryTime < traffic.ExpiryTime) {
				traffic.ExpiryTime = client.ExpiryTime
			}
		}
	}
	traffic.Enable = hasEnabled
	return links, emails, 0, traffic
}
