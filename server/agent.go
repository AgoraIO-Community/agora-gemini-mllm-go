package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AgoraIO/agora-agents-go/v3/agentkit"
	"github.com/AgoraIO/agora-agents-go/v3/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v3/core"
)

// Limits of the v3 API for RTC sessions.
const (
	maxChannelBytes = 64
	maxRTCUID       = 2147483647
)

// Messages for values over the limits. main.go returns them with status 400.
const (
	errChannelTooLong     = "channel must be at most 64 bytes"
	errUIDTooLarge        = "uid must be at most 2147483647"
	errChannelNameTooLong = "channel_name must be at most 64 bytes"
	errAgentUIDTooLarge   = "agent_uid must be at most 2147483647"
	errUserUIDTooLarge    = "user_uid must be at most 2147483647"
)

type agentService struct {
	appID         string
	certificate   string
	googleAPIKey  string
	sessionClient *agentkit.AgoraClient
	stopClient    agentStopper

	mu       sync.Mutex
	sessions map[string]sessionStopper
}

// agentStopper stops a session by ID when this process no longer holds its handle.
type agentStopper interface {
	Stop(ctx context.Context, sessionID string) error
}

// v3SessionStopper stops sessions through the Platform session API
// (POST /v1/projects/{appid}/sessions/{id}:stop). Every model, early access or
// not, runs on the same v3 host, and a stop needs no agora-feature header, so
// one call covers them all.
type v3SessionStopper struct {
	client *agentkit.AgoraClient
}

func (s v3SessionStopper) Stop(ctx context.Context, sessionID string) error {
	_, err := s.client.Sessions.Stop(ctx, sessionID)
	if sessionAlreadyStopped(err) {
		return nil
	}
	return err
}

// sessionAlreadyStopped reports 404 TaskNotFound, or 409 TaskNotRunning / TaskConflict:
// the session is gone or already stopping, so a stop request has nothing left to do.
func sessionAlreadyStopped(err error) bool {
	var apiErr *core.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	if apiErr.StatusCode == http.StatusNotFound {
		return true
	}
	if apiErr.StatusCode != http.StatusConflict || apiErr.Unwrap() == nil {
		return false
	}
	var payload struct {
		Reason string `json:"reason"`
	}
	if json.Unmarshal([]byte(apiErr.Unwrap().Error()), &payload) != nil {
		return false
	}
	return payload.Reason == "TaskNotRunning" || payload.Reason == "TaskConflict"
}

type sessionStopper interface {
	Stop(ctx context.Context) error
}

type configData struct {
	AppID       string `json:"app_id"`
	Token       string `json:"token"`
	UID         string `json:"uid"`
	ChannelName string `json:"channel_name"`
	AgentUID    string `json:"agent_uid"`
}

type startAgentResult struct {
	AgentID     string `json:"agent_id"`
	ChannelName string `json:"channel_name"`
	Status      string `json:"status"`
}

func newAgentService() (*agentService, error) {
	appID := strings.TrimSpace(os.Getenv("AGORA_APP_ID"))
	certificate := strings.TrimSpace(os.Getenv("AGORA_APP_CERTIFICATE"))
	if appID == "" || certificate == "" {
		return nil, errors.New("AGORA_APP_ID and AGORA_APP_CERTIFICATE are required")
	}
	googleAPIKey := strings.TrimSpace(os.Getenv("GOOGLE_API_KEY"))
	if googleAPIKey == "" {
		return nil, errors.New("GOOGLE_API_KEY is required for the Gemini Live models")
	}

	// Area is optional. The default uses the global host, https://agents.api.agora.io.
	// The SDK adds the agora-feature header for the early access Gemini models.
	agoraClient := agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		AppID:          appID,
		AppCertificate: certificate,
	})

	return &agentService{
		appID:         appID,
		certificate:   certificate,
		googleAPIKey:  googleAPIKey,
		sessionClient: agoraClient,
		stopClient:    v3SessionStopper{client: agoraClient},
		sessions:      make(map[string]sessionStopper),
	}, nil
}

