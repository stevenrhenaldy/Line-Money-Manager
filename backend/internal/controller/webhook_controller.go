package controller

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/config"
	"github.com/stevenrhenaldy/Line-Money-Manager/backend/internal/service/bot"
)

type WebhookController struct {
	cfg        *config.Config
	botService *bot.Service
}

func NewWebhookController(cfg *config.Config, botService *bot.Service) *WebhookController {
	return &WebhookController{
		cfg:        cfg,
		botService: botService,
	}
}

func (ctrl *WebhookController) Handle(c *gin.Context) {
	cb, err := webhook.ParseRequest(ctrl.cfg.LineChannelSecret, c.Request)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request body too large"})
			return
		}
		if errors.Is(err, webhook.ErrInvalidSignature) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid signature"})
			return
		}
		logError(c, "webhook", "parse request", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to parse webhook request"})
		return
	}

	if ctrl.botService != nil && !ctrl.botService.EnqueueEvents(cb.Events) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "webhook queue full"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
