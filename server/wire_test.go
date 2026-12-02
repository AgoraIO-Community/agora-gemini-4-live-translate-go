package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/AgoraIO/agora-agents-go/v2/agentkit"
	"github.com/AgoraIO/agora-agents-go/v2/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v2/option"
)

// Captures the start request this demo actually sends.
type wireRecorder struct {
	req  *http.Request
	body []byte
}

func (w *wireRecorder) Do(req *http.Request) (*http.Response, error) {
	var b []byte
	if req.Body != nil {
		b, _ = io.ReadAll(req.Body)
	}
	w.req, w.body = req, b
	return &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(`{"agent_id":"a1"}`)),
		Header:     make(http.Header),
	}, nil
}

type wireCapture struct {
	req    *http.Request
	top    map[string]interface{}
	props  map[string]interface{}
	mllm   map[string]interface{}
	params map[string]interface{}
}

// startWithRecorder starts a session against a recording transport. No network
// calls are made.
func startWithRecorder(t *testing.T, selection translateSelection) wireCapture {
	t.Helper()
	t.Setenv("AGORA_APP_ID", "0123456789abcdef0123456789abcdef")
	t.Setenv("AGORA_APP_CERTIFICATE", "0123456789abcdef0123456789abcdef")
	t.Setenv("GOOGLE_API_KEY", "FAKEKEY")
	svc, err := newAgentService()
	if err != nil {
		t.Fatal(err)
	}
	rec := &wireRecorder{}
	svc.sessionClient = agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		Area: option.AreaUS, AppID: "0123456789abcdef0123456789abcdef",
		AppCertificate: "0123456789abcdef0123456789abcdef", HTTPClient: rec,
	})
	if _, err := svc.start("ch", 123456, 100, selection); err != nil {
		t.Fatal(err)
	}
	if rec.req == nil {
		t.Fatal("no request captured")
	}
	var top map[string]interface{}
	if err := json.Unmarshal(rec.body, &top); err != nil {
		t.Fatal(err)
	}
	props, _ := top["properties"].(map[string]interface{})
	mllm, _ := props["mllm"].(map[string]interface{})
	params, _ := mllm["params"].(map[string]interface{})
	return wireCapture{req: rec.req, top: top, props: props, mllm: mllm, params: params}
}

func keysOf(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func assertKeys(t *testing.T, name string, m map[string]interface{}, want ...string) {
	t.Helper()
	sort.Strings(want)
	if got := keysOf(m); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s keys = %v, want %v", name, got, want)
	}
}

// assertExactKeys pins the whole /join body. The translate models send the GA Gemini
// MLLM body (advanced_features.enable_mllm, the SDK default
// parameters.audio_scenario), plus this
// recipe's RTM, transcribe flags, metrics/error flags (same as the original
// recipe), and the Live Translate params (translate_to, echo_target_language).
// No greeting_message, instructions, or thinking_level is ever sent.
// asr, llm, and tts must never appear for MLLM. mllm.enable must never appear
// either: with it in the body the agent sends no RTM message.metrics (TTFB),
// so the latency panel stays empty.
func assertExactKeys(t *testing.T, c wireCapture, mllmKeys []string, paramKeys ...string) {
	t.Helper()
	assertKeys(t, "properties", c.props,
		"advanced_features", "agent_rtc_uid", "channel", "mllm", "parameters", "remote_rtc_uids", "token")
	advancedFeatures := c.props["advanced_features"].(map[string]interface{})
	assertKeys(t, "advanced_features", advancedFeatures, "enable_mllm", "enable_rtm")
	if advancedFeatures["enable_mllm"] != true || advancedFeatures["enable_rtm"] != true {
		t.Fatalf("advanced_features = %v", advancedFeatures)
	}
	parameters := c.props["parameters"].(map[string]interface{})
	assertKeys(t, "parameters", parameters, "audio_scenario", "data_channel", "enable_error_message", "enable_metrics")
	if parameters["audio_scenario"] != "default" || parameters["data_channel"] != "rtm" {
		t.Fatalf("parameters = %v", parameters)
	}
	assertKeys(t, "mllm", c.mllm, mllmKeys...)
	assertKeys(t, "mllm.params", c.params, paramKeys...)
	for _, banned := range []string{"asr", "llm", "tts"} {
		if _, ok := c.props[banned]; ok {
			t.Fatalf("properties must not contain %s", banned)
		}
		if _, ok := c.top[banned]; ok {
			t.Fatalf("body must not contain %s", banned)
		}
	}
	if c.mllm["vendor"] != "gemini" {
		t.Fatalf("vendor = %v", c.mllm["vendor"])
	}
	if _, exists := c.mllm["enable"]; exists {
		t.Fatalf("mllm.enable = %v, want absent", c.mllm["enable"])
	}
}

