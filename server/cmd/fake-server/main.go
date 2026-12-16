package main

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

type startAgentRequest struct {
	ChannelName string `json:"channelName"`
	RTCUid      int    `json:"rtcUid"`
	UserUID     int    `json:"userUid"`

	Model         string `json:"model"`
	ThinkingLevel string `json:"thinkingLevel"`
}

// Mirrors the real server's model and thinking-level validation.
// The value says whether the model takes a thinking level.
var supportedModels = map[string]bool{
	"models/gemini-live-1":                     true,
	"models/gemini-live-duplex-1":              true,
	"gemini-4-live":                            true,
	"models/gemini-3.8-live":                   false,
	"models/gemini-3.8-live-extended-thinking": true,
}

var thinkingLevels = map[string]bool{"low": true, "medium": true, "high": true}

func validateSelection(request startAgentRequest) string {
	model := strings.TrimSpace(request.Model)
	thinkingLevel := strings.TrimSpace(request.ThinkingLevel)
	if model == "" {
		model = "models/gemini-live-duplex-1"
	}
	supportsThinking, ok := supportedModels[model]
	if !ok {
		return "invalid model; supported models: models/gemini-live-duplex-1, models/gemini-live-1, gemini-4-live, models/gemini-3.8-live, models/gemini-3.8-live-extended-thinking"
	}
	if thinkingLevel != "" && !thinkingLevels[thinkingLevel] {
		return "thinkingLevel must be low, medium, or high"
	}
	if thinkingLevel != "" && !supportsThinking {
		return "thinking level is not supported by " + model
	}
	return ""
}

type stopAgentRequest struct {
	AgentID string `json:"agentId"`
}

func main() {
	router := gin.Default()

	router.GET("/get_config", func(c *gin.Context) {
		uid := c.DefaultQuery("uid", "4321")
		channel := c.DefaultQuery("channel", "go-smoke")
		c.JSON(http.StatusOK, gin.H{
			"code": 0,
			"data": gin.H{
				"app_id":       "fake-app-id",
				"token":        "fake-token",
				"uid":          uid,
				"channel_name": channel,
				"agent_uid":    "9999",
			},
			"msg": "success",
		})
	})

	startAgentHandler := func(c *gin.Context) {
		var request startAgentRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "Invalid request body"})
			return
		}
		if strings.TrimSpace(request.ChannelName) == "" || request.RTCUid <= 0 || request.UserUID <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "channel_name, agent_uid, and user_uid are required"})
			return
		}
		if detail := validateSelection(request); detail != "" {
			c.JSON(http.StatusBadRequest, gin.H{"detail": detail})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"code": 0,
			"data": gin.H{
				"agent_id":     fmt.Sprintf("fake-agent-%d", request.RTCUid),
				"channel_name": request.ChannelName,
				"status":       "started",
			},
			"msg": "success",
		})
	}
	router.POST("/startAgent", startAgentHandler)

	stopAgentHandler := func(c *gin.Context) {
		var request stopAgentRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "Invalid request body"})
			return
		}
		if strings.TrimSpace(request.AgentID) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "agent_id is required"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"code": 0, "msg": "success"})
	}
	router.POST("/stopAgent", stopAgentHandler)

	port := os.Getenv("PORT")
	if strings.TrimSpace(port) == "" {
		port = "8000"
	}

	_ = router.Run(":" + port)
}
