package controller

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/yangxiaobai118/xs-ui/v3/internal/web/service"
)

func (a *NodeController) pendingDeletes(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		jsonMsg(c, I18nWeb(c, "pages.nodes.toasts.obtain"), service.ErrInvalidNodeID)
		return
	}
	var req service.NodePendingDeletesRequest
	if c.Request.Body != nil {
		dec := json.NewDecoder(c.Request.Body)
		if decErr := dec.Decode(&req); decErr != nil {
			if !errors.Is(decErr, io.EOF) {
				var maxErr *http.MaxBytesError
				if errors.As(decErr, &maxErr) {
					c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"success": false, "msg": "request body too large"})
					return
				}
				jsonMsg(c, I18nWeb(c, "pages.nodes.toasts.obtain"), service.ErrInvalidPendingDeletesQuery)
				return
			}
		} else {
			var extra any
			if trailErr := dec.Decode(&extra); trailErr != io.EOF {
				jsonMsg(c, I18nWeb(c, "pages.nodes.toasts.obtain"), service.ErrInvalidPendingDeletesQuery)
				return
			}
		}
	}
	params := service.NodePendingDeletesParams{
		AfterEmail: req.AfterEmail,
	}
	if req.Limit != nil {
		if *req.Limit <= 0 {
			jsonMsg(c, I18nWeb(c, "pages.nodes.toasts.obtain"), service.ErrInvalidPendingDeletesQuery)
			return
		}
		params.Limit = *req.Limit
	}
	if req.IncludeSummary != nil {
		params.IncludeSummary = *req.IncludeSummary
	} else {
		params.IncludeSummary = params.AfterEmail == ""
	}

	page, err := a.nodeService.GetNodePendingDeletes(c.Request.Context(), id, params)
	if err != nil {
		jsonMsg(c, I18nWeb(c, "pages.nodes.toasts.obtain"), sanitizePendingDeletesError(err))
		return
	}
	jsonObj(c, page, nil)
}

func sanitizePendingDeletesError(err error) error {
	switch {
	case errors.Is(err, service.ErrInvalidNodeID):
		return service.ErrInvalidNodeID
	case errors.Is(err, service.ErrNodeNotFound):
		return service.ErrNodeNotFound
	case errors.Is(err, service.ErrInvalidPendingDeletesQuery):
		return service.ErrInvalidPendingDeletesQuery
	case errors.Is(err, context.Canceled):
		return errors.New("request canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("request timed out")
	default:
		return errors.New("failed to load pending node deletes")
	}
}