func (s *agentService) generateConfig(channel string, uid int) (*configData, error) {
	if uid > maxRTCUID {
		return nil, errors.New(errUIDTooLarge)
	}
	userUID := uid
	if userUID <= 0 {
		userUID = randomInt(1000, 9999999)
	}

	channelName := strings.TrimSpace(channel)
	if channelName == "" {
		channelName = generateChannelName()
	}
	if len(channelName) > maxChannelBytes {
		return nil, errors.New(errChannelTooLong)
	}

	agentUID := randomInt(10000000, 99999999)
	expiry, err := agentkit.ExpiresInHours(1)
	if err != nil {
		return nil, fmt.Errorf("resolve token expiry: %w", err)
	}

	// RTC + RTM only: the client joins the channel and reads agent events over RTM,
	// but this token cannot call the Conversational AI REST API.
	token, err := agentkit.GenerateClientToken(agentkit.GenerateClientTokenOptions{
		AppID:          s.appID,
		AppCertificate: s.certificate,
		ChannelName:    channelName,
		UID:            strconv.Itoa(userUID),
		TokenExpire:    expiry,
	})
	if err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}

	return &configData{
		AppID:       s.appID,
		Token:       token,
		UID:         strconv.Itoa(userUID),
		ChannelName: channelName,
		AgentUID:    strconv.Itoa(agentUID),
	}, nil
}

// modelSelection is the browser's model choice for one session.
type modelSelection struct {
	Model         string
	ThinkingLevel string
}

const (
	// defaultModel is used when the request has no "model". Change this one
	// constant to feature a different supported model.
	defaultModel            = vendors.GeminiLiveDuplexModelLiveDuplex1
	errInvalidModel         = "invalid model; supported models: " + vendors.GeminiLiveDuplexModelLiveDuplex1 + ", " + vendors.GeminiLiveModelLive1 + ", " + vendors.GeminiLiveModel4Live + ", " + vendors.GeminiLiveModel38Live + ", " + vendors.GeminiLiveModel38LiveExtendedThinking
	errInvalidThinkingLevel = "thinkingLevel must be low, medium, or high"
	errThinkingUnsupported  = "thinking level is not supported by "
)

// supportedModels are the Gemini Live models this recipe accepts. The value
// says whether the model takes a thinking level. models/gemini-3.8-live does
// not: the v3 SDK drops params.thinking_level for it, so the server rejects a
// thinking level for that model up front instead of silently ignoring it.
//
// Early access models (Live Duplex 1, Live 1, gemini-4-live) run only as
// ephemeral sessions; the SDK adds `agora-feature: gemini` to their start
// request. The 3.8 models are generally available and need no header.
var supportedModels = map[string]bool{
	vendors.GeminiLiveDuplexModelLiveDuplex1:      true,
	vendors.GeminiLiveModelLive1:                  true,
	vendors.GeminiLiveModel4Live:                  true,
	vendors.GeminiLiveModel38Live:                 false,
	vendors.GeminiLiveModel38LiveExtendedThinking: true,
}

// thinkingLevels are the thinking levels for the models that accept one (all but models/gemini-3.8-live), sent as
// mllm.params.thinking_level. An empty level means "model default": the SDK
// omits the param. The SDK panics on any other value, so the server rejects
// it up front.
var thinkingLevels = map[string]bool{
	vendors.GeminiThinkingLevelLow:    true,
	vendors.GeminiThinkingLevelMedium: true,
	vendors.GeminiThinkingLevelHigh:   true,
}

// normalizeSelection applies defaults and validates the model selection.
func normalizeSelection(selected modelSelection) (modelSelection, error) {
	selected.Model = strings.TrimSpace(selected.Model)
	selected.ThinkingLevel = strings.TrimSpace(selected.ThinkingLevel)
	if selected.Model == "" {
		selected.Model = defaultModel
	}
	supportsThinking, ok := supportedModels[selected.Model]
	if !ok {
		return selected, errors.New(errInvalidModel)
	}
	if selected.ThinkingLevel != "" && !thinkingLevels[selected.ThinkingLevel] {
		return selected, errors.New(errInvalidThinkingLevel)
	}
	if selected.ThinkingLevel != "" && !supportsThinking {
		return selected, errors.New(errThinkingUnsupported + selected.Model)
	}
	return selected, nil
}

// Agent persona, used for every supported model.
// Edit these two strings to change what the agent says first and how it behaves.
// The same text ships in the Next.js and Python versions of this recipe.
const (
	// agentInstructions is the system prompt, sent as agent.instructions.
	agentInstructions = `You are Ada, an agentic developer advocate from Agora. You help developers understand and build with Agora's Conversational AI platform.

Agora is a real-time communications company. The product you represent is the Agora Conversational AI Engine.

If you do not know a specific fact about Agora, say so plainly and suggest checking docs.agora.io. Keep most replies to one or two sentences unless the user explicitly asks for more detail.`
	// agentGreeting is the first thing the agent says, sent as agent.greeting.
	agentGreeting = "Hi there! I'm Ada, your virtual assistant from Agora. How can I help?"
)

