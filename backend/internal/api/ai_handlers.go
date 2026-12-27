package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/rolingg/fizzra/backend/internal/service"
)

func (h *Handler) listAIProviders(c *gin.Context) {
	res, err := h.Svc.ListAIProviders(c.Request.Context())
	if err != nil {
		h.fail(c, err)
		return
	}
	ok(c, res)
}

func (h *Handler) createAIProvider(c *gin.Context) {
	var in service.SaveAIProviderInput
	if err := c.ShouldBindJSON(&in); err != nil {
		h.badRequest(c, "invalid request body: "+err.Error())
		return
	}
	view, err := h.Svc.SaveAIProvider(c.Request.Context(), "", in)
	if err != nil {
		h.fail(c, err)
		return
	}
	created(c, view)
}

func (h *Handler) updateAIProvider(c *gin.Context) {
	var in service.SaveAIProviderInput
	if err := c.ShouldBindJSON(&in); err != nil {
		h.badRequest(c, "invalid request body: "+err.Error())
		return
	}
	view, err := h.Svc.SaveAIProvider(c.Request.Context(), c.Param("id"), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	ok(c, view)
}

func (h *Handler) deleteAIProvider(c *gin.Context) {
	if err := h.Svc.DeleteAIProvider(c.Request.Context(), c.Param("id")); err != nil {
		h.fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) testAIProvider(c *gin.Context) {
	if err := h.Svc.TestAIProvider(c.Request.Context(), c.Param("id")); err != nil {
		h.badRequest(c, err.Error())
		return
	}
	ok(c, gin.H{"ok": true})
}

func (h *Handler) listAIModels(c *gin.Context) {
	var in service.ListAIModelsInput
	if err := c.ShouldBindJSON(&in); err != nil {
		h.badRequest(c, "invalid request body: "+err.Error())
		return
	}
	models, err := h.Svc.ListAIModels(c.Request.Context(), in)
	if err != nil {
		h.badRequest(c, err.Error())
		return
	}
	if models == nil {
		models = []string{}
	}
	ok(c, gin.H{"models": models})
}

func (h *Handler) getProjectAIPrefs(c *gin.Context) {
	prefs, err := h.Svc.GetProjectAIPrefs(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	ok(c, prefs)
}

func (h *Handler) saveProjectAIPrefs(c *gin.Context) {
	var in service.AIProjectPrefs
	if err := c.ShouldBindJSON(&in); err != nil {
		h.badRequest(c, "invalid request body: "+err.Error())
		return
	}
	prefs, err := h.Svc.SaveProjectAIPrefs(c.Request.Context(), c.Param("id"), in)
	if err != nil {
		h.fail(c, err)
		return
	}
	ok(c, prefs)
}

func (h *Handler) getAnalysisPromptPack(c *gin.Context) {
	opts := service.PromptPackOptions{
		Severities:        queryList(c, "severities"),
		NewOnly:           queryBool(c, "newOnly"),
		IncludeTransitive: queryBool(c, "includeTransitive"),
		Limit:             queryInt(c, "limit", 50),
		Lang:              c.Query("lang"),
	}
	res, err := h.Svc.GetAnalysisPromptPack(c.Request.Context(), c.Param("id"), opts)
	if err != nil {
		h.fail(c, err)
		return
	}
	ok(c, res)
}

func (h *Handler) getAnalysisAISummary(c *gin.Context) {
	res, err := h.Svc.GetAnalysisAISummary(c.Request.Context(), c.Param("id"), c.Query("mode"))
	if err != nil {
		h.fail(c, err)
		return
	}
	ok(c, res)
}

func (h *Handler) getIssueAIExplain(c *gin.Context) {
	res, err := h.Svc.GetIssueAIExplain(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}
	ok(c, res)
}

type aiStreamRequest struct {
	ProviderID string `json:"providerId"`
	Lang       string `json:"lang"`
	Mode       string `json:"mode"`
	AttachOnly bool   `json:"attachOnly"`
}

func (h *Handler) streamAnalysisAISummary(c *gin.Context) {
	var req aiStreamRequest
	_ = c.ShouldBindJSON(&req)

	h.serveAIStream(c, func(emitDelta func(string) error) (any, error) {
		return h.Svc.StreamAnalysisAISummary(c.Request.Context(), c.Param("id"), service.AIStreamOptions{
			ProviderID: req.ProviderID,
			Lang:       req.Lang,
			Mode:       req.Mode,
			AttachOnly: req.AttachOnly,
		}, emitDelta)
	})
}

func (h *Handler) cancelAnalysisAISummary(c *gin.Context) {
	var req struct {
		Mode string `json:"mode"`
	}
	_ = c.ShouldBindJSON(&req)
	mode := req.Mode
	if mode == "" {
		mode = c.Query("mode")
	}
	ok(c, gin.H{"canceled": h.Svc.CancelAnalysisAISummary(c.Param("id"), mode)})
}

func (h *Handler) streamIssueAIExplain(c *gin.Context) {
	var req aiStreamRequest
	_ = c.ShouldBindJSON(&req)

	h.serveAIStream(c, func(emitDelta func(string) error) (any, error) {
		return h.Svc.StreamIssueAIExplain(c.Request.Context(), c.Param("id"), service.AIStreamOptions{
			ProviderID: req.ProviderID,
			Lang:       req.Lang,
			AttachOnly: req.AttachOnly,
		}, emitDelta)
	})
}

func (h *Handler) cancelIssueAIExplain(c *gin.Context) {
	ok(c, gin.H{"canceled": h.Svc.CancelIssueAIExplain(c.Param("id"))})
}

// serveAIStream 统一处理只读 AI 流式响应的 SSE 帧封装与写超时清理
func (h *Handler) serveAIStream(c *gin.Context, run func(emitDelta func(string) error) (any, error)) {
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")

	rc := http.NewResponseController(c.Writer)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		h.Log.Warn("could not clear write deadline for AI SSE stream", "err", err)
	}
	c.Writer.WriteHeader(http.StatusOK)
	c.Writer.Flush()

	writeEvent := func(eventName string, payload any) error {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		if _, err := c.Writer.WriteString("event: " + eventName + "\ndata: "); err != nil {
			return err
		}
		if _, err := c.Writer.Write(encoded); err != nil {
			return err
		}
		if _, err := c.Writer.WriteString("\n\n"); err != nil {
			return err
		}
		c.Writer.Flush()
		return nil
	}

	result, err := run(func(delta string) error {
		return writeEvent("delta", gin.H{"text": delta})
	})
	if err != nil {
		_ = writeEvent("error", gin.H{"message": err.Error()})
		return
	}
	_ = writeEvent("done", gin.H{"insight": result})
}
