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

func isDuplex(c wireCapture) bool {
	return c.params["model"] == vendors.GeminiLiveDuplexModelLiveDuplex1
}

// assertExactKeys pins the whole /join body. The model sends the GA Gemini
// 3.8 body (advanced_features.enable_mllm, the SDK default
// parameters.audio_scenario), plus this
// recipe's RTM, transcribe flags, metrics/error flags (same as the original
// recipe), and the persona (greeting_message, params.instructions)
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
	// Gemini Live Duplex 1 is its own vendor: the SDK adds turn_detection and
	// the recipe sends no voice or transcribe flags.
	duplex := isDuplex(c)
	if duplex {
		mllmKeys = append(append([]string{}, mllmKeys...), "turn_detection")
		var kept []string
		for _, k := range paramKeys {
			if k != "voice" && k != "transcribe_agent" && k != "transcribe_user" {
				kept = append(kept, k)
			}
		}
		paramKeys = kept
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
	wantVendor := "gemini"
	if duplex {
		wantVendor = "gemini_duplex"
		td, _ := c.mllm["turn_detection"].(map[string]interface{})
		if td["mode"] != "server_vad" {
			t.Fatalf("turn_detection = %v, want mode server_vad", c.mllm["turn_detection"])
		}
	}
	if c.mllm["vendor"] != wantVendor {
		t.Fatalf("vendor = %v, want %s", c.mllm["vendor"], wantVendor)
	}
	if _, exists := c.mllm["enable"]; exists {
		t.Fatalf("mllm.enable = %v, want absent", c.mllm["enable"])
	}
}

