package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	Agora "github.com/AgoraIO/agora-agents-go/v2"
	"github.com/AgoraIO/agora-agents-go/v2/agentkit"
	"github.com/AgoraIO/agora-agents-go/v2/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v2/core"
	"github.com/AgoraIO/agora-agents-go/v2/option"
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

type agentStopper interface {
	StopAgent(ctx context.Context, agentID string) error
}

// routedStopClient stops an agent by ID when its in-memory session is gone,
// for example after a server restart. The stop request carries no model, so the
// route is not known. The preview models (Live 1, Live Duplex 1, gemini-4-live) run on the
// preview route and the 3.8 models run on the standard production route, so it tries the preview route first and
// then the standard route when the first answers 404. A 404 on both means the
// agent is already stopped.
type routedStopClient struct {
	client *agentkit.AgoraClient
}

func (p *routedStopClient) StopAgent(ctx context.Context, agentID string) error {
	token, err := agentkit.GenerateConvoAIToken(agentkit.GenerateConvoAITokenOptions{
		AppID: p.client.AppID(), AppCertificate: p.client.AppCertificate(), ChannelName: "stop", UID: 0,
	})
	if err != nil {
		return err
	}
	// The SDK's preview options send the call to the preview host with the
	// agora-feature header. No extra options means the standard route.
	preview := append([]option.RequestOption{option.WithToken(token)},
		p.client.PreviewRequestOptions(agentkit.PreviewFeatureGemini)...)
	standard := []option.RequestOption{option.WithToken(token)}

	for _, opts := range [][]option.RequestOption{preview, standard} {
		err = p.client.Agents.Stop(ctx, &Agora.StopAgentsRequest{Appid: p.client.AppID(), AgentID: agentID}, opts...)
		if !isNotFound(err) {
			return err
		}
	}
	return nil
}

func isNotFound(err error) bool {
	var apiErr *core.APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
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

	// AgentSession detects the Gemini MLLM and pins the matching route and header.
	agoraClient := agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		Area:           option.AreaUS,
		AppID:          appID,
		AppCertificate: certificate,
	})

	return &agentService{
		appID:         appID,
		certificate:   certificate,
		googleAPIKey:  googleAPIKey,
		sessionClient: agoraClient,
		stopClient:    &routedStopClient{client: agoraClient},
		sessions:      make(map[string]sessionStopper),
	}, nil
}

func (s *agentService) generateConfig(channel string, uid int) (*configData, error) {
	userUID := uid
	if userUID <= 0 {
		userUID = randomInt(1000, 9999999)
	}

	channelName := strings.TrimSpace(channel)
	if channelName == "" {
		channelName = generateChannelName()
	}

	agentUID := randomInt(10000000, 99999999)
	expiry, err := agentkit.ExpiresInHours(1)
	if err != nil {
		return nil, fmt.Errorf("resolve token expiry: %w", err)
	}

	token, err := agentkit.GenerateConvoAIToken(agentkit.GenerateConvoAITokenOptions{
		AppID:          s.appID,
		AppCertificate: s.certificate,
		ChannelName:    channelName,
		UID:            userUID,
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

// supportedModels are the Gemini Live models this recipe accepts. The SDK
// routes each one by model name. The value says whether the model takes a
// thinking level.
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
	// agentInstructions is the system prompt, sent as mllm.params.instructions.
	agentInstructions = `You are Ada, an agentic developer advocate from Agora. You help developers understand and build with Agora's Conversational AI platform.

Agora is a real-time communications company. The product you represent is the Agora Conversational AI Engine.

If you do not know a specific fact about Agora, say so plainly and suggest checking docs.agora.io. Keep most replies to one or two sentences unless the user explicitly asks for more detail.`
	// agentGreeting is the first thing the agent says, sent as mllm.greeting_message.
	agentGreeting = "Hi there! I'm Ada, your virtual assistant from Agora. How can I help?"
)

// buildMllm builds the Gemini Live provider (or the Duplex provider for Duplex 1). The SDK builds the
// model with the same body for all supported models (URL, Puck voice,
// advanced_features.enable_mllm, default audio_scenario) and picks the routing and feature header from the
// model name; do not set them here. Every model gets the system prompt (Instructions ->
// mllm.params.instructions) and the greeting (GreetingMessage ->
// mllm.greeting_message), so the agent speaks first. The optional thinking
// level (ThinkingLevel -> mllm.params.thinking_level, omitted when empty). There is no failure
// message, language code, or turn-detection override. transcribe_agent and
// transcribe_user feed the client transcript panel (same as the original recipe).
func buildMllm(selected modelSelection, apiKey string) vendors.MLLM {
	if selected.Model == vendors.GeminiLiveDuplexModelLiveDuplex1 {
		// Gemini Live Duplex 1 is its own vendor (gemini_duplex) on the Interactions
		// API. The SDK always sends server VAD, and routes it to the preview host.
		// No voice, language, Google Search, history or transcribe flags are set:
		// the model is English only with prebuilt voices, and the options type has
		// no transcribe fields.
		return vendors.NewGeminiLiveDuplex(vendors.GeminiLiveDuplexOptions{
			APIKey:          apiKey,
			Model:           selected.Model,
			Instructions:    agentInstructions,
			GreetingMessage: agentGreeting,
			ThinkingLevel:   selected.ThinkingLevel,
		})
	}
	opts := vendors.GeminiLiveOptions{
		APIKey:          apiKey,
		Model:           selected.Model,
		Instructions:    agentInstructions,
		GreetingMessage: agentGreeting,
		ThinkingLevel:   selected.ThinkingLevel,
		TranscribeAgent: boolPtr(true),
		TranscribeUser:  boolPtr(true),
	}
	return vendors.NewGeminiLive(opts)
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

	var requested modelSelection
	if len(selections) > 0 {
		requested = selections[0]
	}
	selected, err := normalizeSelection(requested)
	if err != nil {
		return nil, err
	}

	expiresIn, err := agentkit.ExpiresInHours(1)
	if err != nil {
		return nil, fmt.Errorf("resolve session expiry: %w", err)
	}

	// Same as the original recipe: RTM carries transcripts (Agora toolkit),
	// state, latency metrics, and errors to the client.
	enableRTM := true
	enableMetrics := true
	enableErrorMessage := true
	dataChannel := agentkit.ParametersDataChannel("rtm")

	agent := agentkit.NewAgent(s.sessionClient,
		agentkit.WithAdvancedFeatures(&agentkit.AdvancedFeatures{EnableRtm: &enableRTM}),
		agentkit.WithParameters(&agentkit.SessionParams{
			DataChannel:        &dataChannel,
			EnableErrorMessage: &enableErrorMessage,
			EnableMetrics:      &enableMetrics,
		}),
	).WithMllm(buildMllm(selected, s.googleAPIKey))

	session := agent.CreateSession(agentkit.CreateSessionOptions{
		Channel:    channelName,
		AgentUID:   strconv.Itoa(agentUID),
		RemoteUIDs: []string{strconv.Itoa(userUID)},
		ExpiresIn:  expiresIn,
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

		if err := session.Stop(ctx); err == nil {
			return nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := s.stopClient.StopAgent(ctx, agentID); err != nil {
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
