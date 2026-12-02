# agora-gemini-4-live-translate-go: Gemini 4 Live Translate

Speak and hear it translated. This quickstart pairs a Next.js voice client with a Go Gin backend built on the [Agora Go Agent SDK](https://github.com/AgoraIO/agora-agents-go) (`github.com/AgoraIO/agora-agents-go/v2` v2.16.0). It runs one model, `gemini-4-live-translate`: you speak in any language, and the agent speaks the translation back in the target language you picked. The transcript panel shows your speech as **Source** and the agent's speech as **Translation**.

One `vendors.NewGeminiLive` provider handles audio in and audio out end to end. There is no separate STT, LLM, or TTS stage.

Looking for a voice assistant you can talk to instead? See the conversational quickstart, [agora-gemini-4-live-go](https://github.com/AgoraIO-Community/agora-gemini-4-live-go).

The SDK routes `gemini-4-live-translate` to the correct Agora endpoint and adds the required `agora-feature: gemini` header from the model name, so this recipe sets neither.

## Parameters

`POST /api/startAgent` (Next rewrites it to Gin `POST /startAgent`):

| Field | Type | Default | Notes |
| ----- | ---- | ------- | ----- |
| `channelName`, `rtcUid`, `userUid` | string, int, int | required | From `GET /api/get_config`. |
| `translateTo` | string | `es` | Target language. Must be one of `es fr ja pt zh ko hi ar de pt-BR pt-PT zh-CN zh-Hans cmn`. Sent as `mllm.params.translate_to`. |
| `echoTargetLanguage` | bool | `false` | When `true`, the agent also speaks input that is already in the target language. Sent as `mllm.params.echo_target_language`. |
| `model` | string | `gemini-4-live-translate` | Optional. Any other value returns 400. |
| `thinkingLevel` | — | — | Not supported. Any non-null value returns 400. |

The server returns 400 for an unknown `model`, any `thinkingLevel`, or a `translateTo` outside the allow-list. Region codes such as `es-ES`, `en-US`, `ja-JP`, `de-DE`, `ko-KR`, `es-MX`, and `spa` would close the session mid-stream with an opaque Gemini 1007, so the server rejects them up front.

No system prompt, greeting, or thinking level is sent. The translate model never speaks a greeting and ignores a prompt; the agent stays silent until you talk.

### What goes on the wire

The SDK builds the model like the GA Gemini 3.8 model: voice `Puck`, the default Gemini URL, `advanced_features.enable_mllm`, and `parameters.audio_scenario: "default"`. It never sends `mllm.enable`, which would stop the RTM latency metrics. It sends the Google key as `mllm.api_key`. The recipe adds:

- RTM (`advanced_features.enable_rtm`, `parameters.data_channel: "rtm"`).
- `parameters.enable_metrics` and `enable_error_message` for the latency and error panels.
- `transcribe_agent` and `transcribe_user` for the transcript panel.
- `translate_to` and `echo_target_language`.

The request never includes `asr`, `llm`, or `tts`. All of this lives in `buildMllm` in `server/agent.go`.

## Prerequisites

- Go 1.23+, Node.js 22+, and [pnpm](https://pnpm.io/).
- An Agora account with a project that has an App ID and App Certificate ([Agora Console](https://console.agora.io/)).
- A Google API key with access to the Gemini Live API.

## Environment variables

Copy the example files and fill in the placeholders. `make setup` copies `server/.env.example` to `server/.env.local` for you.

| Variable | File | Required | Description |
| -------- | ---- | -------- | ----------- |
| `AGORA_APP_ID` | `server/.env.local` | yes | Agora App ID. |
| `AGORA_APP_CERTIFICATE` | `server/.env.local` | yes | Agora App Certificate. Server-side only. |
| `GOOGLE_API_KEY` | `server/.env.local` | yes | Google API key for Gemini. Server-side only. |
| `PORT` | `server/.env.local` | no | Go backend port. Defaults to `8000`. |
| `AGENT_BACKEND_URL` | `client/.env.local` | yes for the web client | URL of the Go backend. `make dev` sets it to `http://localhost:8000` for you; see `client/.env.local.example`. |

## Run locally

From this folder:

```bash
git clone https://github.com/AgoraIO-Community/agora-gemini-4-live-translate-go.git
cd agora-gemini-4-live-translate-go
make setup
# Edit server/.env.local and fill in AGORA_APP_ID, AGORA_APP_CERTIFICATE, GOOGLE_API_KEY
make dev
```

Gin listens on `http://localhost:8000`. Next.js picks a free frontend port, so open the Local URL it prints. Pick a target language, optionally turn on echo, click **Start Translating**, and speak. The browser calls the Next `/api/*` paths, which rewrite to Gin.

## Verify

```bash
cd server && go vet ./... && go test ./...
cd ..
make verify          # doctor + client API contract + Next build
make verify-local-go # Next rewrite -> fake Go server smoke test
```

With valid credentials, `cd server && LIVE_GEMINI_CHECK=1 go test -run TestLiveGeminiTranslate -v` starts a real session, confirms it is `RUNNING`, and stops it.

## Deploy

Deploy `client/` and `server/` separately. In the Next.js deployment, set `AGENT_BACKEND_URL` to the public Go backend URL. Keep `AGORA_APP_CERTIFICATE` and `GOOGLE_API_KEY` on the server. A `Dockerfile` for the Go backend is included at the repo root.

See [ARCHITECTURE.md](./ARCHITECTURE.md), [AGENTS.md](./AGENTS.md), and the [recipe contract](./docs/ai/RECIPE.md) for the request flow and extension points. Licensed under [MIT](./LICENSE).
