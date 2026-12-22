# agora-gemini-mllm-go

A voice conversation demo built on Agora Conversational AI and Gemini Live Duplex 1 (`models/gemini-live-duplex-1`). It pairs a Next.js web client with a Go (Gin) backend that starts the agent through the [Agora Agent SDK for Go](https://github.com/AgoraIO/agora-agents-go).

This recipe uses the Agora Conversational AI **v3** platform (`https://agents.api.agora.io`) through `github.com/AgoraIO/agora-agents-go/v3` v3.0.0. The early access Gemini models run as ephemeral sessions, and the SDK adds the `agora-feature: gemini` header for you. The v2 version of this recipe is on the [`v2` branch](https://github.com/AgoraIO-Community/agora-gemini-mllm-go/tree/v2).

![Model dropdown and thinking-level slider](docs/images/quickstart.gif)

The Gemini 3.8 Live version is on the [gemini-live-3.8](https://github.com/AgoraIO-Community/agora-gemini-mllm-go/tree/gemini-live-3.8) branch.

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

`make setup` copies `server/.env.example` to `server/.env.local` and installs the Go and pnpm dependencies. Fill in the values:

| Variable | File | Required | Description |
| --- | --- | --- | --- |
| `AGORA_APP_ID` | `server/.env.local` | Yes | Agora App ID |
| `AGORA_APP_CERTIFICATE` | `server/.env.local` | Yes | Agora App Certificate |
| `GOOGLE_API_KEY` | `server/.env.local` | Yes | Google API key for Gemini Live |
| `AGENT_BACKEND_URL` | `client/.env.local` | No locally | Go backend URL that Next.js proxies `/api/*` to. `make dev` sets it to `http://localhost:8000`. |

The Go server listens on port `8000` by default; set `PORT` to change it. Keep the certificate and Google key on the server only.

## Run

```bash
make dev
```

This starts the Go backend on `http://localhost:8000` and the Next.js client. Open the local URL Next.js prints.

## How it works

- The browser calls `/api/*`, which Next.js rewrites to the Go backend.
- The backend generates the Agora token and starts the agent with a single Gemini Live provider.
- The agent greets you first and answers in short spoken replies.
- The client shows a live transcript, latency metrics, connection status and a microphone picker.

## Models

The pre-call screen has a model dropdown with five options:

| Model | Model ID | SDK class | Thinking level | Notes |
|---|---|---|---|---|
| **Gemini Live Duplex 1** (default) | `models/gemini-live-duplex-1` | `vendors.NewGeminiLiveDuplex` | Optional | Full-duplex. English (en-US) only, server VAD only, no conversation history or text input, prebuilt voices only. |
| Gemini Live 1 | `models/gemini-live-1` | `vendors.NewGeminiLive` | Optional | |
| Gemini 4 Live | `gemini-4-live` | `vendors.NewGeminiLive` | Optional | |
| Gemini 3.8 Live | `models/gemini-3.8-live` | `vendors.NewGeminiLive` | Not supported | A thinking level returns 400. |
| Gemini 3.8 Extended Thinking | `models/gemini-3.8-live-extended-thinking` | `vendors.NewGeminiLive` | Optional | |

Gemini Live Duplex 1 and Gemini Live 1 need `github.com/AgoraIO/agora-agents-go/v3` v3.0.0. The SDK also supports `gemini-4-live-translate` for speech translation; this demo is conversational and does not offer it.

Gemini Live Duplex 1 runs on its own provider (`gemini_duplex`): the server sends no voice, language, history or text input, and the SDK always uses server-side turn detection.

The thinking level step slider (Default, Low, Medium, High) shows for Gemini Live Duplex 1, Gemini Live 1, Gemini 4 Live and Gemini 3.8 Extended Thinking. It is hidden for Gemini 3.8 Live, and switching to that model clears the level, because the server rejects a thinking level for it. When the level is Default, nothing is sent and the model uses its own default. The call screen shows the model that is running.

The client sends the choice as `model` (and `thinkingLevel` when set) in the `POST /api/startAgent` body. Any other model returns 400. The SDK routes each model for you.

The original standalone 3.8 version is on the [gemini-live-3.8](https://github.com/AgoraIO-Community/agora-gemini-mllm-go/tree/gemini-live-3.8) branch.

## Test

```bash
make test      # Go backend tests
make verify    # web contract checks and client build
make build     # build backend and client
```

With real credentials in `server/.env.local`, `cd server && LIVE_GEMINI_CHECK=1 go test -run TestLiveGemini -v` starts a real agent, confirms it is running, and stops it.

## Deploy

Deploy `client/` and `server/` separately. Set `AGENT_BACKEND_URL` in the Next.js deployment to the public Go backend URL. A `Dockerfile` for the backend is included.

See [ARCHITECTURE.md](./ARCHITECTURE.md), [AGENTS.md](./AGENTS.md) and [docs/ai/RECIPE.md](./docs/ai/RECIPE.md) for more detail. Licensed under [MIT](./LICENSE).
