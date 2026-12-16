# Gemini MLLM Agent Config

Read this when changing the Go demo's voice model, or session options.

`server/agent.go` reads only `AGORA_APP_ID`, `AGORA_APP_CERTIFICATE`, and
`GOOGLE_API_KEY` from `server/.env.local`. It constructs `NewAgoraClient` and an
`Agent` with one `vendors.NewGeminiLive` provider. The model
(`models/gemini-live-duplex-1` by default, or `models/gemini-live-1`, `gemini-4-live`, `models/gemini-3.8-live` or `models/gemini-3.8-live-extended-thinking`) and the optional thinking level are validated by `normalizeSelection`
and built by `buildMllm`. The SDK builds every supported model with the same body (voice `Puck`, `https://` URL, `advanced_features.enable_mllm`, default `parameters.audio_scenario`) and picks the route from the model name alone. There is no separate STT, LLM, or TTS stage, and `asr`, `llm`, `tts` never appear in the body.

## Wire body

The model sends the SDK's standard Gemini Live body with only `params.model` changed; the SDK does no model-specific body shaping.

`properties` = `advanced_features {enable_mllm, enable_rtm}`, `agent_rtc_uid`, `channel`, `mllm`, `parameters {audio_scenario, data_channel, enable_error_message, enable_metrics}`, `remote_rtc_uids`, `token` (the Go SDK also adds top-level `appid`).
`mllm` = `vendor`, `url` (`https://generativelanguage.googleapis.com`), `api_key`, `params`, plus `greeting_message`. `params` = `model`, `voice` (`Puck`), `transcribe_agent`, `transcribe_user`, plus `instructions` (and `thinking_level` when selected).

Kept extras and why: `enable_rtm` + `parameters.data_channel: "rtm"` and `transcribe_agent`/`transcribe_user` feed the client transcript panel, and `parameters.enable_metrics`/`enable_error_message` feed the latency and error panels (same as the original recipe). Every supported model also gets the persona: `agentInstructions` as `params.instructions` (via `GeminiLiveOptions.Instructions`) and `agentGreeting` as `greeting_message` (via `GeminiLiveOptions.GreetingMessage`), so the agent speaks first. `advanced_features.enable_mllm` and `parameters.audio_scenario: "default"` are SDK defaults (omitting `mllm.url` returns 500). The SDK never sends `mllm.enable`: sending `mllm.enable`, alone or next to `enable_mllm`, stops the agent from sending RTM `message.metrics`, so the latency panel would stay empty. Not sent: `failure_message`, `language_codes`, `turn_detection`, `enable_tools`, `idle_timeout`, `enable_string_uid`. `server/wire_test.go` asserts these exact key sets.

`models/gemini-live-duplex-1`, `models/gemini-live-1`, `gemini-4-live` and `models/gemini-3.8-live-extended-thinking` take an optional `ThinkingLevel`
(`vendors.GeminiThinkingLevelLow`/`Medium`/`High`), sent as `params.thinking_level`
and omitted when unset; plain `models/gemini-3.8-live` rejects it with 400. The SDK handles routing (endpoint and `agora-feature` header)
automatically; do not set URLs or headers.

`models/gemini-live-duplex-1` (Gemini Live Duplex 1) is English (en-US) only, supports server VAD only, takes no conversation history or text input, and supports prebuilt voices only. It is not a `GeminiLive` model: `buildMllm` uses `vendors.NewGeminiLiveDuplex` (mllm vendor `gemini_duplex`, Interactions URL `wss://generativelanguage.googleapis.com/v1beta/interactions/live`, `params.model` `models/gemini-live-duplex-1`) with only `APIKey`, `Instructions`, `GreetingMessage` and `ThinkingLevel`. The SDK always adds `turn_detection: {mode: "server_vad"}`. No voice, language, Google Search, history, text input or `transcribe_*` flags are sent (the Duplex options type has no transcribe fields). `NewGeminiLive` panics for this model.

RTM is enabled for transcripts. Session
options bind the agent UID and requester UID to one RTC channel with a
one-hour expiry and no idle timeout override. The service stores active sessions
for stop calls. When the session is gone (for example after a restart), it
falls back to a stateless stop by agent ID. The stop request has no model, so the
fallback tries the preview route first (SDK `AgoraClient.PreviewRequestOptions`,
used by the preview models) and then the standard route (the 3.8 models) when the
first answers 404. A 404 on both counts as already stopped.

Verify the request shape with `go test ./...` from `server/`. With credentials,
`LIVE_GEMINI_CHECK=1 go test -run TestLiveGemini -v` starts an agent,
checks `RUNNING`, and stops it.
