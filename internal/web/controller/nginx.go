package controller

import (
	"strconv"

	"github.com/yangxiaobai118/xs-ui/v3/internal/database/model"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/middleware"
	"github.com/yangxiaobai118/xs-ui/v3/internal/web/service"

	"github.com/gin-gonic/gin"
)

type NginxController struct {
	svc service.NginxService
}

func NewNginxController(g *gin.RouterGroup) *NginxController {
	a := &NginxController{}
	a.initRouter(g)
	return a
}

func (a *NginxController) initRouter(g *gin.RouterGroup) {
	g.GET("/status", a.status)
	g.GET("/front", a.front)
	g.POST("/front", a.saveFront)
	g.GET("/preview", a.preview)
	g.POST("/apply", a.apply)
	g.POST("/remove", a.remove)

	g.GET("/routes", a.routes)
	g.POST("/routes/add", a.addRoute)
	g.POST("/routes/self-signed-cert", a.routeSelfSigned)
	g.POST("/routes/update/:id", a.updateRoute)
	g.POST("/routes/del/:id", a.delRoute)
	g.POST("/routes/enable/:id", a.setRouteEnable)
}

func (a *NginxController) status(c *gin.Context) {
	jsonObj(c, a.svc.Status(), nil)
}

func (a *NginxController) front(c *gin.Context) {
	front, err := a.svc.GetFront()
	jsonObj(c, front, err)
}

func (a *NginxController) saveFront(c *gin.Context) {
	req, ok := middleware.BindAndValidate[model.NginxFront](c)
	if !ok {
		return
	}
	saved, err := a.svc.SaveFront(req)
	jsonMsgObj(c, "save 443 front settings", saved, err)
}

func (a *NginxController) preview(c *gin.Context) {
	files, err := a.svc.Preview()
	jsonObj(c, files, err)
}

func (a *NginxController) apply(c *gin.Context) {
	applied, err := a.svc.Apply()
	jsonMsgObj(c, "apply nginx front", applied, err)
}

func (a *NginxController) remove(c *gin.Context) {
	jsonMsg(c, "remove nginx front", a.svc.Remove())
}

func (a *NginxController) routes(c *gin.Context) {
	routes, err := a.svc.ListRoutes()
	jsonObj(c, routes, err)
}

func (a *NginxController) routeSelfSigned(c *gin.Context) {
	var req struct {
		Domain string `json:"domain" form:"domain"`
	}
	if err := c.ShouldBind(&req); err != nil {
		jsonMsg(c, "generate route certificate", err)
		return
	}
	certFile, keyFile, err := a.svc.GenerateRouteCertificate(req.Domain)
	jsonMsgObj(c, "generate route certificate", map[string]string{
		"certFile": certFile,
		"keyFile":  keyFile,
	}, err)
}

func (a *NginxController) addRoute(c *gin.Context) {
	req, ok := middleware.BindAndValidate[model.NginxRoute](c)
	if !ok {
		return
	}
	created, err := a.svc.AddRoute(req)
	jsonMsgObj(c, "add nginx route", created, err)
}

func (a *NginxController) updateRoute(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "update nginx route", err)
		return
	}
	req, ok := middleware.BindAndValidate[model.NginxRoute](c)
	if !ok {
		return
	}
	updated, err := a.svc.UpdateRoute(id, req)
	jsonMsgObj(c, "update nginx route", updated, err)
}

func (a *NginxController) delRoute(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "delete nginx route", err)
		return
	}
	jsonMsg(c, "delete nginx route", a.svc.DeleteRoute(id))
}

func (a *NginxController) setRouteEnable(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		jsonMsg(c, "update nginx route", err)
		return
	}
	body := struct {
		Enable bool `json:"enable" form:"enable"`
	}{}
	if err := c.ShouldBind(&body); err != nil {
		jsonMsg(c, "update nginx route", err)
		return
	}
	jsonMsg(c, "update nginx route", a.svc.SetRouteEnable(id, body.Enable))
}
