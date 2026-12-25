package sub

import (
	"crypto/sha256"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database"
	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/eventbus"
	"github.com/yangxiaobai118/xs-ui/v3/internal/subleak"
	"github.com/yangxiaobai118/xs-ui/v3/internal/util/clientip"
)

// SubLeakObserver records one successful fetch for the sharing alert.
type SubLeakObserver func(key subleak.Key, clientIP string, labels func() subleak.Labels)

const subLeakEmailCap = 5

// WithSUBLeakObserver feeds successful subscription fetches to the sharing alert.
func WithSUBLeakObserver(observe SubLeakObserver, trustedProxyCIDRs string) SUBControllerOption {
	return func(c *subControllerConfig) {
		c.leakObserve = observe
		if trustedProxyCIDRs != "" {
			c.trustedProxyCIDRs = trustedProxyCIDRs
		}
	}
}

func (a *SUBController) observeSubscriptionLeak(c *gin.Context) {
	if a.leakObserve == nil || c.Request == nil || c.Request.Method != http.MethodGet || c.Writer.Status() != 200 {
		return
	}
	subID := c.Param("subid")
	if subID == "" {
		return
	}
	labels := subscriptionLeakLabels(subID)
	ip := clientip.Resolve(c.Request.RemoteAddr, c.GetHeader("X-Real-IP"), c.GetHeader("X-Forwarded-For"), a.trustedProxyCIDRs)
	a.leakObserve(sha256.Sum256([]byte(subID)), ip, func() subleak.Labels { return labels })
}

func subscriptionLeakLabels(subID string) subleak.Labels {
	var names []string
	db := database.GetDB()
	_ = db.Model(&model.ClientRecord{}).Where("sub_id = ?", subID).Order("id").Limit(subLeakEmailCap+1).Pluck("email", &names).Error
	var singboxNames []string
	_ = db.Model(&model.SingboxClient{}).Where("sub_id = ?", subID).Order("id").Limit(subLeakEmailCap+1).Pluck("name", &singboxNames).Error
	names = append(names, singboxNames...)

	seen := make(map[string]struct{}, len(names))
	cleaned := make([]string, 0, subLeakEmailCap)
	more := 0
	for _, name := range names {
		value := eventbus.CleanSubLeakLabel(name)
		if value == "" {
			continue
		}
		if _, dup := seen[value]; dup {
			continue
		}
		seen[value] = struct{}{}
		if len(cleaned) < subLeakEmailCap {
			cleaned = append(cleaned, value)
		} else {
			more++
		}
	}
	return subleak.Labels{Emails: cleaned, More: more, MoreApprox: more > 0}
}
