---
recipe_version: 0.1.0
recipe_slug: agora-gemini-4-live-translate-go
recipe_name: Agora Gemini 4 Live Translate (Go)
recipe_status: experimental
extension_points:
  - id: agent.pipeline
    name: gemini-4-live-translate translation (translate_to, echo_target_language)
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

# Recipe Contract

This repo is a base recipe for a Go-backed Agora Conversational AI live-translation quickstart (Gemini 4 Live Translate, EAP). It publishes the extension points that downstream recipes can customize while keeping the browser contract, secret boundary, and local verification flow stable.

## Recipe Role

- Role: `base` quickstart recipe.
- Target audience: developers bootstrapping a production-style Conversational AI app with a Go Gin backend and Next.js web client.
- Reuse model: keep this demo beside the local Go SDK checkout, configure three secrets, run, then customize the MLLM or UI.

## Recipe Scope

This base recipe provides a copyable split-process starter with:

- Go Gin token generation and managed agent lifecycle.
- Next.js browser UI with RTC audio, RTM events, transcript, metrics, and connection status.
- Rewrite-only `/api/*` browser facade that hides backend placement.
- One Gemini Live EAP MLLM handles voice end to end; there is no separate STT, LLM, or TTS stage.
- Contract and local smoke verification that do not require live Agora calls.

## Baseline Implementation Guidance

This Gemini demo is adapted from the Go-backed Agora quickstart. Use its source and progressive disclosure docs as the starting point for further customization.

Do not recreate Agora ConvoAI integration from memory. Provider schemas, SDK builder fields, token behavior, and RTM event details can drift. For a new baseline implementation, follow [L1/L2/from_scratch_bootstrap.md](L1/L2/from_scratch_bootstrap.md) while copying verified patterns from this repo.

## Extension Points

| ID | Surface | Files | Intended Changes |
| -- | ------- | ----- | ---------------- |
| `agent.pipeline` | Gemini Live Translate and session behavior | `server/agent.go`, `server/main.go`, `docs/ai/L1/L2/managed_agent_config.md` | Change `translateToAllowList`, `defaultTranslateTo`, or `buildMllm`, and keep the `/join` body to the SDK's GA Gemini 3.8 body (RTM, transcribe, metrics/error flags, and `translate_to`/`echo_target_language` are the only additions). No prompt, greeting, or thinking level. |
| `api.routes` | Backend and browser API contract | `server/main.go`, `client/next.config.ts`, `client/src/services/api.ts`, `client/scripts/verify-api-contracts.ts` | Add or change route handlers, rewrites, request bodies, response payloads, and contract checks together. |
| `ui.conversation` | Browser conversation experience | `client/src/components/`, `client/src/lib/conversation.ts`, `client/src/types/conversation.ts` | Customize pre-call UI, connection details, transcript rendering, metrics, visualizer, mic controls, or end-call behavior. |
| `verification.contracts` | Local confidence checks | `Makefile`, `package.json`, `client/scripts/`, `server/main_test.go`, `server/cmd/fake-server/main.go` | Extend checks when routes, request shapes, or local runtime assumptions change. |

## Invariants

| ID | Rule | Why It Matters |
| -- | ---- | -------------- |
| `api.browser-paths` | Browser code calls `/api/get_config`, `/api/startAgent`, and `/api/stopAgent`; it does not call `AGENT_BACKEND_URL` directly. | Keeps local and deployed browser code identical. |
| `routing.rewrite-only` | `client/next.config.ts` owns `/api/*` rewrites; `client/app/api/**/route.ts` must not be introduced unless the architecture intentionally changes. | Prevents route handlers from shadowing rewrites and splitting behavior. |
| `secrets.server-only` | `AGORA_APP_CERTIFICATE` stays in the Go server environment and never in `client/` or `NEXT_PUBLIC_*` variables. | Protects token signing credentials. |
| `uid.concrete-rtm` | Backend-generated UIDs must be non-zero before RTM login or renewal. | RTM tokens are tied to a concrete login subject; `0` is not valid for RTM. |
| `token.renewal-two-uids` | Renewal keeps separate RTC and RTM token requests when their UIDs can differ. | Prevents RTM renewal with a token minted for the wrong UID. |
| `agent.gemini-mllm` | Keep one `NewGeminiLive` provider and the Google key server-side. | Preserves the end-to-end voice flow; the SDK handles preview routing and the gate header, so the recipe never hand-rolls URLs or headers. |

