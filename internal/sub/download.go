package sub

import (
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
)

// Subscription download formats accepted by the panel-origin renderer.
const (
	SubscriptionFormatStandard = "standard"
	SubscriptionFormatJSON     = "json"
	SubscriptionFormatClash    = "clash"
)

var ErrSubscriptionDownloadUnavailable = errors.New("subscription is unavailable")

// RenderSubscriptionDownload renders one subscription through this server without a
// second HTTP request, so browser downloads stay on the panel origin.
func (s *Server) RenderSubscriptionDownload(subID, format, configuredURI, requestHost string) (string, error) {
	if s == nil || s.sub == nil {
		return "", ErrSubscriptionDownloadUnavailable
	}
	c := s.sub
	host := requestHost
	if configuredURI != "" {
		u, err := url.Parse(configuredURI)
		if err != nil || u.Hostname() == "" {
			return "", errors.New("subscription download configuration is invalid")
		}
		host = u.Hostname()
	}
	switch format {
	case SubscriptionFormatJSON:
		if !c.jsonEnabled {
			return "", errors.New("subscription JSON is disabled")
		}
		body, _, err := c.subJsonService.GetJson(subID, host, false)
		return body, err
	case SubscriptionFormatClash:
		if !c.clashEnabled {
			return "", errors.New("subscription Clash is disabled")
		}
		body, _, err := c.subClashService.GetClash(subID, host)
		return body, err
	case SubscriptionFormatStandard, "":
		subReq := c.subService.ForRequest(host)
		subReq.subscriptionBody = true
		subReq.omitServerDescription = true
		links, _, _, _, err := subReq.getSubs(subID)
		if err != nil {
			return "", err
		}
		var body strings.Builder
		for _, link := range links {
			body.WriteString(link)
			body.WriteString("\n")
		}
		if c.subEncrypt {
			return base64.StdEncoding.EncodeToString([]byte(body.String())), nil
		}
		return body.String(), nil
	default:
		return "", errors.New("unsupported subscription format")
	}
}
