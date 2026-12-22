package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/AgoraIO/agora-agents-go/v3/agentkit"
	"github.com/AgoraIO/agora-agents-go/v3/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v3/core"
)

const testAppID = "0123456789abcdef0123456789abcdef"

type recordedRequest struct {
	Method  string
	Path    string
	Feature string
	Body    map[string]interface{}
}

// platformStub is a local stand-in for the v3 Platform API. The SDK sends
// requests to it through AGORA_AGENTS_V3_BASE_URL, so the real path, headers
// and body are recorded. No network calls leave the machine.
type platformStub struct {
	mu       sync.Mutex
	requests []recordedRequest
}

func newPlatformStub(t *testing.T) *platformStub {
	t.Helper()
	stub := &platformStub{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := recordedRequest{Method: r.Method, Path: r.URL.Path, Feature: r.Header.Get(agentkit.PreviewFeatureHeader)}
		_ = json.NewDecoder(r.Body).Decode(&rec.Body)
		stub.mu.Lock()
		stub.requests = append(stub.requests, rec)
		stub.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, ":stop") {
			if strings.Contains(r.URL.Path, "/gone:") {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"reason":"TaskNotRunning"}`))
				return
			}
			_, _ = w.Write([]byte(`{"agent_session_id":"sess-1","status":"stopping","create_ts":1,"stop_ts":null,"failure":null}`))
			return
		}
		_, _ = w.Write([]byte(`{"agent_session_id":"sess-1","status":"STARTING","create_ts":1}`))
	}))
	t.Cleanup(server.Close)
	t.Setenv("AGORA_AGENTS_V3_BASE_URL", server.URL)
	return stub
}

func (p *platformStub) find(t *testing.T, method, suffix string) recordedRequest {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, req := range p.requests {
		if req.Method == method && strings.HasSuffix(req.Path, suffix) {
			return req
		}
	}
	t.Fatalf("no %s request ending in %q; got %+v", method, suffix, p.requests)
	return recordedRequest{}
}

type wireCapture struct {
	req      recordedRequest
	agent    map[string]interface{}
	pipeline map[string]interface{}
	mllm     map[string]interface{}
	params   map[string]interface{}
}

func newTestService(t *testing.T) *agentService {
	t.Helper()
	t.Setenv("AGORA_APP_ID", testAppID)
	t.Setenv("AGORA_APP_CERTIFICATE", testAppID)
	t.Setenv("GOOGLE_API_KEY", "FAKEKEY")
	svc, err := newAgentService()
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// startWithStub starts a session against the Platform API stub.
func startWithStub(t *testing.T, selection modelSelection) wireCapture {
	t.Helper()
	stub := newPlatformStub(t)
	svc := newTestService(t)
	result, err := svc.start("ch", 123456, 100, selection)
	if err != nil {
		t.Fatal(err)
	}
	if result.AgentID != "sess-1" {
		t.Fatalf("agent id = %q, want the v3 session ID", result.AgentID)
	}
	req := stub.find(t, http.MethodPost, "/sessions/ephemeral")
	agent, _ := req.Body["agent"].(map[string]interface{})
	pipeline, _ := agent["pipeline"].(map[string]interface{})
	mllm, _ := pipeline["mllm"].(map[string]interface{})
	params, _ := mllm["params"].(map[string]interface{})
	return wireCapture{req: req, agent: agent, pipeline: pipeline, mllm: mllm, params: params}
}

func keysOf(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

var allModels = []string{
	vendors.GeminiLiveDuplexModelLiveDuplex1,
	vendors.GeminiLiveModelLive1,
	vendors.GeminiLiveModel4Live,
	vendors.GeminiLiveModel38Live,
	vendors.GeminiLiveModel38LiveExtendedThinking,
}

// thinkingModels are the models that take a thinking level.
var thinkingModels = []string{
	vendors.GeminiLiveDuplexModelLiveDuplex1,
	vendors.GeminiLiveModelLive1,
	vendors.GeminiLiveModel4Live,
	vendors.GeminiLiveModel38LiveExtendedThinking,
}

// earlyAccess reports whether the model is an early access Gemini model that
// must run as an ephemeral session with agora-feature: gemini.
func earlyAccess(model string) bool {
	return vendors.IsGeminiLivePreviewModel(model) || vendors.IsGeminiLiveDuplexModel(model)
}

func assertWire(t *testing.T, c wireCapture, model string) {
	t.Helper()
	wantPath := "/conversational-ai/v1/projects/" + testAppID + "/sessions/ephemeral"
	if c.req.Path != wantPath {
		t.Fatalf("path = %s, want %s", c.req.Path, wantPath)
	}
	wantFeature := ""
	if earlyAccess(model) {
		wantFeature = agentkit.PreviewFeatureGemini
	}
	if c.req.Feature != wantFeature {
		t.Fatalf("%s agora-feature = %q, want %q", model, c.req.Feature, wantFeature)
	}
	if c.pipeline["mode"] != "realtime" {
		t.Fatalf("pipeline mode = %v, want realtime", c.pipeline["mode"])
	}
	for _, banned := range []string{"asr", "llm", "tts"} {
		if _, ok := c.pipeline[banned]; ok {
			t.Fatalf("pipeline must not contain %s", banned)
		}
	}
	if c.mllm["model"] != model {
		t.Fatalf("mllm.model = %v, want %s", c.mllm["model"], model)
	}
	if !strings.Contains(mustJSON(t, c.mllm["credential"]), "FAKEKEY") {
		t.Fatalf("mllm credential is missing the Google key")
	}
	// The persona applies to every model and lives on the agent.
	if c.agent["instructions"] != agentInstructions {
		t.Fatalf("instructions = %v", c.agent["instructions"])
	}
	if greeting, _ := c.agent["greeting"].(map[string]interface{}); greeting["text"] != agentGreeting {
		t.Fatalf("greeting = %v", c.agent["greeting"])
	}
	if vendors.IsGeminiLiveDuplexModel(model) {
		// Duplex 1 is its own vendor on the Interactions URL with server VAD
		// and no voice or transcribe flags.
		if c.mllm["vendor"] != "gemini_duplex" || c.mllm["url"] != vendors.GeminiLiveDuplexURL {
			t.Fatalf("duplex mllm = %v", c.mllm)
		}
		if td, _ := c.pipeline["turn_detection"].(map[string]interface{}); td["type"] != "server_vad" {
			t.Fatalf("turn_detection = %v, want server_vad", c.pipeline["turn_detection"])
		}
		for _, k := range []string{"voice", "transcribe_agent", "transcribe_user"} {
			if _, ok := c.params[k]; ok {
				t.Fatalf("duplex must not send params.%s", k)
			}
		}
	} else {
		if c.mllm["vendor"] != "gemini" {
			t.Fatalf("vendor = %v, want gemini", c.mllm["vendor"])
		}
		if c.params["voice"] != "Puck" || c.params["transcribe_agent"] != true || c.params["transcribe_user"] != true {
			t.Fatalf("params = %v", c.params)
		}
	}
	// v2-only fields are gone; RTC settings live on the transport.
	body := mustJSON(t, c.req.Body)
	for _, gone := range []string{"enable_rtm", "data_channel", "enable_metrics", "enable_error_message", "enable_string_uid", "expires_in", "advanced_features", "greeting_message"} {
		if strings.Contains(body, gone) {
			t.Fatalf("v3 body must not contain %s: %s", gone, body)
		}
	}
	transport, _ := c.req.Body["transport"].(map[string]interface{})
	if transport["channel"] != "ch" || transport["uid"] != "123456" || transport["audio_scenario"] != "chorus" {
		t.Fatalf("transport = %v", transport)
	}
	lifecycle, _ := c.req.Body["lifecycle"].(map[string]interface{})
	if lifecycle["max_duration_ms"] != float64(3600000) {
		t.Fatalf("lifecycle = %v", lifecycle)
	}
}

func TestLiveModelWireShape(t *testing.T) {
	for _, model := range append([]string{""}, allModels...) {
		t.Run(model, func(t *testing.T) {
			c := startWithStub(t, modelSelection{Model: model})
			want := model
			if want == "" {
				want = defaultModel
			}
			assertWire(t, c, want)
			// No thinking level selected: the SDK omits thinking_level.
			if _, exists := c.params["thinking_level"]; exists {
				t.Fatalf("thinking_level = %v, want absent when unset", c.params["thinking_level"])
			}
		})
	}
}

func TestDefaultModelIsDuplex1(t *testing.T) {
	if defaultModel != vendors.GeminiLiveDuplexModelLiveDuplex1 {
		t.Fatalf("defaultModel = %s, want %s", defaultModel, vendors.GeminiLiveDuplexModelLiveDuplex1)
	}
	selected, err := normalizeSelection(modelSelection{})
	if err != nil || selected.Model != vendors.GeminiLiveDuplexModelLiveDuplex1 {
		t.Fatalf("empty model = %+v, %v; want %s", selected, err, vendors.GeminiLiveDuplexModelLiveDuplex1)
	}
}

func TestLiveModelThinkingLevel(t *testing.T) {
	for _, model := range thinkingModels {
		for _, level := range []string{vendors.GeminiThinkingLevelLow, vendors.GeminiThinkingLevelMedium, vendors.GeminiThinkingLevelHigh} {
			t.Run(model+"/"+level, func(t *testing.T) {
				c := startWithStub(t, modelSelection{Model: model, ThinkingLevel: level})
				assertWire(t, c, model)
				if c.params["thinking_level"] != level {
					t.Fatalf("thinking_level = %v, want %s", c.params["thinking_level"], level)
				}
			})
		}
	}
}

func TestNormalizeSelectionThinkingLevel(t *testing.T) {
	for _, model := range thinkingModels {
		for _, level := range []string{"", "low", "medium", "high"} {
			if _, err := normalizeSelection(modelSelection{Model: model, ThinkingLevel: level}); err != nil {
				t.Fatalf("%s thinking level %q should be allowed: %v", model, level, err)
			}
		}
		for _, level := range []string{"none", "minimal", "HIGH", "max"} {
			_, err := normalizeSelection(modelSelection{Model: model, ThinkingLevel: level})
			if err == nil || err.Error() != errInvalidThinkingLevel {
				t.Fatalf("%s thinking level %q should be rejected, got %v", model, level, err)
			}
		}
	}
}

// The v3 SDK silently drops params.thinking_level for models/gemini-3.8-live,
// so the recipe rejects the combination with a 400 instead.
func TestPlain38RejectsThinkingLevel(t *testing.T) {
	if _, err := normalizeSelection(modelSelection{Model: vendors.GeminiLiveModel38Live}); err != nil {
		t.Fatalf("models/gemini-3.8-live without a thinking level should be allowed: %v", err)
	}
	_, err := normalizeSelection(modelSelection{Model: vendors.GeminiLiveModel38Live, ThinkingLevel: "low"})
	if err == nil || err.Error() != "thinking level is not supported by models/gemini-3.8-live" {
		t.Fatalf("got %v", err)
	}
	if status, _ := toHTTPError(err); status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
	_, err = normalizeSelection(modelSelection{Model: vendors.GeminiLiveModel38Live, ThinkingLevel: "max"})
	if err == nil || err.Error() != errInvalidThinkingLevel {
		t.Fatalf("got %v", err)
	}
}

func TestUnsupportedModelsRejected(t *testing.T) {
	for _, model := range []string{"unknown", vendors.GeminiLiveModel4LiveTranslate} {
		_, err := normalizeSelection(modelSelection{Model: model})
		if err == nil || err.Error() != errInvalidModel {
			t.Fatalf("%s should be rejected, got %v", model, err)
		}
		for _, supported := range allModels {
			if !strings.Contains(err.Error(), supported) {
				t.Fatalf("error %q should list %s", err, supported)
			}
		}
	}
}

func TestSupportedModelsMatchSDK(t *testing.T) {
	if len(supportedModels) != len(allModels) {
		t.Fatalf("supportedModels = %v, want %v", supportedModels, allModels)
	}
	for _, model := range allModels {
		if _, ok := supportedModels[model]; !ok {
			t.Fatalf("supportedModels is missing %s", model)
		}
	}
}

func TestStopUsesSessionStopForEveryModel(t *testing.T) {
	for _, model := range allModels {
		stub := newPlatformStub(t)
		svc := newTestService(t)
		if _, err := svc.start("ch", 123456, 100, modelSelection{Model: model}); err != nil {
			t.Fatal(err)
		}
		if err := svc.stop("sess-1"); err != nil {
			t.Fatalf("%s stop: %v", model, err)
		}
		stub.find(t, http.MethodPost, "/projects/"+testAppID+"/sessions/sess-1:stop")
	}
}

// After a restart the handle is gone; a session that already ended
// server-side (409 TaskNotRunning) still stops cleanly.
func TestStatelessStopTreatsFinishedSessionAsStopped(t *testing.T) {
	stub := newPlatformStub(t)
	svc := newTestService(t)
	if err := svc.stop("gone"); err != nil {
		t.Fatalf("stop of a finished session returned error: %v", err)
	}
	stub.find(t, http.MethodPost, "/sessions/gone:stop")
}

func TestSessionAlreadyStopped(t *testing.T) {
	apiError := func(status int, body string) error {
		return core.NewAPIError(status, http.Header{}, errors.New(body))
	}
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"not found", apiError(http.StatusNotFound, `{"reason":"TaskNotFound"}`), true},
		{"not running", apiError(http.StatusConflict, `{"reason":"TaskNotRunning"}`), true},
		{"stopping", apiError(http.StatusConflict, `{"reason":"TaskConflict"}`), true},
		{"other conflict", apiError(http.StatusConflict, `{"reason":"IdempotencyKeyConflict"}`), false},
		{"server error", apiError(http.StatusInternalServerError, `{"reason":"InternalError"}`), false},
		{"transport error", errors.New("connection reset"), false},
		{"nil", nil, false},
	}
	for _, tc := range cases {
		if got := sessionAlreadyStopped(tc.err); got != tc.want {
			t.Errorf("%s: sessionAlreadyStopped = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestStartRejectsValuesOverV3Limits(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.start(strings.Repeat("c", 65), 1, 2); err == nil || err.Error() != errChannelNameTooLong {
		t.Fatalf("expected %q, got %v", errChannelNameTooLong, err)
	}
	if _, err := svc.start("room", maxRTCUID+1, 2); err == nil || err.Error() != errAgentUIDTooLarge {
		t.Fatalf("expected %q, got %v", errAgentUIDTooLarge, err)
	}
	if _, err := svc.generateConfig("room", maxRTCUID+1); err == nil || err.Error() != errUIDTooLarge {
		t.Fatalf("expected %q, got %v", errUIDTooLarge, err)
	}
	if status, _ := toHTTPError(errors.New(errChannelNameTooLong)); status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
}

func mustJSON(t *testing.T, v interface{}) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(raw)
}
