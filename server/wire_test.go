package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/AgoraIO/agora-agents-go/v2/agentkit"
	"github.com/AgoraIO/agora-agents-go/v2/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v2/option"
)

// Captures the start request this demo actually sends.
type wireRecorder struct {
	req  *http.Request
	body []byte
}

func (w *wireRecorder) Do(req *http.Request) (*http.Response, error) {
	var b []byte
	if req.Body != nil {
		b, _ = io.ReadAll(req.Body)
	}
	w.req, w.body = req, b
	return &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(`{"agent_id":"a1"}`)),
		Header:     make(http.Header),
	}, nil
}

type wireCapture struct {
	req    *http.Request
	top    map[string]interface{}
	props  map[string]interface{}
	mllm   map[string]interface{}
	params map[string]interface{}
}

// startWithRecorder starts a session against a recording transport. No network
// calls are made.
func startWithRecorder(t *testing.T, selection modelSelection) wireCapture {
	t.Helper()
	t.Setenv("AGORA_APP_ID", "0123456789abcdef0123456789abcdef")
	t.Setenv("AGORA_APP_CERTIFICATE", "0123456789abcdef0123456789abcdef")
	t.Setenv("GOOGLE_API_KEY", "FAKEKEY")
	svc, err := newAgentService()
	if err != nil {
		t.Fatal(err)
	}
	rec := &wireRecorder{}
	svc.sessionClient = agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		Area: option.AreaUS, AppID: "0123456789abcdef0123456789abcdef",
		AppCertificate: "0123456789abcdef0123456789abcdef", HTTPClient: rec,
	})
	if _, err := svc.start("ch", 123456, 100, selection); err != nil {
		t.Fatal(err)
	}
	if rec.req == nil {
		t.Fatal("no request captured")
	}
	var top map[string]interface{}
	if err := json.Unmarshal(rec.body, &top); err != nil {
		t.Fatal(err)
	}
	props, _ := top["properties"].(map[string]interface{})
	mllm, _ := props["mllm"].(map[string]interface{})
	params, _ := mllm["params"].(map[string]interface{})
	return wireCapture{req: rec.req, top: top, props: props, mllm: mllm, params: params}
}

func keysOf(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func assertKeys(t *testing.T, name string, m map[string]interface{}, want ...string) {
	t.Helper()
	sort.Strings(want)
	if got := keysOf(m); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s keys = %v, want %v", name, got, want)
	}
}

// assertExactKeys pins the whole /join body. The model sends the GA Gemini
// 3.8 body (advanced_features.enable_mllm, the SDK default
// parameters.audio_scenario), plus this
// recipe's RTM, transcribe flags, metrics/error flags (same as the original
// recipe), and the gemini-4-live persona (greeting_message, params.instructions)
// plus its optional params.thinking_level.
// asr, llm, and tts must never appear for MLLM. mllm.enable must never appear
// either: with it in the body the agent sends no RTM message.metrics (TTFB),
// so the latency panel stays empty.
func assertExactKeys(t *testing.T, c wireCapture, mllmKeys []string, paramKeys ...string) {
	t.Helper()
	assertKeys(t, "properties", c.props,
		"advanced_features", "agent_rtc_uid", "channel", "mllm", "parameters", "remote_rtc_uids", "token")
	advancedFeatures := c.props["advanced_features"].(map[string]interface{})
	assertKeys(t, "advanced_features", advancedFeatures, "enable_mllm", "enable_rtm")
	if advancedFeatures["enable_mllm"] != true || advancedFeatures["enable_rtm"] != true {
		t.Fatalf("advanced_features = %v", advancedFeatures)
	}
	parameters := c.props["parameters"].(map[string]interface{})
	assertKeys(t, "parameters", parameters, "audio_scenario", "data_channel", "enable_error_message", "enable_metrics")
	if parameters["audio_scenario"] != "default" || parameters["data_channel"] != "rtm" {
		t.Fatalf("parameters = %v", parameters)
	}
	assertKeys(t, "mllm", c.mllm, mllmKeys...)
	assertKeys(t, "mllm.params", c.params, paramKeys...)
	for _, banned := range []string{"asr", "llm", "tts"} {
		if _, ok := c.props[banned]; ok {
			t.Fatalf("properties must not contain %s", banned)
		}
		if _, ok := c.top[banned]; ok {
			t.Fatalf("body must not contain %s", banned)
		}
	}
	if c.mllm["vendor"] != "gemini" {
		t.Fatalf("vendor = %v", c.mllm["vendor"])
	}
	if _, exists := c.mllm["enable"]; exists {
		t.Fatalf("mllm.enable = %v, want absent", c.mllm["enable"])
	}
}

