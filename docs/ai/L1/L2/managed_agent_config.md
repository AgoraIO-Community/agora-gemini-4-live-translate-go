# Gemini MLLM Agent Config

Read this when changing the Go demo's translate options or session options.

`server/agent.go` reads only `AGORA_APP_ID`, `AGORA_APP_CERTIFICATE`, and
`GOOGLE_API_KEY` from `server/.env.local`. It constructs `NewAgoraClient` and an
`Agent` with one `vendors.NewGeminiLive` provider. The model is always
`gemini-4-live-translate`; `normalizeSelection` validates the optional `model`, rejects any
thinking level, and applies the `translateTo` default, and `buildMllm` builds the provider. The SDK builds the translate model exactly like the GA Gemini MLLM path (voice `Puck`) and picks the dedicated route from the model name alone. There is no separate STT, LLM, or TTS stage, and `asr`, `llm`, `tts` never appear in the body.

## Wire body

The SDK starts an ephemeral session: `POST /v1/projects/{appid}/sessions/ephemeral` on `https://agents.api.agora.io`, with `agora-feature: gemini` for the early access models.

Top level = `agent`, `transport`, `lifecycle`. `agent.pipeline` = `mode: realtime` and `mllm` (never `asr`, `llm` or `tts`).
`mllm` = `vendor` (`gemini`, or `gemini_duplex` for Duplex 1), `model`, `credential` (`byok` with the Google key), `params`. `params` = `voice` (`Puck`), `transcribe_agent`, `transcribe_user`, `translate_to`, `echo_target_language`. There is no `agent.instructions`, `agent.greeting` or `thinking_level`.
`transport` = `type: rtc`, `channel`, `uid`, `subscribe_uids`, `token`, `audio_scenario: chorus`. `lifecycle` = `max_duration_ms: 3600000`.

v3 always delivers transcripts, agent state, metrics and errors over RTM, so the v2 `advanced_features` (`enable_rtm`, `enable_mllm`) and `parameters` (`data_channel`, `enable_metrics`, `enable_error_message`, `audio_scenario`) blocks are gone. `server/wire_test.go` runs the real SDK against a local Platform API stub and asserts the path, header and body.

`gemini-4-live-translate` (Live Translate) sends `translate_to` (vendor allow-list, default `es`) and
`echo_target_language` (default false). The vendor drops instructions, tools, and
media_resolution while translating, so none are sent. A greeting is not sent either: the translate model never spoke it and translated the user's question instead of following a prompt. It
takes no thinking level, and the server returns 400 if one is sent. The SDK starts an ephemeral session with
`agora-feature: gemini` automatically; do not set URLs or headers.

RTM is enabled for transcripts. Session
options bind the agent UID and requester UID to one RTC channel with a
one-hour expiry and no idle timeout override. The service stores active sessions
for stop calls. When the session is gone (for example after a restart), it falls back to
`client.Sessions.Stop` by session ID; 404 and 409 `TaskNotRunning` count as already stopped.

Verify the request shape with `go test ./...` from `server/`. With credentials,
`LIVE_GEMINI_CHECK=1 go test -run TestLiveGeminiTranslate -v` starts an agent,
checks `running`, and stops it.
