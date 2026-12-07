package controller

import (
	"strconv"

	"github.com/yangxiaobai118/xs-ui/v3/internal/web/middleware"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/service"

	"github.com/gin-gonic/gin"
)

// OpsController exposes the operational views used by the ops page.
type OpsController struct {
	svc service.OpsService
}

func NewOpsController(g *gin.RouterGroup) *OpsController {
	a := &OpsController{}
	a.initRouter(g)
	return a
}

func (a *OpsController) initRouter(g *gin.RouterGroup) {
	g.GET("/cores", a.cores)
	g.POST("/cores/:name/restart", a.restartCore)
	g.POST("/cores/:name/stop", a.stopCore)

	g.GET("/ports", a.ports)
	g.GET("/certs", a.certs)
	g.POST("/cert/issue", a.issueCert)
	g.GET("/cert/status", a.certStatus)
	g.GET("/cert/config", a.certConfig)
	g.POST("/cert/config", a.saveCertConfig)
	g.GET("/cert/schedule", a.certSchedule)
	g.POST("/cert/schedule", a.saveCertSchedule)
	g.GET("/cert/webroot", a.certWebroot)
	g.GET("/logs", a.logs)
	g.GET("/doctor", a.doctor)

	g.GET("/retention", a.retention)
	g.POST("/retention", a.saveRetention)
	g.GET("/snapshots", a.snapshots)
	g.POST("/snapshots", a.createSnapshot)
	g.POST("/snapshots/restore/:name", a.restoreSnapshot)
	g.DELETE("/snapshots/:name", a.deleteSnapshot)
	g.GET("/snapshots/:name/download", a.downloadSnapshot)

	g.GET("/audit", a.audit)
	g.GET("/alerts", a.alerts)
	g.POST("/alerts", a.saveAlerts)
	g.POST("/alerts/test", a.testAlerts)

	g.GET("/topology", a.topology)
}

func (a *OpsController) cores(c *gin.Context) {
	jsonObj(c, a.svc.Cores(), nil)
}

func (a *OpsController) restartCore(c *gin.Context) {
	jsonMsg(c, "restart "+c.Param("name"), a.svc.RestartCore(c.Param("name")))
}

func (a *OpsController) stopCore(c *gin.Context) {
	jsonMsg(c, "stop "+c.Param("name"), a.svc.StopCore(c.Param("name")))
}

func (a *OpsController) ports(c *gin.Context) {
	jsonObj(c, a.svc.Ports(), nil)
}

func (a *OpsController) certs(c *gin.Context) {
	jsonObj(c, a.svc.Certificates(), nil)
}

func (a *OpsController) issueCert(c *gin.Context) {
	req, ok := middleware.BindAndValidate[service.CertIssueRequest](c)
	if !ok {
		return
	}
	if err := a.svc.StartCertificateIssue(*req); err != nil {
		jsonMsg(c, "issue certificate", err)
		return
	}
	jsonMsgObj(c, "issue certificate", gin.H{"started": true}, nil)
}

func (a *OpsController) certConfig(c *gin.Context) {
	jsonObj(c, a.svc.CertConfig(), nil)
}

func (a *OpsController) saveCertConfig(c *gin.Context) {
	req, ok := middleware.BindAndValidate[service.CertConfig](c)
	if !ok {
		return
	}
	jsonMsg(c, "save certificate config", a.svc.SetCertConfig(*req))
}

func (a *OpsController) certSchedule(c *gin.Context) {
	jsonObj(c, a.svc.CertRenewSchedule(), nil)
}

func (a *OpsController) saveCertSchedule(c *gin.Context) {
	var req struct {
		Enabled bool   `json:"enabled" form:"enabled"`
		Time    string `json:"time" form:"time"`
	}
	if err := c.ShouldBind(&req); err != nil {
		jsonMsg(c, "save certificate renewal schedule", err)
		return
	}
	jsonMsg(c, "save certificate renewal schedule", a.svc.SetCertRenewSchedule(req.Enabled, req.Time))
}

func (a *OpsController) certStatus(c *gin.Context) {
	jsonObj(c, a.svc.CertificateIssueStatus(), nil)
}

func (a *OpsController) certWebroot(c *gin.Context) {
	jsonObj(c, map[string]string{"webroot": a.svc.DetectACMEWebroot()}, nil)
}

func (a *OpsController) logs(c *gin.Context) {
	lines, _ := strconv.Atoi(c.DefaultQuery("lines", "200"))
	entries, err := a.svc.Logs(c.Query("service"), lines)
	jsonObj(c, entries, err)
}

func (a *OpsController) doctor(c *gin.Context) {
	jsonObj(c, a.svc.Doctor(), nil)
}

func (a *OpsController) retention(c *gin.Context) {
	jsonObj(c, a.svc.Retention(), nil)
}

func (a *OpsController) saveRetention(c *gin.Context) {
	var req struct {
		AuditDays    int `json:"auditDays" form:"auditDays"`
		SnapshotKeep int `json:"snapshotKeep" form:"snapshotKeep"`
	}
	if err := c.ShouldBind(&req); err != nil {
		jsonMsg(c, "save retention policy", err)
		return
	}
	jsonMsg(c, "save retention policy", a.svc.SetRetention(req.AuditDays, req.SnapshotKeep))
}

func (a *OpsController) snapshots(c *gin.Context) {
	entries, err := a.svc.Snapshots()
	jsonObj(c, entries, err)
}

func (a *OpsController) createSnapshot(c *gin.Context) {
	snapshot, err := a.svc.CreateSnapshot()
	jsonMsgObj(c, "create snapshot", snapshot, err)
}

func (a *OpsController) restoreSnapshot(c *gin.Context) {
	jsonMsg(c, "restore snapshot", a.svc.RestoreSnapshot(c.Param("name")))
}

func (a *OpsController) deleteSnapshot(c *gin.Context) {
	jsonMsg(c, "delete snapshot", a.svc.DeleteSnapshot(c.Param("name")))
}

func (a *OpsController) downloadSnapshot(c *gin.Context) {
	path, err := a.svc.SnapshotPath(c.Param("name"))
	if err != nil {
		jsonMsg(c, "download snapshot", err)
		return
	}
	c.FileAttachment(path, c.Param("name"))
}

func (a *OpsController) audit(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "200"))
	jsonObj(c, a.svc.Audit(limit), nil)
}

func (a *OpsController) alerts(c *gin.Context) {
	jsonObj(c, gin.H{"webhook": a.svc.Webhook(), "monitor": a.svc.MonitorURL()}, nil)
}

func (a *OpsController) saveAlerts(c *gin.Context) {
	var payload struct {
		Webhook string `json:"webhook" form:"webhook"`
		Monitor string `json:"monitor" form:"monitor"`
	}
	if err := c.ShouldBind(&payload); err != nil {
		jsonMsg(c, "save alerts", err)
		return
	}
	if err := a.svc.SetWebhook(payload.Webhook); err != nil {
		jsonMsg(c, "save alerts", err)
		return
	}
	jsonMsg(c, "save alerts", a.svc.SetMonitorURL(payload.Monitor))
}

func (a *OpsController) testAlerts(c *gin.Context) {
	jsonMsg(c, "send test alert", a.svc.TestWebhook())
}

func (a *OpsController) topology(c *gin.Context) {
	jsonObj(c, a.svc.Topology(), nil)
}