func assertRouting(t *testing.T, c wireCapture) {
	t.Helper()
	if got := c.req.Header.Get(agentkit.PreviewFeatureHeader); got != agentkit.PreviewFeatureGemini {
		t.Fatalf("feature header = %q", got)
	}
	if !strings.HasPrefix(c.req.URL.String(), agentkit.PreviewAPIBaseURL) {
		t.Fatalf("request did not use the expected endpoint: %s", c.req.URL)
	}
	// The model uses the GA Gemini 3.8 defaults.
	if c.mllm["url"] != vendors.GeminiLiveURL {
		t.Fatalf("url = %v, want %s", c.mllm["url"], vendors.GeminiLiveURL)
	}
	if c.params["voice"] != "Puck" {
		t.Fatalf("voice = %v, want Puck", c.params["voice"])
	}
}

func TestLiveModelWireShape(t *testing.T) {
	for _, model := range []string{vendors.GeminiLiveModel4Live, ""} {
		t.Run(model, func(t *testing.T) {
			c := startWithRecorder(t, modelSelection{Model: model})
			assertRouting(t, c)
			want := model
			if want == "" {
				want = defaultModel
			}
			if c.params["model"] != want {
				t.Fatalf("model = %v", c.params["model"])
			}
			assertExactKeys(t, c, []string{"api_key", "greeting_message", "params", "url", "vendor"},
				"instructions", "model", "voice", "transcribe_agent", "transcribe_user")
			// No thinking level selected: the SDK omits thinking_level.
			if _, exists := c.params["thinking_level"]; exists {
				t.Fatalf("thinking_level = %v, want absent when unset", c.params["thinking_level"])
			}
			if c.mllm["greeting_message"] != agentGreeting {
				t.Fatalf("greeting_message = %v", c.mllm["greeting_message"])
			}
			if c.params["instructions"] != agentInstructions {
				t.Fatalf("instructions = %v", c.params["instructions"])
			}
		})
	}
}

func TestLiveModelThinkingLevel(t *testing.T) {
	for _, level := range []string{vendors.GeminiThinkingLevelLow, vendors.GeminiThinkingLevelMedium, vendors.GeminiThinkingLevelHigh} {
		t.Run(level, func(t *testing.T) {
			c := startWithRecorder(t, modelSelection{Model: vendors.GeminiLiveModel4Live, ThinkingLevel: level})
			assertRouting(t, c)
			assertExactKeys(t, c, []string{"api_key", "greeting_message", "params", "url", "vendor"},
				"instructions", "model", "voice", "thinking_level", "transcribe_agent", "transcribe_user")
			if c.params["thinking_level"] != level {
				t.Fatalf("thinking_level = %v, want %s", c.params["thinking_level"], level)
			}
			if c.mllm["greeting_message"] != agentGreeting || c.params["instructions"] != agentInstructions {
				t.Fatal("gemini-4-live should keep the persona with a thinking level")
			}
		})
	}
}

func TestNormalizeSelectionThinkingLevel(t *testing.T) {
	for _, level := range []string{"", "low", "medium", "high"} {
		if _, err := normalizeSelection(modelSelection{Model: vendors.GeminiLiveModel4Live, ThinkingLevel: level}); err != nil {
			t.Fatalf("thinking level %q should be allowed: %v", level, err)
		}
	}
	for _, level := range []string{"none", "minimal", "HIGH", "max"} {
		_, err := normalizeSelection(modelSelection{Model: vendors.GeminiLiveModel4Live, ThinkingLevel: level})
		if err == nil || err.Error() != errInvalidThinkingLevel {
			t.Fatalf("thinking level %q should be rejected, got %v", level, err)
		}
	}
}

func TestSupportedModelsMatchSDK(t *testing.T) {
	for model := range supportedModels {
		if !vendors.IsGeminiLiveEAPModel(model) {
			t.Fatalf("%s should be an SDK Gemini Live model", model)
		}
	}
	if len(supportedModels) != 1 || !supportedModels[vendors.GeminiLiveModel4Live] {
		t.Fatalf("supportedModels = %v, want only gemini-4-live", supportedModels)
	}
}

func TestStatelessStopUsesRoutedEndpoint(t *testing.T) {
	rec := &wireRecorder{}
	stopper := &routedStopClient{client: agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		Area: option.AreaUS, AppID: "0123456789abcdef0123456789abcdef",
		AppCertificate: "0123456789abcdef0123456789abcdef", HTTPClient: rec,
	})}
	if err := stopper.StopAgent(context.Background(), "agent-9"); err != nil {
		t.Fatal(err)
	}
	if rec.req == nil {
		t.Fatal("no request captured")
	}
	if got := rec.req.Header.Get(agentkit.PreviewFeatureHeader); got != agentkit.PreviewFeatureGemini {
		t.Fatalf("feature header = %q", got)
	}
	if !strings.HasPrefix(rec.req.URL.String(), agentkit.PreviewAPIBaseURL+"/") || !strings.HasSuffix(rec.req.URL.Path, "/agents/agent-9/leave") {
		t.Fatalf("stop used %s, want the routed leave endpoint", rec.req.URL)
	}
	if !strings.HasPrefix(rec.req.Header.Get("Authorization"), "agora token=") {
		t.Fatal("stop request is missing the ConvoAI token")
	}
}
