package controller

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/yangxiaobai118/xs-ui/v3/internal/sub"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/global"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/service"
)

// subscriptionPayload carries the rendered body back to the browser.
type subscriptionPayload struct {
	Content string `json:"content" example:"c3Vic2NyaXB0aW9u"`
}

type subscriptionDownloadRenderer interface {
	RenderSubscriptionDownload(subID, format, configuredURI, requestHost string) (string, error)
}

// downloadSubscription renders a subscription through the panel origin on the active
// subscription server, so browser downloads avoid cross-origin and mixed-content blocks.
func (a *ClientController) downloadSubscription(c *gin.Context) {
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate")
	subID := c.Param("subId")
	if !service.SubIDValid(subID) {
		jsonMsg(c, "invalid subscription id", errors.New("invalid subscription id"))
		return
	}
	format := strings.ToLower(strings.TrimSpace(c.DefaultQuery("format", sub.SubscriptionFormatStandard)))
	if format != sub.SubscriptionFormatStandard && format != sub.SubscriptionFormatJSON && format != sub.SubscriptionFormatClash {
		jsonMsg(c, "unsupported subscription format", errors.New("unsupported subscription format"))
		return
	}
	subEnable, err := a.settingService.GetSubEnable()
	if err != nil || !subEnable {
		jsonMsg(c, "subscription is unavailable", sub.ErrSubscriptionDownloadUnavailable)
		return
	}
	configuredURI, err := a.subscriptionConfiguredURI(format)
	if err != nil {
		jsonMsg(c, "subscription download configuration is invalid", err)
		return
	}
	if configuredURI != "" {
		parsed, parseErr := url.Parse(configuredURI)
		if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
			jsonMsg(c, "subscription download configuration is invalid", errors.New("invalid subscription origin"))
			return
		}
	}
	renderer, ok := global.GetSubServer().(subscriptionDownloadRenderer)
	if !ok || renderer == nil {
		jsonMsg(c, "subscription is unavailable", sub.ErrSubscriptionDownloadUnavailable)
		return
	}
	content, err := renderer.RenderSubscriptionDownload(subID, format, configuredURI, resolveHost(c))
	if err != nil {
		jsonMsg(c, I18nWeb(c, "somethingWentWrong"), err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "msg": "", "obj": subscriptionPayload{Content: content}})
}

func (a *ClientController) subscriptionConfiguredURI(format string) (string, error) {
	var uri string
	var err error
	switch format {
	case sub.SubscriptionFormatJSON:
		uri, err = a.settingService.GetSubJsonURI()
	case sub.SubscriptionFormatClash:
		uri, err = a.settingService.GetSubClashURI()
	default:
		uri, err = a.settingService.GetSubURI()
	}
	return strings.TrimSpace(uri), err
}
