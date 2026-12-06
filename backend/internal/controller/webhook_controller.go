package controller

import (
	"errors"
	"log"
	"net/http"

	"github.com/atRestaurant/line-money-manager/backend/config"
	"github.com/atRestaurant/line-money-manager/backend/internal/service/bot"
	"github.com/gin-gonic/gin"
	"github.com/line/line-bot-sdk-go/v8/linebot/webhook"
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
		if errors.Is(err, webhook.ErrInvalidSignature) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid signature"})
			return
		}
		log.Printf("[webhook] parse request error: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to parse webhook request"})
		return
	}

	ctrl.botService.HandleEvents(c.Request.Context(), cb.Events)
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
