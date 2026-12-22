# agora-gemini-4-live-translate-go

Live speech-to-speech translation demo. A Next.js voice client talks to a Go Gin backend built on the [Agora Go Agent SDK](https://github.com/AgoraIO/agora-agents-go), and the agent speaks your words back in the target language using `gemini-4-live-translate`.

This recipe uses the Agora Conversational AI **v3** platform (`https://agents.api.agora.io`) through `github.com/AgoraIO/agora-agents-go/v3` v3.0.0. The early access Gemini models run as ephemeral sessions, and the SDK adds the `agora-feature: gemini` header for you. The v2 version of this recipe is on the [`v2` branch](https://github.com/AgoraIO-Community/agora-gemini-4-live-translate-go/tree/v2).

## Prerequisites

- Go 1.23+, Node.js 22+, and [pnpm](https://pnpm.io/).
- An Agora project with an App ID and App Certificate ([Agora Console](https://console.agora.io/)).
- A Google API key with access to the Gemini Live API.

## Environment variables

`make setup` copies `server/.env.example` to `server/.env.local`. Fill in the values there.

| Variable | File | Required | Description |
| -------- | ---- | -------- | ----------- |
| `AGORA_APP_ID` | `server/.env.local` | yes | Agora App ID. |
| `AGORA_APP_CERTIFICATE` | `server/.env.local` | yes | Agora App Certificate. Server-side only. |
| `GOOGLE_API_KEY` | `server/.env.local` | yes | Google API key for Gemini. Server-side only. |
| `PORT` | `server/.env.local` | no | Go backend port. Defaults to `8000`. |
| `AGENT_BACKEND_URL` | `client/.env.local` | no | Go backend URL. `make dev` sets `http://localhost:8000`. Set it only when you run the client alone (see `client/.env.local.example`). |

## Run locally

```bash
git clone https://github.com/AgoraIO-Community/agora-gemini-4-live-translate-go.git
cd agora-gemini-4-live-translate-go
make setup
# Edit server/.env.local with your credentials
make dev
```

Gin listens on `http://localhost:8000`. Next.js picks a free port, so open the Local URL it prints. Choose a target language, click Start Translating, and speak.

## Settings

| Setting | Default | Description |
| ------- | ------- | ----------- |
| `translate_to` | `es` | Language the agent speaks. |
| `echo_target_language` | `false` | Also speak input that is already in the target language. |

Supported language codes: `es`, `fr`, `ja`, `pt`, `zh`, `ko`, `hi`, `ar`, `de`, `pt-BR`, `pt-PT`, `zh-CN`, `zh-Hans`, `cmn`.

## How it works

- The browser calls `/api/*` on Next.js, which rewrites to the Go backend.
- The Go backend creates the RTC/RTM token and starts the agent with the Agora Go Agent SDK.
- A single Gemini Live provider handles audio in and audio out.

See [ARCHITECTURE.md](./ARCHITECTURE.md) for the request flow and [docs/ai/RECIPE.md](./docs/ai/RECIPE.md) for a step-by-step guide to adapting the app.

## Verify

```bash
cd server && go vet ./... && go test ./...
cd ..
make verify           # doctor, client API contract, Next build
make verify-local-go  # Next rewrite to a fake Go server
```

With valid credentials, `cd server && LIVE_GEMINI_CHECK=1 go test -run TestLiveGeminiTranslate -v` starts a real session, confirms it is running, and stops it.

## Deploy

Deploy `client/` and `server/` separately. Set `AGENT_BACKEND_URL` in the Next.js deployment to the public Go backend URL, and keep `AGORA_APP_CERTIFICATE` and `GOOGLE_API_KEY` on the server. A `Dockerfile` for the backend is in the repo root.

## License

[MIT](./LICENSE)
