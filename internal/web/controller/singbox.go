package controller

import (
	"strconv"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/singbox"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/middleware"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/service"

	"github.com/gin-gonic/gin"
)

type SingboxController struct {
	svc service.SingboxService
}

func NewSingboxController(g *gin.RouterGroup) *SingboxController {
	a := &SingboxController{}
	a.initRouter(g)
	return a
}

func (a *SingboxController) initRouter(g *gin.RouterGroup) {
	g.GET("/status", a.status)
	g.GET("/reality-keypair", a.realityKeypair)
	g.POST("/self-signed-cert", a.selfSignedCert)
	g.POST("/ech-keypair", a.echKeypair)
	g.GET("/tls", a.listTLS)
	g.POST("/tls", a.saveTLS)
	g.POST("/tls/del/:id", a.delTLS)
	g.GET("/protocols", a.protocols)
	g.GET("/config", a.config)
	g.POST("/apply", a.apply)
	g.GET("/logs", a.logs)
	g.POST("/install", a.install)
	g.GET("/traffic", a.traffic)

	g.GET("/inbounds", a.listInbounds)
	g.POST("/inbounds/add", a.addInbound)
	g.POST("/inbounds/update/:id", a.updateInbound)
	g.POST("/inbounds/del/:id", a.delInbound)
	g.POST("/inbounds/enable/:id", a.setInboundEnable)
	g.POST("/inbounds/bulk/enable", a.bulkSetInboundEnable)
	g.POST("/inbounds/bulk/del", a.bulkDeleteInbounds)

	g.GET("/inbounds/:id/clients", a.listClients)
	g.GET("/inbounds/:id/links", a.inboundLinks)
	g.POST("/clients/add", a.addClient)
	g.GET("/clients/inbounds", a.clientInbounds)
	g.POST("/clients/sync", a.syncClient)
	g.POST("/clients/update/:id", a.updateClient)
	g.POST("/clients/del/:id", a.delClient)
	g.POST("/clients/enable/:id", a.setClientEnable)
}

func (a *SingboxController) status(c *gin.Context) {
	jsonObj(c, a.svc.Status(), nil)
}

func (a *SingboxController) realityKeypair(c *gin.Context) {
	pair, err := a.svc.RealityKeypair()
	jsonObj(c, pair, err)
}

func (a *SingboxController) selfSignedCert(c *gin.Context) {
	var req struct {
		Domain string `json:"domain" form:"domain"`
	}
	_ = c.ShouldBind(&req)
	cert, key, err := a.svc.GenerateSelfSignedCertificate(req.Domain)
	jsonMsgObj(c, "generate self-signed certificate", map[string]string{"cert": cert, "key": key}, err)
}

func (a *SingboxController) echKeypair(c *gin.Context) {
	var req struct {
		Domain string `json:"domain" form:"domain"`
	}
	_ = c.ShouldBind(&req)
	pair, err := a.svc.GenerateECHKeyPair(req.Domain)
	jsonMsgObj(c, "generate ech keypair", pair, err)
}

func (a *SingboxController) listTLS(c *gin.Context) {
	rows, err := a.svc.ListTLS()
	jsonObj(c, rows, err)
}

func (a *SingboxController) saveTLS(c *gin.Context) {
	var tls model.SingboxTLS
	if err := c.ShouldBind(&tls); err != nil {
		jsonMsg(c, "save tls template", err)
		return
	}
	saved, err := a.svc.SaveTLS(&tls)
	jsonMsgObj(c, "save tls template", saved, err)
}

func (a *SingboxController) delTLS(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "delete tls template", err)
		return
	}
	jsonMsg(c, "delete tls template", a.svc.DeleteTLS(id))
}

func (a *SingboxController) protocols(c *gin.Context) {
	names := singbox.ProtocolNames()
	out := make([]singbox.ProtocolSpec, 0, len(names))
	for _, name := range names {
		spec, _ := singbox.ProtocolSpecFor(name)
		out = append(out, spec)
	}
	jsonObj(c, out, nil)
}

func (a *SingboxController) config(c *gin.Context) {
	text, err := a.svc.Preview()
	jsonMsgObj(c, "generate sing-box config", text, err)
}

func (a *SingboxController) apply(c *gin.Context) {
	if err := a.svc.Apply(); err != nil {
		jsonMsg(c, "apply sing-box config", err)
		return
	}
	jsonMsgObj(c, "apply sing-box config", a.svc.Status(), nil)
}

func (a *SingboxController) logs(c *gin.Context) {
	lines := 200
	if raw := c.Query("lines"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			lines = parsed
		}
	}
	logs, err := a.svc.Logs(lines)
	jsonMsgObj(c, "read sing-box logs", logs, err)
}

func (a *SingboxController) install(c *gin.Context) {
	body := struct {
		Version string `json:"version" form:"version"`
		Force   bool   `json:"force" form:"force"`
	}{}
	if err := c.ShouldBind(&body); err != nil {
		jsonMsg(c, "install sing-box", err)
		return
	}
	version, err := a.svc.Install(body.Version, body.Force)
	jsonMsgObj(c, "install sing-box", version, err)
}

