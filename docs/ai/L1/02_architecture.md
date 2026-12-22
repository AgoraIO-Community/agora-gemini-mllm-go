# 02 Architecture

> Split frontend + backend in one repo: Next.js browser app proxies `/api/*` to a Go Gin service that drives the Agora Conversational AI managed agent.

## High-Level Topology

```
   Browser tab                       Next.js (client/)              Go (server/)
   ┌────────────────────┐    fetch  ┌──────────────────────┐ HTTP  ┌─────────────────────┐
   │ LandingPage.tsx    │──────────▶│ /api/get_config      │──────▶│ GET  /get_config    │
   │ ConversationCmp.tsx│           │ /api/startAgent      │──────▶│ POST /startAgent    │
   │ AgoraVoiceAI       │◀──────────│ /api/stopAgent       │──────▶│ POST /stopAgent     │
   │ agora-rtc-react    │  JSON     │ next.config.ts       │       │ Gin + CORS          │
   │ agora-rtm          │           │  rewrites()          │       │ Agent Server SDK    │
   └─────┬──────┬───────┘           └──────────────────────┘       └──────────┬──────────┘
         │      │ RTM data                                                    │ HTTPS
         │ RTC  │                                                             ▼
         ▼      ▼                                                  Agora Conversational AI
   Agora media + RTM cloud                                          (Gemini MLLM end-to-end voice)
```

## Voice Session Lifecycle

1. `LandingPage` calls `getConfig()` → `GET /api/get_config` → Gin returns `data: { app_id, token, uid, channel_name, agent_uid }`.
2. In parallel:
   - `startAgent(channel_name, Number(agent_uid), Number(uid), { model, thinkingLevel? })` → `POST /api/startAgent` → Gin validates the model (`models/gemini-live-duplex-1`, `models/gemini-live-1`, `gemini-4-live`, `models/gemini-3.8-live` or `models/gemini-3.8-live-extended-thinking`) and thinking level and starts the MLLM agent. The pre-call card has the model dropdown (default `models/gemini-live-duplex-1`) and shows the thinking level slider only for models that support it; `buildStartOptions` in `client/src/lib/models.ts` builds the request options and never adds a level for plain 3.8. The call header shows the model label.
   - `new AgoraRTM.RTM(appId, uid).login({ token })` → `subscribe(channel_name)`.
3. `ConversationComponent` mounts inside a dynamic `AgoraRTCProvider` (client held in `useRef` for StrictMode safety) and:
   - `useJoin` joins the RTC channel.
   - `AgoraVoiceAI.init({ rtcEngine, rtmEngine: rtmClient })` wires transcripts, state, metrics.
   - `subscribeMessage(channel_name)` opens the toolkit's RTM channel for events.
4. End: `stopAgent(agentId)` → `POST /api/stopAgent` → Gin stops the agent. `rtmClient.logout()` follows.
5. Renewal: on RTC `token-privilege-will-expire`, the client fetches `getConfig()` twice (once for RTC `client.uid`, once for the stored `agoraData.uid`) and renews RTC + RTM separately.

## How `/api/*` Reaches Gin

`client/next.config.ts`:

```ts
async rewrites() {
  const backendUrl = (process.env.AGENT_BACKEND_URL ?? '').trim();
  if (!backendUrl) return [];
  return [
    { source: '/api/get_config',   destination: `${backendUrl}/get_config` },
    { source: '/api/startAgent',   destination: `${backendUrl}/startAgent` },
    { source: '/api/stopAgent',    destination: `${backendUrl}/stopAgent` },
  ];
}
```

If `AGENT_BACKEND_URL` is unset/empty, **no rewrites register** — the client cannot reach the backend. `make dev` exports `AGENT_BACKEND_URL=http://localhost:8000` before starting Next.

`client/scripts/verify-api-contracts.ts` also asserts that **no `client/app/api/**/route.ts` files exist** — this client is rewrite-only.

## Go Backend Shape

`server/main.go`:

- `gin.Default()` with `cors.AllowAll`-style middleware.
- Routes: `GET /get_config`, `POST /startAgent`, `POST /stopAgent`.
- `loadEnvFiles` reads `.env.local` then `.env` from the current working directory.
- Handlers wrap responses as `gin.H{ "code": 0, "data": ..., "msg": "success" }`.

`server/agent.go`:

- `agentService` holds the `agentkit.AgoraClient` built with app ID / app certificate credentials; the default host is `https://agents.api.agora.io`.
- `generateConfig(channel, uid)` treats missing, zero, and negative UIDs as "generate a usable UID", then calls `agentkit.GenerateClientToken` with `ExpiresInHours(1)`.
- `start(...)` constructs `agentkit.NewAgent(...)` with `NewGeminiLive`, then `agent.CreateSession(...)` + `session.Start(ctx)`, which starts an ephemeral v3 session.
- `stop(agentId)` ends the session via the SDK. If the session is gone (restart), it stops by session ID with `client.Sessions.Stop`; 404 and 409 `TaskNotRunning` count as already stopped.

## Gemini MLLM Defaults

The browser sends the model picked in the pre-call UI (`models/gemini-live-duplex-1` preselected); the server also defaults to it and also accepts Gemini Live 1, Gemini 4 Live and the two Gemini 3.8 Live models. The `GeminiLive` provider (vendor `gemini`) handles speech input, reasoning,
and speech output; Gemini Live Duplex 1 uses the separate `GeminiLiveDuplex` provider (vendor `gemini_duplex`, Interactions URL, server VAD always, no `transcribe_*` flags). The SDK routes each model to the right endpoint (including the
`agora-feature` header) automatically; the recipe never sets these. Every supported model sends a greeting
(`agent.greeting`) and system prompt (`agent.instructions`), so the agent
speaks first, plus `thinking_level` when one is selected (not for plain `models/gemini-3.8-live`). v3 always delivers
transcripts (with `transcribe_agent`/`transcribe_user`), latency metrics and errors over RTM; the body has no `asr`, `llm`,
`tts`, tools, idle timeout or turn-detection keys. `lifecycle.max_duration_ms` is one hour.

## Why This Shape

- Backend in Go gives a tested production-style host for Agora's Conversational AI calls.
- Next.js rewrites hide backend placement from the browser — `/api/*` is the only URL the client knows.
- Single repo keeps client and backend changes reviewable together while preserving deploy separation.

## Related Deep Dives

- [Managed Agent Config](L2/managed_agent_config.md) — Full `agent.go` chain and tunable fields.
- [Session Lifecycle](L2/session_lifecycle.md) — Detailed client orchestration including renewal.
- [Verification Scripts](L2/verification_scripts.md) — How the contract harness asserts the proxy boundary.