func assertRouting(t *testing.T, c wireCapture) {
	t.Helper()
	if got := c.req.Header.Get(agentkit.PreviewFeatureHeader); got != agentkit.PreviewFeatureGemini {
		t.Fatalf("feature gate = %q", got)
	}
	if !strings.HasPrefix(c.req.URL.String(), agentkit.PreviewAPIBaseURL) {
		t.Fatalf("request did not use dedicated endpoint: %s", c.req.URL)
	}
	// The Gemini 4 Live models use the GA Gemini MLLM path defaults.
	if c.mllm["url"] != vendors.GeminiLiveURL {
		t.Fatalf("url = %v, want %s", c.mllm["url"], vendors.GeminiLiveURL)
	}
	if c.params["voice"] != "Puck" {
		t.Fatalf("voice = %v, want Puck", c.params["voice"])
	}
}

func TestTranslateModelWireShape(t *testing.T) {
	c := startWithRecorder(t, translateSelection{TranslateTo: "pt-BR"})
	assertRouting(t, c)
	if c.params["model"] != vendors.GeminiLiveModel4LiveTranslate {
		t.Fatalf("model = %v", c.params["model"])
	}
	if c.params["translate_to"] != "pt-BR" {
		t.Fatalf("translate_to = %v", c.params["translate_to"])
	}
	if c.params["echo_target_language"] != false {
		t.Fatalf("echo_target_language = %v, want false by default", c.params["echo_target_language"])
	}
	// No greeting, prompt, or thinking level is sent.
	assertExactKeys(t, c, []string{"api_key", "params", "url", "vendor"},
		"model", "voice", "translate_to", "echo_target_language", "transcribe_agent", "transcribe_user")
}

func TestTranslateModelIsTheDefault(t *testing.T) {
	c := startWithRecorder(t, translateSelection{})
	assertRouting(t, c)
	if c.params["model"] != translateModel {
		t.Fatalf("model = %v, want %s", c.params["model"], translateModel)
	}
	assertExactKeys(t, c, []string{"api_key", "params", "url", "vendor"},
		"model", "voice", "translate_to", "echo_target_language", "transcribe_agent", "transcribe_user")
}

func TestTranslateModelDefaultsAndEcho(t *testing.T) {
	c := startWithRecorder(t, translateSelection{EchoTargetLanguage: boolPtr(true)})
	if c.params["translate_to"] != defaultTranslateTo {
		t.Fatalf("translate_to = %v, want default %s", c.params["translate_to"], defaultTranslateTo)
	}
	if c.params["echo_target_language"] != true {
		t.Fatalf("echo_target_language = %v", c.params["echo_target_language"])
	}
}

func TestNormalizeSelectionAllowList(t *testing.T) {
	for code := range translateToAllowList {
		if _, err := normalizeSelection(translateSelection{TranslateTo: code}); err != nil {
			t.Fatalf("%s should be allowed: %v", code, err)
		}
	}
	for _, code := range []string{"es-ES", "en-US", "ja-JP", "de-DE", "ko-KR", "es-MX", "spa", "xx"} {
		if _, err := normalizeSelection(translateSelection{TranslateTo: code}); err == nil {
			t.Fatalf("%s should be rejected", code)
		}
	}
}

func TestNormalizeSelectionModelAndThinking(t *testing.T) {
	for _, model := range []string{"", " ", translateModel} {
		got, err := normalizeSelection(translateSelection{Model: model})
		if err != nil || got.Model != translateModel {
			t.Fatalf("model %q should resolve to %s, got %q / %v", model, translateModel, got.Model, err)
		}
	}
	for _, model := range []string{"gemini-4-live", "models/gemini-3.8-live", "GEMINI-4-LIVE-TRANSLATE"} {
		_, err := normalizeSelection(translateSelection{Model: model})
		if err == nil || err.Error() != errInvalidModel {
			t.Fatalf("model %q should be rejected, got %v", model, err)
		}
	}
	_, err := normalizeSelection(translateSelection{ThinkingLevelSet: true})
	if err == nil || err.Error() != errThinkingNotAllowed {
		t.Fatalf("a thinking level should be rejected, got %v", err)
	}
}

func TestTranslateModelMatchesSDK(t *testing.T) {
	if !vendors.IsGeminiLiveEAPModel(translateModel) {
		t.Fatalf("%s should be an SDK Gemini Live translate model", translateModel)
	}
}

func TestStatelessStopUsesDedicatedRoute(t *testing.T) {
	rec := &wireRecorder{}
	stopper := &previewStopClient{client: agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		Area: option.AreaUS, AppID: "0123456789abcdef0123456789abcdef",
		AppCertificate: "0123456789abcdef0123456789abcdef", HTTPClient: rec,
	})}
	if err := stopper.StopAgent(context.Background(), "agent-9"); err != nil {
		t.Fatal(err)
	}
	if rec.req == nil {
		t.Fatal("no request captured")
	}
	if got := rec.req.Header.Get(agentkit.PreviewFeatureHeader); got != agentkit.PreviewFeatureGemini {
		t.Fatalf("feature gate = %q", got)
	}
	if !strings.HasPrefix(rec.req.URL.String(), agentkit.PreviewAPIBaseURL+"/") || !strings.HasSuffix(rec.req.URL.Path, "/agents/agent-9/leave") {
		t.Fatalf("stop used %s, want dedicated leave endpoint", rec.req.URL)
	}
	if !strings.HasPrefix(rec.req.Header.Get("Authorization"), "agora token=") {
		t.Fatal("stop request is missing the ConvoAI token")
	}
}
