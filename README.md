# agora-gemini-mllm-go

A quickstart for building a voice conversation with Gemini 4 Live on Agora Conversational AI: speak to an agent powered by `gemini-4-live`, with an optional thinking level.

> Looking for the Gemini 3.8 Live version? It's on the [gemini-live-3.8](https://github.com/AgoraIO-Community/agora-gemini-mllm-go/tree/gemini-live-3.8) branch.

This repo tracks the latest Gemini Live MLLM model. The repo name stays the same as newer Gemini models land here; `main` currently targets Gemini 4 Live (`gemini-4-live`).

A voice assistant demo built on Agora Conversational AI and Gemini 4 Live. A Next.js web client talks to a Go (Gin) backend that uses the [Agora Agent SDK for Go](https://github.com/AgoraIO/agora-agents-go) to start a managed agent. A single Gemini Live provider handles speech input, reasoning, and speech output end to end; there is no separate STT, LLM, or TTS stage.

## What the demo does

- Joins you to an Agora channel with an agent powered by `gemini-4-live` (the only model this quickstart accepts).
- The agent, Ada, greets you first and answers in one or two sentences.
- The pre-call screen has an optional thinking level (Default, Low, Medium, High). Default sends nothing and the model uses its own default.
- Shows a live transcript, latency metrics, connection status, and a microphone picker.

`POST /api/startAgent` accepts `model` (optional, only `gemini-4-live`) and an optional `thinkingLevel` (`low`, `medium`, or `high`). Any other value returns HTTP 400. The SDK handles endpoint routing for this model, so the demo code sets no URLs or special headers.

Looking for live speech translation? See the sibling quickstart [agora-gemini-4-live-translate-go](https://github.com/AgoraIO-Community/agora-gemini-4-live-translate-go).

## Prerequisites

- Go 1.23 or newer
- Node.js 22 or newer and pnpm 10
- An Agora project with an App ID and App Certificate ([Agora Console](https://console.agora.io))
- A Google API key with access to Gemini Live

## Setup

```bash
git clone https://github.com/AgoraIO-Community/agora-gemini-mllm-go.git
cd agora-gemini-mllm-go
make setup
```

`make setup` creates `server/.env.local` from `server/.env.example` and installs the Go and pnpm dependencies. Fill in the values:

| Variable | Where | Required | Description |
| --- | --- | --- | --- |
| `AGORA_APP_ID` | `server/.env.local` | Yes | Agora App ID |
| `AGORA_APP_CERTIFICATE` | `server/.env.local` | Yes | Agora App Certificate (server only) |
| `GOOGLE_API_KEY` | `server/.env.local` | Yes | Google API key for Gemini Live (server only) |
| `PORT` | environment | No | Go server port, default `8000` |
| `AGENT_BACKEND_URL` | `client/.env.local` | No locally | Backend URL the Next.js app proxies `/api/*` to; `make dev` sets it to `http://localhost:8000` |

Example files: [server/.env.example](./server/.env.example) and [client/.env.local.example](./client/.env.local.example). Never commit real values.

## Run

```bash
make dev
```

This starts the Go backend on `http://localhost:8000` and the Next.js client; open the local URL Next.js prints. The browser only calls `/api/*`, which Next.js rewrites to the Go backend.

## Verify

```bash
make test       # Go backend tests
make verify     # web contract checks and client build
make build      # build backend and client
```

With real credentials in `server/.env.local`, `cd server && LIVE_GEMINI_CHECK=1 go test -run TestLiveGemini -v` starts a real agent, confirms it is `RUNNING`, and stops it.

## Deploy

Deploy `client/` and `server/` separately. Set `AGENT_BACKEND_URL` in the Next.js deployment to the public Go backend URL, and keep `AGORA_APP_CERTIFICATE` and `GOOGLE_API_KEY` on the server. A `Dockerfile` for the Go backend is included.

## More

- [ARCHITECTURE.md](./ARCHITECTURE.md) and [AGENTS.md](./AGENTS.md) describe the request flow and extension points.
- [docs/ai/RECIPE.md](./docs/ai/RECIPE.md) is the recipe contract.

Licensed under [MIT](./LICENSE).
