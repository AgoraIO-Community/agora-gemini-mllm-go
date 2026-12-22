# Agora Agent Service

Gin-based Agora Conversational AI backend using the official Go SDK: `github.com/AgoraIO/agora-agents-go/v3` (Conversational AI v3 platform, `https://agents.api.agora.io`).

## Quick Start

Recommended from the repo root.

Repo setup:

```bash
make setup
```

Agora credentials:

```bash
agora project env write server/.env.local
```

Run the app:

```bash
make dev
```

This assumes the Agora CLI is installed and logged in. The command uses the project selected in your Agora CLI context, which is usually your default account project.

`make setup` installs or refreshes both the Go backend dependencies and the frontend workspace dependencies. `make dev` runs the Gin backend and the Next.js frontend together, with the frontend proxying `/api/*` requests to the backend.

If you are not using the Agora CLI, create the env file manually and fill in your project values:

```bash
cp server/.env.example server/.env.local
```

Backend-only workflow from `server/`:

```bash
cp .env.example .env.local
go mod tidy
gofmt -w *.go cmd/fake-server/*.go
go test ./...
go build -o ./bin/agora-gemini-mllm-go .
go run .
```

Backend-only Agora CLI env write from `server/`:

```bash
agora project env write .env.local
```

Required env vars:

- `AGORA_APP_ID`
- `AGORA_APP_CERTIFICATE`
- `GOOGLE_API_KEY`

Example:

```bash
AGORA_APP_ID=your_agora_app_id
AGORA_APP_CERTIFICATE=your_agora_app_certificate
GOOGLE_API_KEY=your_google_api_key
```

Every supported model sends the Ada system prompt (`agent.instructions`) and greeting (`agent.greeting`) from `agentInstructions`/`agentGreeting` in `agent.go`, so the agent speaks first. The SDK builds every Gemini Live model with the same body, so the voice is the default (`Puck`); `models/gemini-live-duplex-1` uses the separate Gemini Live Duplex provider (vendor `gemini_duplex`) with no voice or transcribe flags. `model` is optional: `models/gemini-live-duplex-1` (Gemini Live Duplex 1, English only, the default), `models/gemini-live-1` (Gemini Live 1), `gemini-4-live`, `models/gemini-3.8-live` or `models/gemini-3.8-live-extended-thinking`. An optional `thinkingLevel` (`low`, `medium`, `high`, for every model except `models/gemini-3.8-live`) is passed to `GeminiLiveOptions.ThinkingLevel` and sent as `params.thinking_level` (omitted when unset); the SDK sends an ephemeral v3 session (`POST /v1/projects/{appid}/sessions/ephemeral`) with the persona on `agent` and the model on `agent.pipeline.mllm` (see `docs/ai/L1/L2/managed_agent_config.md`). The v3 SDK drops `thinking_level` for `models/gemini-3.8-live`, which is why the server rejects it. Any other model, an unknown `thinkingLevel`, or a `thinkingLevel` with `models/gemini-3.8-live` returns 400. The SDK adds `agora-feature: gemini` for the early access models (Duplex 1, Live 1, `gemini-4-live`) automatically.
To run alongside other demos, pass `PORT` to the backend process without
adding it to `.env.local`.

`.env.example` is only the reference template. The recommended setup flow is to let the Agora CLI write the real values into `.env.local`.

If you still need to authenticate with the CLI:

```bash
agora login
```

To select a specific existing project before writing env values, run this from the repo root:

```bash
agora project use <project-id-or-name>
agora project env write server/.env.local
```

To create a new project instead of using your default project:

```bash
agora project create my-first-voice-agent --feature rtc --feature convoai
agora project use my-first-voice-agent
agora project env write server/.env.local
```

## API Endpoints

- `GET /get_config`
- `POST /startAgent`
- `POST /stopAgent`

`/stopAgent` stops the in-memory session. After a restart it stops by session ID with `client.Sessions.Stop` (`sessions/{id}:stop`), which works for every model; 404 and 409 `TaskNotRunning` count as already stopped.

`/get_config` returns a one-hour combined RTC + RTM token. This demo uses the selected Gemini MLLM (end-to-end voice, no ASR/LLM/TTS chain).

Manual checks:

```bash
curl 'http://127.0.0.1:8000/get_config?uid=1234&channel=manual-check'
curl -X POST 'http://127.0.0.1:8000/startAgent' \
  -H 'Content-Type: application/json' \
  -d '{"channelName":"manual-check","rtcUid":9999,"userUid":1234}'
curl -X POST 'http://127.0.0.1:8000/stopAgent' \
  -H 'Content-Type: application/json' \
  -d '{"agentId":"fake-agent-9999"}'
```

## Verification

```bash
gofmt -w *.go cmd/fake-server/*.go
go test ./...
go build -o ./bin/agora-gemini-mllm-go .
make verify-backend
```

From the repo root, the real local smoke check is:

```bash
make doctor-local
make verify-local-go
```

## Repo Fit

- Local full-stack mode: Next rewrites proxy here through `AGENT_BACKEND_URL`
- Deployment mode: deploy this service separately and point the Next app's `AGENT_BACKEND_URL` at it
- This backend uses Gin plus the official Go Agent Server SDK, not a hand-written direct REST client