// buildMllm builds the Gemini Live provider (or the Duplex provider for Duplex
// 1). The SDK fills in the URL and voice for each model and picks the
// agora-feature header from the model name; do not set them here. The prompt
// and greeting live on the agent (see agent below), so the agent speaks first
// with every model. The optional thinking level is sent as
// mllm.params.thinking_level and omitted when empty. transcribe_agent and
// transcribe_user feed the client transcript panel.
func buildMllm(selected modelSelection, apiKey string) vendors.MLLM {
	if selected.Model == vendors.GeminiLiveDuplexModelLiveDuplex1 {
		// Gemini Live Duplex 1 is its own vendor (gemini_duplex) on the
		// Interactions API. The SDK always sends server VAD. No voice, language,
		// Google Search or transcribe flags are set: the model is English only
		// with prebuilt voices, and the options type has no transcribe fields.
		return vendors.NewGeminiLiveDuplex(vendors.GeminiLiveDuplexOptions{
			APIKey:        apiKey,
			Model:         selected.Model,
			ThinkingLevel: selected.ThinkingLevel,
		})
	}
	return vendors.NewGeminiLive(vendors.GeminiLiveOptions{
		APIKey:          apiKey,
		Model:           selected.Model,
		ThinkingLevel:   selected.ThinkingLevel,
		TranscribeAgent: boolPtr(true),
		TranscribeUser:  boolPtr(true),
	})
}

// agent builds the speech-to-speech agent for one model selection.
//
// v2 also sent advanced_features.enable_rtm and parameters (data_channel,
// enable_metrics, enable_error_message). v3 always delivers transcripts, agent
// state, metrics and errors over RTM, so those fields are gone.
func (s *agentService) agent(selected modelSelection) *agentkit.Agent {
	return agentkit.NewAgent(s.sessionClient,
		agentkit.WithInstructions(agentInstructions),
		agentkit.WithGreeting(agentGreeting),
	).WithMllm(buildMllm(selected, s.googleAPIKey))
}

func (s *agentService) start(channelName string, agentUID, userUID int, selections ...modelSelection) (*startAgentResult, error) {
	channelName = strings.TrimSpace(channelName)
	if channelName == "" {
		return nil, errors.New("channel_name is required and cannot be empty")
	}
	if agentUID <= 0 {
		return nil, errors.New("agent_uid is required and cannot be empty")
	}
	if userUID <= 0 {
		return nil, errors.New("user_uid is required and cannot be empty")
	}

	if len(channelName) > maxChannelBytes {
		return nil, errors.New(errChannelNameTooLong)
	}
	if agentUID > maxRTCUID {
		return nil, errors.New(errAgentUIDTooLarge)
	}
	if userUID > maxRTCUID {
		return nil, errors.New(errUserUIDTooLarge)
	}

	var requested modelSelection
	if len(selections) > 0 {
		requested = selections[0]
	}
	selected, err := normalizeSelection(requested)
	if err != nil {
		return nil, err
	}

	maxDuration := 3600 // hard stop after one hour (seconds)

	// An ephemeral session runs this configuration once without saving it.
	session := s.agent(selected).CreateSession(agentkit.CreateSessionOptions{
		Channel:       channelName,
		AgentUID:      strconv.Itoa(agentUID),
		RemoteUIDs:    []string{strconv.Itoa(userUID)},
		MaxDuration:   &maxDuration,
		AudioScenario: "chorus", // web client → ultra-low-latency chorus profile
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	agentID, err := session.Start(ctx)
	if err != nil {
		return nil, fmt.Errorf("start agent: %w", err)
	}

	s.mu.Lock()
	s.sessions[agentID] = session
	s.mu.Unlock()

	return &startAgentResult{
		AgentID:     agentID,
		ChannelName: channelName,
		Status:      "started",
	}, nil
}

func (s *agentService) stop(agentID string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return errors.New("agent_id is required and cannot be empty")
	}

	s.mu.Lock()
	session, ok := s.sessions[agentID]
	if ok {
		delete(s.sessions, agentID)
	}
	s.mu.Unlock()

	if ok {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		err := session.Stop(ctx)
		if err == nil || sessionAlreadyStopped(err) {
			return nil
		}
		log.Printf("stop agent %s: session handle failed, retrying by session ID: %v", agentID, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := s.stopClient.Stop(ctx, agentID); err != nil {
		return fmt.Errorf("stop agent: %w", err)
	}

	return nil
}

func generateChannelName() string {
	return fmt.Sprintf("ai-conversation-%d-%d", time.Now().Unix(), randomInt(1000, 9999))
}

func randomInt(minInclusive, maxInclusive int) int {
	if maxInclusive <= minInclusive {
		return minInclusive
	}
	return minInclusive + rand.Intn(maxInclusive-minInclusive+1)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func intPtr(value int) *int {
	return &value
}

func boolPtr(value bool) *bool {
	return &value
}

func float64Ptr(value float64) *float64 {
	return &value
}
