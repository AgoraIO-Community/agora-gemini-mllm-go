---
recipe_version: 0.1.0
recipe_slug: agora-gemini-mllm-go
recipe_name: Agora Gemini Live (Go)
recipe_status: experimental
extension_points:
  - id: agent.prompt
    name: greeting and system prompt (all supported models)
  - id: agent.pipeline
    name: Gemini Live model (dropdown in the UI, default models/gemini-live-duplex-1, plus models/gemini-live-1, gemini-4-live and the two 3.8 models) and thinking level
  - id: api.routes
    name: Go backend routes exposed through Next rewrites
  - id: ui.conversation
    name: pre-call, conversation, transcript, metrics, and microphone UI
  - id: verification.contracts
    name: API, proxy, local Go, and backend verification harnesses
invariants:
  - id: api.browser-paths
    summary: browser code calls /api/* and never the Go backend URL directly
  - id: routing.rewrite-only
    summary: Next rewrites proxy /api/* to Go; no client/app/api route handlers exist
  - id: secrets.server-only
    summary: AGORA_APP_CERTIFICATE remains server-side
  - id: uid.concrete-rtm
    summary: RTM login and renewal use concrete non-zero UIDs
stable_contracts:
  - id: env.required
    summary: AGORA_APP_ID, AGORA_APP_CERTIFICATE, and GOOGLE_API_KEY are required by the Go server
  - id: api.config
    summary: GET /api/get_config returns app_id, token, uid, channel_name, and agent_uid
  - id: api.lifecycle
    summary: POST /api/startAgent starts a session; POST /api/stopAgent stops it by agentId
  - id: verification.make
    summary: root Make targets are the canonical setup, dev, build, test, and verification interface
---

# Build a Gemini Live voice agent with Go

## Goal

Build a browser voice conversation with an Agora Conversational AI agent powered by Gemini Live Duplex 1 (`models/gemini-live-duplex-1`) by default. A Go (Gin) server creates Agora tokens and starts the agent through the Agora Agent SDK for Go. A Next.js client joins the channel, plays the agent's voice, and shows a live transcript, latency metrics, connection status and a microphone picker. The agent greets the user first. The pre-call screen has a model dropdown (Gemini Live Duplex 1, Gemini Live 1, Gemini 4 Live, Gemini 3.8 Live and Gemini 3.8 Extended Thinking) and an optional thinking level (low, medium or high) for the models that support one.

The Gemini 3.8 Live version is on the [gemini-live-3.8](https://github.com/AgoraIO-Community/agora-gemini-mllm-go/tree/gemini-live-3.8) branch.

## Stack and prerequisites

- Go 1.23 or newer (`server/go.mod`)
- Node.js 22 or newer and pnpm 10 (`pnpm@10.23.0` is pinned in `package.json`)
- GNU Make
- Backend: Gin, with `github.com/AgoraIO/agora-agents-go/v3` v3.0.0
- Client: Next.js 16, React 19, TypeScript, Tailwind, `agora-rtc-sdk-ng`, `agora-rtm` and `agora-agent-client-toolkit` 2.10.0
- An Agora project with an App ID and App Certificate ([Agora Console](https://console.agora.io))
- A Google API key with access to Gemini Live

## Quick start

```bash
git clone https://github.com/AgoraIO-Community/agora-gemini-mllm-go.git
cd agora-gemini-mllm-go
make setup
```

`make setup` copies `server/.env.example` to `server/.env.local` and installs Go and pnpm dependencies. Edit `server/.env.local`:

| Variable | Required | Description |
| --- | --- | --- |
| `AGORA_APP_ID` | Yes | Agora App ID |
| `AGORA_APP_CERTIFICATE` | Yes | Agora App Certificate |
| `GOOGLE_API_KEY` | Yes | Google API key for Gemini Live |
| `PORT` | No | Go server port, default `8000`. Set it in the launch environment. |
| `AGENT_BACKEND_URL` | No locally | Go server URL that Next.js proxies `/api/*` to. `make dev` sets `http://localhost:8000`. Set it yourself when running the client any other way. |

Then check prerequisites and run:

```bash
make doctor-local
make dev
```

`make dev` starts the Go server on `http://localhost:8000` and the Next.js client. Open the URL Next.js prints (usually `http://localhost:3000`), allow microphone access, and start the conversation.

## Architecture

Key files:

- [server/agent.go](../../server/agent.go): token generation, model selection, agent persona, session start and stop
- [server/main.go](../../server/main.go): Gin routes and environment loading
- [client/next.config.ts](../../client/next.config.ts): `/api/*` rewrites to the Go server
- [client/src/services/api.ts](../../client/src/services/api.ts): browser API calls
- [client/src/components/LandingPage.tsx](../../client/src/components/LandingPage.tsx): pre-call screen and bootstrap
- [client/src/lib/models.ts](../../client/src/lib/models.ts): model catalog, `DEFAULT_MODEL`, thinking-level rules
- [client/src/components/ModelChoice.tsx](../../client/src/components/ModelChoice.tsx): pre-call model dropdown (via ModelSelect.tsx) and thinking level slider
- [client/src/components/ConversationComponent.tsx](../../client/src/components/ConversationComponent.tsx): RTC and RTM session, transcript, metrics

Flow:

1. The browser calls `GET /api/get_config`. Next.js rewrites it to the Go server, which returns an App ID, an RTC/RTM token, the user UID, a channel name and an agent UID.
2. The browser calls `POST /api/startAgent`. The Go server builds the agent with the SDK and starts it in that channel.
3. The browser joins the channel with Agora RTC and publishes microphone audio. It logs in to Agora RTM for transcripts, agent state, metrics and errors.
4. Agora connects the agent to Gemini Live. The agent speaks the greeting, then answers the user's speech.
5. On hang up the browser calls `POST /api/stopAgent` with the agent ID.

## How the agent is configured

`buildMllm` in [server/agent.go](../../server/agent.go) creates the single Gemini Live provider:

```go
opts := vendors.GeminiLiveOptions{
	APIKey:          apiKey,
	Model:           selected.Model,
	ThinkingLevel:   selected.ThinkingLevel,
	TranscribeAgent: boolPtr(true),
	TranscribeUser:  boolPtr(true),
}
return vendors.NewGeminiLive(opts)
```

`start` attaches it to an agent that carries the prompt and greeting, then starts an ephemeral v3 session. v3 always uses RTM for transcripts, state, metrics and errors, so there is nothing to enable:

```go
agent := agentkit.NewAgent(s.sessionClient,
	agentkit.WithInstructions(agentInstructions), // agent.instructions
	agentkit.WithGreeting(agentGreeting),         // agent.greeting
).WithMllm(buildMllm(selected, s.googleAPIKey))

maxDuration := 3600 // seconds
session := agent.CreateSession(agentkit.CreateSessionOptions{
	Channel:       channelName,
	AgentUID:      strconv.Itoa(agentUID),
	RemoteUIDs:    []string{strconv.Itoa(userUID)},
	MaxDuration:   &maxDuration,
	AudioScenario: "chorus", // transport.audio_scenario
})
sessionID, err := session.Start(ctx) // returned to the browser as agent_id
```

- Model: `models/gemini-live-duplex-1` (Gemini Live Duplex 1, English only) is the default. `models/gemini-live-1` (Gemini Live 1), `gemini-4-live`, `models/gemini-3.8-live` and `models/gemini-3.8-live-extended-thinking` are also accepted through the request's `model` field. Any other value returns 400 with the supported list. The v3 SDK starts an ephemeral session on `https://agents.api.agora.io` and adds `agora-feature: gemini` for the early access models (Duplex 1, Live 1, `gemini-4-live`).
- `ThinkingLevel`: `low`, `medium` or `high`, for every model except `models/gemini-3.8-live`. When empty the SDK omits it and Gemini uses its default. `models/gemini-3.8-live` rejects it with 400. The UI hides the slider for that model and clears the level.
- UI: the pre-call screen picks the model (Gemini Live Duplex 1 preselected, then Gemini Live 1, Gemini 4 Live, Gemini 3.8 Live and Gemini 3.8 Extended Thinking) and the call header shows the running model.
- Prompt: `agentInstructions` is sent as the system prompt for every model.
- Greeting: `agentGreeting` is what the agent says first.

API contract. The browser calls these through `/api/*`; the Go server serves them without the prefix.

| Endpoint | Request | Response |
| --- | --- | --- |
| `GET /get_config` | Query `channel` and `uid`, both optional. A missing channel gets a generated name. A `uid` of 0 or less gets a random UID. | `{ code, msg, data: { app_id, token, uid, channel_name, agent_uid } }` |
| `POST /startAgent` | JSON `{ channelName, rtcUid, userUid, model?, thinkingLevel? }`. `channelName`, `rtcUid` (the agent UID) and `userUid` are required. | `{ code, msg, data: { agent_id, channel_name, status } }` |
| `POST /stopAgent` | JSON `{ agentId }` | `{ code, msg }` |

`model` is one of `models/gemini-live-duplex-1` (default when omitted), `models/gemini-live-1`, `gemini-4-live`, `models/gemini-3.8-live` or `models/gemini-3.8-live-extended-thinking`. `thinkingLevel` is not allowed with `models/gemini-3.8-live`.

Errors return `{ detail }` with status 400 for validation failures, and 500 when the server was not configured.

## Customize

- Persona and greeting: edit `agentInstructions` and `agentGreeting` in [server/agent.go](../../server/agent.go). Update [server/wire_test.go](../../server/wire_test.go) if the expected text is asserted there.
- Default model: change `DEFAULT_MODEL` in [client/src/lib/models.ts](../../client/src/lib/models.ts) (the dropdown preselects it and the client sends it), and keep the `defaultModel` constant in [server/agent.go](../../server/agent.go) in step (it applies when a request omits `model`).
- Remove or add dropdown options: edit `MODEL_OPTIONS` in [client/src/lib/models.ts](../../client/src/lib/models.ts). Order there is the dropdown order, `hint` is the muted second line, and `supportsThinkingLevel` controls whether the thinking slider shows. To remove a model from the server too, edit `supportedModels` and the tests in [server/wire_test.go](../../server/wire_test.go). Update the checks in [verify-api-contracts.ts](../../client/scripts/verify-api-contracts.ts).
- Default thinking level: the browser sends `thinkingLevel` only when the user picks one and the model supports it. To default it, set a fallback in `normalizeSelection` in [server/agent.go](../../server/agent.go) and preselect it in [LandingPage.tsx](../../client/src/components/LandingPage.tsx).
- Voice and other model options: set them through `vendors.GeminiLiveOptions` in `buildMllm`. Check the field names in the SDK before adding them.
- Ports: set `PORT` for the Go server and change `AGENT_BACKEND_URL` to match. `make dev` and the `frontend` target hardcode `http://localhost:8000` in the [Makefile](../../Makefile) and [package.json](../../package.json).
- UI: edit the components in [client/src/components/](../../client/src/components/). The transcript, metrics and microphone picker are `QuickstartTranscriptPanel.tsx`, `QuickstartPipelineMetrics.tsx` and `MicrophoneSelector.tsx`.
- New routes: change [server/main.go](../../server/main.go), the rewrites in [client/next.config.ts](../../client/next.config.ts), [client/src/services/api.ts](../../client/src/services/api.ts) and [client/scripts/verify-api-contracts.ts](../../client/scripts/verify-api-contracts.ts) together.

## Verify

```bash
make test      # Go backend tests
make verify    # web API contract checks and client build
make build     # build the Go binary and the Next.js client
make verify-local   # adds local Go-to-Next smoke checks (needs server/.env.local)
```

Success means every command exits 0. In the running app, the agent greets you after you start the conversation, the transcript fills as you speak, and latency metrics appear.

With real credentials in `server/.env.local`, this starts a real agent, confirms it is running and stops it:

```bash
cd server && LIVE_GEMINI_CHECK=1 go test -run TestLiveGemini -v
```

## Gotchas

- Do not set the Gemini endpoint or headers by hand. The SDK adds the `agora-feature` header from the model name.
- After a server restart the in-memory session is gone. `/stopAgent` then stops by session ID with `client.Sessions.Stop`. A 404 or a 409 `TaskNotRunning` means the session is already stopped.
- The early access models (Gemini Live Duplex 1, Gemini Live 1, `gemini-4-live`) run only as ephemeral sessions; the SDK adds `agora-feature: gemini`. They cannot be saved as reusable agents.
- The v3 SDK silently drops `thinking_level` for `models/gemini-3.8-live` (it only sends it for the models that accept one), so the server rejects that combination with 400 instead.
- `GOOGLE_API_KEY` is required. The server logs a warning at startup and returns 500 from every endpoint until all three env vars are set.
- Keep `supportsThinkingLevel` in `MODEL_OPTIONS` in step with the server: if the client sent a thinking level for plain 3.8 the request would fail with 400. `buildStartOptions` drops it for models that do not support it.
- An unsupported `model` (including `gemini-4-live-translate`), a `thinkingLevel` other than `low`, `medium` or `high`, or any `thinkingLevel` with `models/gemini-3.8-live` returns 400. The SDK panics on other levels, so the server checks first.
- Keep `AGORA_APP_CERTIFICATE` and `GOOGLE_API_KEY` on the server. Never put them in `client/` or `NEXT_PUBLIC_*` variables.
- Without `AGENT_BACKEND_URL` the client registers no rewrites and every `/api/*` request returns 404. Do not add `client/app/api/**/route.ts` handlers; they would shadow the rewrites and `make verify` fails.
- RTM login and renewal need a concrete non-zero user UID. Token renewal makes two `get_config` calls, one for the RTC UID and one for the stored RTM UID.
- The Go server reads `.env.local` from its working directory. Run it from `server/`, as `make dev` does.
- Metrics come from RTM when `EnableMetrics` is set on the server. The panel shows the latest value per metric type and keeps the last 8 events.
- CORS is open to all origins for local use. Restrict it before exposing the Go server publicly.

## Related docs

- [L0 repo card](L0_repo_card.md)
- [Setup and commands](L1/01_setup.md)
- [Architecture](L1/02_architecture.md)
- [Code map](L1/03_code_map.md)
- [Workflows](L1/05_workflows.md)
- [Interfaces](L1/06_interfaces.md)
- [Gotchas](L1/07_gotchas.md)
- [Managed agent config](L1/L2/managed_agent_config.md)
- [Session lifecycle](L1/L2/session_lifecycle.md)
- [Verification scripts](L1/L2/verification_scripts.md)
- [Bootstrap from scratch](L1/L2/from_scratch_bootstrap.md)
