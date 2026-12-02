# agora-gemini-4-live-translate-go: Gemini 4 Live Translate (EAP)

Speak and hear it translated. This quickstart pairs a Next.js voice client with a Go Gin backend and a preview build of the Agora Go Agent SDK. It runs one model, `gemini-4-live-translate`: you speak in any language, and the agent speaks the translation back in the target language you picked. The transcript panel shows your speech as **Source** and the agent's speech as **Translation**.

One `vendors.NewGeminiLive` provider handles audio in and audio out end to end. There is no separate STT, LLM, or TTS stage.

Looking for a voice assistant you can talk to instead? See the conversational quickstart, [agora-gemini-4-live-go](https://github.com/AgoraIO-Conversational-AI/agora-gemini-4-live-go).

> **EAP only.** `gemini-4-live-translate` is a Gemini Live early-access model. It is served only by the Agora EAP host, and requests must carry the `agora-feature: gemini` header. The SDK handles both: it picks the EAP host and adds the header from the model name, so this recipe sets neither. Access is account-gated, and the model, the EAP host, and this recipe may change or be withdrawn without notice.
>
> **Temporary SDK dependency.** EAP support is not in a published `agora-agents-go` release yet. `server/go.mod` has a `replace` directive that points at a local checkout of the `preview-gemini-eap` branch (`../../../agora-agents-go`). Remove it and pin a published version once the SDK ships.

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

The SDK builds the EAP model like the GA Gemini 3.8 model: voice `Puck`, the default Gemini URL, `advanced_features.enable_mllm`, and `parameters.audio_scenario: "default"`. It never sends `mllm.enable`, which would stop the RTM latency metrics. It sends the Google key as `mllm.api_key`. The recipe adds:

- RTM (`advanced_features.enable_rtm`, `parameters.data_channel: "rtm"`).
- `parameters.enable_metrics` and `enable_error_message` for the latency and error panels.
- `transcribe_agent` and `transcribe_user` for the transcript panel.
- `translate_to` and `echo_target_language`.

The request never includes `asr`, `llm`, or `tts`. All of this lives in `buildMllm` in `server/agent.go`.

## Requirements

- Go 1.23+, Node.js 22+, and pnpm.
- An Agora App ID and App Certificate (with EAP access), plus a Google API key.
- The SDK checkout at `../../../agora-agents-go`, relative to `server/`, on the `preview-gemini-eap` branch.

## Run locally

From this folder:

```bash
make setup
# Fill AGORA_APP_ID, AGORA_APP_CERTIFICATE, and GOOGLE_API_KEY in server/.env.local
# (or: agora project env write server/.env.local --with-secrets).
pnpm run dev:parallel
```

Gin listens on `http://localhost:8111`. Next.js picks a free frontend port, so open the Local URL it prints. Pick a target language, optionally turn on echo, click **Start Translating**, and speak. The browser calls the Next `/api/*` paths, which rewrite to Gin.

## Verify

```bash
cd server && go vet ./... && go test ./...
cd ..
pnpm run verify:web      # doctor + client API contract + Next build
pnpm run verify:local:go # Next rewrite -> fake Go server smoke test
```

With valid credentials and EAP access, `cd server && LIVE_GEMINI_CHECK=1 go test -run TestLiveGeminiEAP -v` starts a real session, confirms it is `RUNNING`, and stops it.

## Deploy

Deploy `client/` and `server/` separately. In the Next.js deployment, set `AGENT_BACKEND_URL` to the public Go backend URL. Keep `AGORA_APP_CERTIFICATE` and `GOOGLE_API_KEY` on the server. The `replace` directive in `server/go.mod` points at a local path, so vendor or publish the SDK before you build a container image.

See [ARCHITECTURE.md](./ARCHITECTURE.md), [AGENTS.md](./AGENTS.md), and the [recipe contract](./docs/ai/RECIPE.md) for the request flow and extension points. Licensed under [MIT](./LICENSE).