func (a *SingboxController) traffic(c *gin.Context) {
	traffic, err := a.svc.Traffic(c.Request.Context())
	jsonMsgObj(c, "read sing-box traffic", traffic, err)
}

func (a *SingboxController) listInbounds(c *gin.Context) {
	views, err := a.svc.InboundsWithTraffic(c.Request.Context())
	jsonObj(c, views, err)
}

func (a *SingboxController) addInbound(c *gin.Context) {
	req, ok := middleware.BindAndValidate[model.SingboxInbound](c)
	if !ok {
		return
	}
	created, err := a.svc.AddInbound(req)
	jsonMsgObj(c, "add sing-box inbound", created, err)
}

func (a *SingboxController) updateInbound(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "update sing-box inbound", err)
		return
	}
	req, ok := middleware.BindAndValidate[model.SingboxInbound](c)
	if !ok {
		return
	}
	updated, err := a.svc.UpdateInbound(id, req)
	jsonMsgObj(c, "update sing-box inbound", updated, err)
}

func (a *SingboxController) delInbound(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "delete sing-box inbound", err)
		return
	}
	jsonMsg(c, "delete sing-box inbound", a.svc.DeleteInbound(id))
}

func (a *SingboxController) setInboundEnable(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "update sing-box inbound", err)
		return
	}
	body := struct {
		Enable bool `json:"enable" form:"enable"`
	}{}
	if err := c.ShouldBind(&body); err != nil {
		jsonMsg(c, "update sing-box inbound", err)
		return
	}
	jsonMsg(c, "update sing-box inbound", a.svc.SetInboundEnable(id, body.Enable))
}

func (a *SingboxController) bulkSetInboundEnable(c *gin.Context) {
	body := struct {
		IDs    []int `json:"ids"`
		Enable bool  `json:"enable"`
	}{}
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "bulk update sing-box inbounds", err)
		return
	}
	result, err := a.svc.BulkSetInboundEnable(body.IDs, body.Enable)
	jsonMsgObj(c, "bulk update sing-box inbounds", result, err)
}

func (a *SingboxController) bulkDeleteInbounds(c *gin.Context) {
	body := struct {
		IDs []int `json:"ids"`
	}{}
	if err := c.ShouldBindJSON(&body); err != nil {
		jsonMsg(c, "bulk delete sing-box inbounds", err)
		return
	}
	result, err := a.svc.BulkDeleteInbounds(body.IDs)
	jsonMsgObj(c, "bulk delete sing-box inbounds", result, err)
}

func (a *SingboxController) listClients(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "list sing-box clients", err)
		return
	}
	clients, err := a.svc.ListClients(id)
	jsonObj(c, clients, err)
}

func (a *SingboxController) inboundLinks(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "generate sing-box links", err)
		return
	}
	links, err := a.svc.ClientLinks(id, c.Query("host"))
	jsonMsgObj(c, "generate sing-box links", links, err)
}

func (a *SingboxController) clientInbounds(c *gin.Context) {
	ids, err := a.svc.ClientInboundIDs(c.Query("name"))
	jsonObj(c, ids, err)
}

func (a *SingboxController) syncClient(c *gin.Context) {
	var req struct {
		Name         string `json:"name"`
		PreviousName string `json:"previousName"`
		InboundIds   []int  `json:"inboundIds"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		jsonMsg(c, "sync sing-box client inbounds", err)
		return
	}
	changed, err := a.svc.SyncClientInbounds(req.Name, req.InboundIds, req.PreviousName)
	if err != nil {
		jsonMsg(c, "sync sing-box client inbounds", err)
		return
	}
	if !changed {
		jsonMsg(c, "sync sing-box client inbounds", nil)
		return
	}
	jsonMsg(c, "sync sing-box client inbounds", a.svc.Apply())
}

func (a *SingboxController) addClient(c *gin.Context) {
	req, ok := middleware.BindAndValidate[model.SingboxClient](c)
	if !ok {
		return
	}
	created, err := a.svc.AddClient(req)
	jsonMsgObj(c, "add sing-box client", created, err)
}

func (a *SingboxController) updateClient(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "update sing-box client", err)
		return
	}
	req, ok := middleware.BindAndValidate[model.SingboxClient](c)
	if !ok {
		return
	}
	updated, err := a.svc.UpdateClient(id, req)
	jsonMsgObj(c, "update sing-box client", updated, err)
}

func (a *SingboxController) delClient(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "delete sing-box client", err)
		return
	}
	jsonMsg(c, "delete sing-box client", a.svc.DeleteClient(id))
}

func (a *SingboxController) setClientEnable(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "update sing-box client", err)
		return
	}
	body := struct {
		Enable bool `json:"enable" form:"enable"`
	}{}
	if err := c.ShouldBind(&body); err != nil {
		jsonMsg(c, "update sing-box client", err)
		return
	}
	jsonMsg(c, "update sing-box client", a.svc.SetClientEnable(id, body.Enable))
}