// assertRouting checks the route the SDK picked for the model: the preview models
// go to the preview endpoint with the feature header, the 3.8 models do not.
func assertRouting(t *testing.T, c wireCapture, model string) {
	t.Helper()
	got := c.req.Header.Get(agentkit.PreviewFeatureHeader)
	if vendors.IsGeminiLivePreviewModel(model) || vendors.IsGeminiLiveDuplexModel(model) {
		if got != agentkit.PreviewFeatureGemini {
			t.Fatalf("%s feature header = %q", model, got)
		}
		if !strings.HasPrefix(c.req.URL.String(), agentkit.PreviewAPIBaseURL) {
			t.Fatalf("%s did not use the preview endpoint: %s", model, c.req.URL)
		}
	} else {
		if got != "" {
			t.Fatalf("%s should not send a feature header, got %q", model, got)
		}
		if strings.HasPrefix(c.req.URL.String(), agentkit.PreviewAPIBaseURL) {
			t.Fatalf("%s should not use the preview endpoint: %s", model, c.req.URL)
		}
	}
	if isDuplex(c) {
		// Duplex 1 uses the Interactions URL and no voice.
		if c.mllm["url"] != vendors.GeminiLiveDuplexURL {
			t.Fatalf("url = %v, want %s", c.mllm["url"], vendors.GeminiLiveDuplexURL)
		}
		if _, ok := c.params["voice"]; ok {
			t.Fatalf("voice = %v, want absent for Duplex 1", c.params["voice"])
		}
		return
	}
	// All Gemini Live models share the same body defaults.
	if c.mllm["url"] != vendors.GeminiLiveURL {
		t.Fatalf("url = %v, want %s", c.mllm["url"], vendors.GeminiLiveURL)
	}
	if c.params["voice"] != "Puck" {
		t.Fatalf("voice = %v, want Puck", c.params["voice"])
	}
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

func TestLiveModelWireShape(t *testing.T) {
	for _, model := range append([]string{""}, allModels...) {
		t.Run(model, func(t *testing.T) {
			c := startWithRecorder(t, modelSelection{Model: model})
			want := model
			if want == "" {
				want = defaultModel
			}
			assertRouting(t, c, want)
			if c.params["model"] != want {
				t.Fatalf("model = %v, want %s", c.params["model"], want)
			}
			assertExactKeys(t, c, []string{"api_key", "greeting_message", "params", "url", "vendor"},
				"instructions", "model", "voice", "transcribe_agent", "transcribe_user")
			// No thinking level selected: the SDK omits thinking_level.
			if _, exists := c.params["thinking_level"]; exists {
				t.Fatalf("thinking_level = %v, want absent when unset", c.params["thinking_level"])
			}
			// The greeting and system prompt apply to every model.
			if c.mllm["greeting_message"] != agentGreeting {
				t.Fatalf("greeting_message = %v", c.mllm["greeting_message"])
			}
			if c.params["instructions"] != agentInstructions {
				t.Fatalf("instructions = %v", c.params["instructions"])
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
				c := startWithRecorder(t, modelSelection{Model: model, ThinkingLevel: level})
				assertRouting(t, c, model)
				assertExactKeys(t, c, []string{"api_key", "greeting_message", "params", "url", "vendor"},
					"instructions", "model", "voice", "thinking_level", "transcribe_agent", "transcribe_user")
				if c.params["thinking_level"] != level {
					t.Fatalf("thinking_level = %v, want %s", c.params["thinking_level"], level)
				}
				if c.mllm["greeting_message"] != agentGreeting || c.params["instructions"] != agentInstructions {
					t.Fatalf("%s should keep the persona with a thinking level", model)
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
	// An invalid value is still reported as invalid.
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
	for model := range supportedModels {
		if _, err := normalizeSelection(modelSelection{Model: model}); err != nil {
			t.Fatalf("%s: %v", model, err)
		}
	}
	if len(supportedModels) != len(allModels) {
		t.Fatalf("supportedModels = %v, want %v", supportedModels, allModels)
	}
	for _, model := range allModels {
		if _, ok := supportedModels[model]; !ok {
			t.Fatalf("supportedModels is missing %s", model)
		}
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

// routeStub answers each stop call by host and records which hosts were hit.
type routeStub struct {
	previewStatus  int
	standardStatus int
	hosts          []string
	features       []string
}

func (r *routeStub) Do(req *http.Request) (*http.Response, error) {
	status := r.standardStatus
	if strings.HasPrefix(req.URL.String(), agentkit.PreviewAPIBaseURL+"/") {
		status = r.previewStatus
	}
	r.hosts = append(r.hosts, req.URL.Host)
	r.features = append(r.features, req.Header.Get(agentkit.PreviewFeatureHeader))
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(`{}`)),
		Header:     make(http.Header),
	}, nil
}

func stopWithStub(t *testing.T, stub *routeStub) error {
	t.Helper()
	stopper := &routedStopClient{client: agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		Area: option.AreaUS, AppID: "0123456789abcdef0123456789abcdef",
		AppCertificate: "0123456789abcdef0123456789abcdef", HTTPClient: stub,
	})}
	return stopper.StopAgent(context.Background(), "agent-9")
}

// A preview-model agent lives on the preview route; the first call stops it.
func TestStatelessStopReachesPreviewRouteForPreviewModels(t *testing.T) {
	stub := &routeStub{previewStatus: 200, standardStatus: 404}
	if err := stopWithStub(t, stub); err != nil {
		t.Fatal(err)
	}
	if len(stub.hosts) != 1 || stub.features[0] != agentkit.PreviewFeatureGemini {
		t.Fatalf("hosts=%v features=%v, want one preview call", stub.hosts, stub.features)
	}
}

// A 3.8 agent is not on the preview route; the standard route stops it.
func TestStatelessStopReachesStandardRouteForGemini38(t *testing.T) {
	stub := &routeStub{previewStatus: 404, standardStatus: 200}
	if err := stopWithStub(t, stub); err != nil {
		t.Fatal(err)
	}
	if len(stub.hosts) != 2 {
		t.Fatalf("hosts=%v, want preview then standard", stub.hosts)
	}
	if stub.features[0] != agentkit.PreviewFeatureGemini || stub.features[1] != "" {
		t.Fatalf("features=%v, want the standard call to carry no preview header", stub.features)
	}
	if stub.hosts[0] == stub.hosts[1] {
		t.Fatalf("both calls hit %s", stub.hosts[0])
	}
}

func TestStatelessStopTreatsNotFoundOnBothRoutesAsStopped(t *testing.T) {
	stub := &routeStub{previewStatus: 404, standardStatus: 404}
	if err := stopWithStub(t, stub); err != nil {
		t.Fatalf("404 on both routes should read as already stopped, got %v", err)
	}
	if len(stub.hosts) != 2 {
		t.Fatalf("hosts=%v, want both routes tried", stub.hosts)
	}
}

func TestStatelessStopReturnsNonNotFoundErrors(t *testing.T) {
	stub := &routeStub{previewStatus: 500, standardStatus: 200}
	if err := stopWithStub(t, stub); err == nil {
		t.Fatal("expected the 500 to be returned")
	}
	// The SDK may retry a 500 on the same route; it must not move to the standard route.
	for _, feature := range stub.features {
		if feature != agentkit.PreviewFeatureGemini {
			t.Fatalf("features=%v, a 500 must not fall through", stub.features)
		}
	}
}
