# Gemini MLLM Agent Config

Read this when changing the Go demo's translate options or session options.

`server/agent.go` reads only `AGORA_APP_ID`, `AGORA_APP_CERTIFICATE`, and
`GOOGLE_API_KEY` from `server/.env.local`. It constructs `NewAgoraClient` and an
`Agent` with one `vendors.NewGeminiLive` provider. The model is always
`gemini-4-live-translate`; `normalizeSelection` validates the optional `model`, rejects any
thinking level, and applies the `translateTo` default, and `buildMllm` builds the provider. The SDK builds the EAP model exactly like the GA Gemini 3.8 model (voice `Puck`, `https://` URL, `advanced_features.enable_mllm`, default `parameters.audio_scenario`) and picks the preview route from the model name alone. There is no separate STT, LLM, or TTS stage, and `asr`, `llm`, `tts` never appear in the body.

## Wire body

The EAP model sends the SDK's GA `models/gemini-3.8-live` body with only `params.model` changed; the SDK does no EAP-specific body shaping.

`properties` = `advanced_features {enable_mllm, enable_rtm}`, `agent_rtc_uid`, `channel`, `mllm`, `parameters {audio_scenario, data_channel, enable_error_message, enable_metrics}`, `remote_rtc_uids`, `token` (the Go SDK also adds top-level `appid`).
`mllm` = `vendor`, `url` (`https://generativelanguage.googleapis.com`), `api_key`, `params`. `params` = `model` (`gemini-4-live-translate`), `voice` (`Puck`), `transcribe_agent`, `transcribe_user`, `translate_to`, `echo_target_language`. There is no `greeting_message`, `instructions`, or `thinking_level`.

Kept extras and why: `enable_rtm` + `parameters.data_channel: "rtm"` and `transcribe_agent`/`transcribe_user` feed the client transcript panel, and `parameters.enable_metrics`/`enable_error_message` feed the latency and error panels (same as the original recipe). `advanced_features.enable_mllm` and `parameters.audio_scenario: "default"` are SDK GA defaults (omitting `mllm.url` returns 500). The SDK never sends `mllm.enable`: live A/B tests on production and the EAP host showed that with `mllm.enable` in the body, alone or next to `enable_mllm`, the agent sends no RTM `message.metrics`, so the latency panel stays empty. Not sent: `failure_message`, `language_codes`, `turn_detection`, `enable_tools`, `idle_timeout`, `enable_string_uid`. `server/preview_wire_test.go` asserts these exact key sets.

`gemini-4-live-translate` (Live Translate) sends `translate_to` (vendor allow-list, default `es`) and
`echo_target_language` (default false). The vendor drops instructions, tools, and
media_resolution while translating, so none are sent. A greeting is not sent either: live-tested on the preview host, the translate model never spoke it and translated the user's question instead of following a prompt. It
takes no thinking level, and the server returns 400 if one is sent. The SDK uses the preview endpoint and
`agora-feature: gemini` automatically; do not set URLs or headers.

RTM is enabled for transcripts. Session
options bind the agent UID and requester UID to one RTC channel with a
one-hour expiry and no idle timeout override. The service stores active sessions
for stop calls. When the session is gone (for example after a restart), it
falls back to a stateless stop by agent ID through the SDK's
`AgoraClient.PreviewRequestOptions`, because `AgoraClient.StopAgent` is
production-only.

Verify the request shape with `go test ./...` from `server/`. With credentials,
`LIVE_GEMINI_CHECK=1 go test -run TestLiveGeminiEAP -v` starts an agent,
checks `RUNNING`, and stops it.
