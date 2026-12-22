# Gemini MLLM Agent Config

Read this when changing the Go demo's voice model, or session options.

`server/agent.go` reads only `AGORA_APP_ID`, `AGORA_APP_CERTIFICATE`, and
`GOOGLE_API_KEY` from `server/.env.local`. It constructs `NewAgoraClient` and an
`Agent` with one `vendors.NewGeminiLive` provider. The model
(`models/gemini-live-duplex-1` by default, or `models/gemini-live-1`, `gemini-4-live`, `models/gemini-3.8-live` or `models/gemini-3.8-live-extended-thinking`) and the optional thinking level are validated by `normalizeSelection`
and built by `buildMllm`. The SDK builds every supported model with the same body (voice `Puck`) and picks the route from the model name alone. There is no separate STT, LLM, or TTS stage, and `asr`, `llm`, `tts` never appear in the body.

## Wire body

The SDK starts an ephemeral session: `POST /v1/projects/{appid}/sessions/ephemeral` on `https://agents.api.agora.io`, with `agora-feature: gemini` for the early access models.

Top level = `agent`, `transport`, `lifecycle`. `agent.pipeline` = `mode: realtime` and `mllm` (never `asr`, `llm` or `tts`).
`mllm` = `vendor` (`gemini`, or `gemini_duplex` for Duplex 1), `model`, `credential` (`byok` with the Google key), `params`. `params` = `voice` (`Puck`), `transcribe_agent`, `transcribe_user` (and `thinking_level` when selected). Duplex 1 sends `url` (the Interactions endpoint), only `thinking_level` in `params`, and `pipeline.turn_detection.type: server_vad`. The persona is `agent.instructions` and `agent.greeting`.
`transport` = `type: rtc`, `channel`, `uid`, `subscribe_uids`, `token`, `audio_scenario: chorus`. `lifecycle` = `max_duration_ms: 3600000`.

v3 always delivers transcripts, agent state, metrics and errors over RTM, so the v2 `advanced_features` (`enable_rtm`, `enable_mllm`) and `parameters` (`data_channel`, `enable_metrics`, `enable_error_message`, `audio_scenario`) blocks are gone. `server/wire_test.go` runs the real SDK against a local Platform API stub and asserts the path, header and body.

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
fallback calls `client.Sessions.Stop` by session ID, which works for every model; 404 and 409 `TaskNotRunning` count as already stopped.
Verify the request shape with `go test ./...` from `server/`. With credentials,
`LIVE_GEMINI_CHECK=1 go test -run TestLiveGemini -v` starts an agent,
checks `running`, and stops it.