## Stable Contracts

| Contract | Shape |
| -------- | ----- |
| Setup | `make setup` prepares env template, Go deps, and pnpm workspace deps. |
| Local dev | `make dev` starts Gin on `localhost:8000`; Next chooses an available frontend port and proxies through `AGENT_BACKEND_URL=http://localhost:8000`. |
| Required env | Go server requires `AGORA_APP_ID` and `AGORA_APP_CERTIFICATE`; required `GOOGLE_API_KEY`; pass `PORT` only at launch. |
| Rewrite env | Next requires `AGENT_BACKEND_URL` anywhere `/api/*` should resolve to the Go backend. |
| Config API | `GET /api/get_config?channel=&uid=` returns `{ code, msg, data: { app_id, token, uid, channel_name, agent_uid } }`. |
| Start API | `POST /api/startAgent` sends `{ channelName, rtcUid, userUid, model?, translateTo?, echoTargetLanguage? }` and returns `data.agent_id`. `model` must be `gemini-4-live-translate` if sent; any `thinkingLevel` returns 400; `translateTo` (default `es`) must be in the allow-list `es fr ja pt zh ko hi ar de pt-BR pt-PT zh-CN zh-Hans cmn` (400 otherwise); `echoTargetLanguage` defaults to `false`. |
| Stop API | `POST /api/stopAgent` sends `{ agentId }`; the client skips the request when the id is empty. |
| Verification | `make verify` is web-focused; `make verify-local` adds local Go-backed checks; `make verify-backend` runs Go tests. |

## Internal / Subject to Change

- Component composition inside `client/src/components/` can change as long as `LandingPage` still owns bootstrap and `ConversationComponent` still owns active RTC/RTM orchestration.
- Exact UI copy, Tailwind classes, logos, layout components, and visualizer presentation are not stable recipe contracts.
- The translate model ID and translate defaults are recipe defaults; update docs and tests when changing them.
- `server/agent.go` may be split into more files later, but the Go server remains the owner of Agora SDK calls and secret-backed token generation.
- Verification internals under `client/scripts/` may change, but route contracts and Make target names should remain stable for downstream recipes.

## EAP / Preview Caveats

- `gemini-4-live-translate` is early access, served only by the Agora EAP host (the SDK adds the `agora-feature: gemini` header), and may change or be withdrawn. Hence `recipe_status: experimental`.
- Temporary SDK dependency: `server/go.mod` has `replace github.com/AgoraIO/agora-agents-go/v2 => ../../../agora-agents-go` (the unpublished `preview-gemini-eap` branch). Remove it and pin a published release when the SDK ships EAP support.
- `gemini-4-live-translate`: `translate_to` is a vendor allow-list; invalid codes cause an opaque 1007 mid-stream. Instructions, tools, and media_resolution are dropped while translating, and a greeting is never spoken (live-tested), so none are sent; a thinking level is rejected with 400.
- The conversational counterpart is `agora-gemini-4-live-go`.

## Related Progressive Disclosure Docs

- `L1/01_setup.md` — setup, env, and command reference.
- `L1/02_architecture.md` — request flow and component topology.
- `L1/05_workflows.md` — common modification workflows.
- `L1/06_interfaces.md` — route, rewrite, env, and event contracts.
- `L1/L2/from_scratch_bootstrap.md` — implementation map for recreating the Go-backed quickstart recipe.
- `L1/L2/managed_agent_config.md` — full agent config detail.
- `L1/L2/session_lifecycle.md` — RTC/RTM/session orchestration.
- `L1/L2/verification_scripts.md` — verification harness behavior.
