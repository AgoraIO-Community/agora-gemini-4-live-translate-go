package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/AgoraIO/agora-agents-go/v3/agentkit"
	"github.com/AgoraIO/agora-agents-go/v3/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v3/core"
)

const testAppID = "0123456789abcdef0123456789abcdef"

type recordedRequest struct {
	Method  string
	Path    string
	Feature string
	Body    map[string]interface{}
}

// platformStub is a local stand-in for the v3 Platform API. The SDK sends
// requests to it through AGORA_AGENTS_V3_BASE_URL, so the real path, headers
// and body are recorded. No network calls leave the machine.
type platformStub struct {
	mu       sync.Mutex
	requests []recordedRequest
}

func newPlatformStub(t *testing.T) *platformStub {
	t.Helper()
	stub := &platformStub{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := recordedRequest{Method: r.Method, Path: r.URL.Path, Feature: r.Header.Get(agentkit.PreviewFeatureHeader)}
		_ = json.NewDecoder(r.Body).Decode(&rec.Body)
		stub.mu.Lock()
		stub.requests = append(stub.requests, rec)
		stub.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, ":stop") {
			if strings.Contains(r.URL.Path, "/gone:") {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"reason":"TaskNotRunning"}`))
				return
			}
			_, _ = w.Write([]byte(`{"agent_session_id":"sess-1","status":"stopping","create_ts":1,"stop_ts":null,"failure":null}`))
			return
		}
		_, _ = w.Write([]byte(`{"agent_session_id":"sess-1","status":"STARTING","create_ts":1}`))
	}))
	t.Cleanup(server.Close)
	t.Setenv("AGORA_AGENTS_V3_BASE_URL", server.URL)
	return stub
}

func (p *platformStub) find(t *testing.T, method, suffix string) recordedRequest {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, req := range p.requests {
		if req.Method == method && strings.HasSuffix(req.Path, suffix) {
			return req
		}
	}
	t.Fatalf("no %s request ending in %q; got %+v", method, suffix, p.requests)
	return recordedRequest{}
}

type wireCapture struct {
	req      recordedRequest
	agent    map[string]interface{}
	pipeline map[string]interface{}
	mllm     map[string]interface{}
	params   map[string]interface{}
}

func newTestService(t *testing.T) *agentService {
	t.Helper()
	t.Setenv("AGORA_APP_ID", testAppID)
	t.Setenv("AGORA_APP_CERTIFICATE", testAppID)
	t.Setenv("GOOGLE_API_KEY", "FAKEKEY")
	svc, err := newAgentService()
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// startWithStub starts a session against the Platform API stub.
func startWithStub(t *testing.T, selection translateSelection) wireCapture {
	t.Helper()
	stub := newPlatformStub(t)
	svc := newTestService(t)
	result, err := svc.start("ch", 123456, 100, selection)
	if err != nil {
		t.Fatal(err)
	}
	if result.AgentID != "sess-1" {
		t.Fatalf("agent id = %q, want the v3 session ID", result.AgentID)
	}
	req := stub.find(t, http.MethodPost, "/sessions/ephemeral")
	agent, _ := req.Body["agent"].(map[string]interface{})
	pipeline, _ := agent["pipeline"].(map[string]interface{})
	mllm, _ := pipeline["mllm"].(map[string]interface{})
	params, _ := mllm["params"].(map[string]interface{})
	return wireCapture{req: req, agent: agent, pipeline: pipeline, mllm: mllm, params: params}
}

func assertWire(t *testing.T, c wireCapture) {
	t.Helper()
	wantPath := "/conversational-ai/v1/projects/" + testAppID + "/sessions/ephemeral"
	if c.req.Path != wantPath {
		t.Fatalf("path = %s, want %s", c.req.Path, wantPath)
	}
	// Early access: the SDK adds agora-feature: gemini.
	if c.req.Feature != agentkit.PreviewFeatureGemini {
		t.Fatalf("agora-feature = %q, want %q", c.req.Feature, agentkit.PreviewFeatureGemini)
	}
	if c.pipeline["mode"] != "realtime" {
		t.Fatalf("pipeline mode = %v, want realtime", c.pipeline["mode"])
	}
	for _, banned := range []string{"asr", "llm", "tts"} {
		if _, ok := c.pipeline[banned]; ok {
			t.Fatalf("pipeline must not contain %s", banned)
		}
	}
	if c.mllm["vendor"] != "gemini" || c.mllm["model"] != vendors.GeminiLiveModel4LiveTranslate {
		t.Fatalf("mllm = %v", c.mllm)
	}
	if !strings.Contains(mustJSON(t, c.mllm["credential"]), "FAKEKEY") {
		t.Fatalf("mllm credential is missing the Google key")
	}
	if c.params["voice"] != "Puck" || c.params["transcribe_agent"] != true || c.params["transcribe_user"] != true {
		t.Fatalf("params = %v", c.params)
	}
	// No greeting, prompt or thinking level: the translate model ignores a
	// prompt, never greets, and can close the session on extra config.
	for _, k := range []string{"instructions", "greeting"} {
		if _, ok := c.agent[k]; ok {
			t.Fatalf("agent must not send %s: %v", k, c.agent[k])
		}
	}
	if _, ok := c.params["thinking_level"]; ok {
		t.Fatalf("thinking_level must be absent")
	}
	body := mustJSON(t, c.req.Body)
	for _, gone := range []string{"enable_rtm", "data_channel", "enable_metrics", "enable_error_message", "enable_string_uid", "expires_in", "advanced_features", "greeting_message"} {
		if strings.Contains(body, gone) {
			t.Fatalf("v3 body must not contain %s: %s", gone, body)
		}
	}
	transport, _ := c.req.Body["transport"].(map[string]interface{})
	if transport["channel"] != "ch" || transport["uid"] != "123456" || transport["audio_scenario"] != "chorus" {
		t.Fatalf("transport = %v", transport)
	}
	lifecycle, _ := c.req.Body["lifecycle"].(map[string]interface{})
	if lifecycle["max_duration_ms"] != float64(3600000) {
		t.Fatalf("lifecycle = %v", lifecycle)
	}
}

func TestTranslateModelWireShape(t *testing.T) {
	c := startWithStub(t, translateSelection{TranslateTo: "pt-BR"})
	assertWire(t, c)
	if c.params["translate_to"] != "pt-BR" {
		t.Fatalf("translate_to = %v", c.params["translate_to"])
	}
	if c.params["echo_target_language"] != false {
		t.Fatalf("echo_target_language = %v, want false by default", c.params["echo_target_language"])
	}
}

func TestTranslateModelIsTheDefault(t *testing.T) {
	c := startWithStub(t, translateSelection{})
	assertWire(t, c)
	if c.params["translate_to"] != defaultTranslateTo {
		t.Fatalf("translate_to = %v, want default %s", c.params["translate_to"], defaultTranslateTo)
	}
}

func TestTranslateModelEcho(t *testing.T) {
	c := startWithStub(t, translateSelection{EchoTargetLanguage: boolPtr(true)})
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
	if !vendors.IsGeminiLivePreviewModel(translateModel) {
		t.Fatalf("%s should be an SDK early access Gemini Live model", translateModel)
	}
}

func TestStopUsesSessionStop(t *testing.T) {
	stub := newPlatformStub(t)
	svc := newTestService(t)
	if _, err := svc.start("ch", 123456, 100); err != nil {
		t.Fatal(err)
	}
	if err := svc.stop("sess-1"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	stub.find(t, http.MethodPost, "/projects/"+testAppID+"/sessions/sess-1:stop")
}

// After a restart the handle is gone; a session that already ended
// server-side (409 TaskNotRunning) still stops cleanly.
func TestStatelessStopTreatsFinishedSessionAsStopped(t *testing.T) {
	stub := newPlatformStub(t)
	svc := newTestService(t)
	if err := svc.stop("gone"); err != nil {
		t.Fatalf("stop of a finished session returned error: %v", err)
	}
	stub.find(t, http.MethodPost, "/sessions/gone:stop")
}

func TestSessionAlreadyStopped(t *testing.T) {
	apiError := func(status int, body string) error {
		return core.NewAPIError(status, http.Header{}, errors.New(body))
	}
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"not found", apiError(http.StatusNotFound, `{"reason":"TaskNotFound"}`), true},
		{"not running", apiError(http.StatusConflict, `{"reason":"TaskNotRunning"}`), true},
		{"stopping", apiError(http.StatusConflict, `{"reason":"TaskConflict"}`), true},
		{"other conflict", apiError(http.StatusConflict, `{"reason":"IdempotencyKeyConflict"}`), false},
		{"server error", apiError(http.StatusInternalServerError, `{"reason":"InternalError"}`), false},
		{"transport error", errors.New("connection reset"), false},
		{"nil", nil, false},
	}
	for _, tc := range cases {
		if got := sessionAlreadyStopped(tc.err); got != tc.want {
			t.Errorf("%s: sessionAlreadyStopped = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestStartRejectsValuesOverV3Limits(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.start(strings.Repeat("c", 65), 1, 2); err == nil || err.Error() != errChannelNameTooLong {
		t.Fatalf("expected %q, got %v", errChannelNameTooLong, err)
	}
	if _, err := svc.start("room", maxRTCUID+1, 2); err == nil || err.Error() != errAgentUIDTooLarge {
		t.Fatalf("expected %q, got %v", errAgentUIDTooLarge, err)
	}
	if _, err := svc.generateConfig("room", maxRTCUID+1); err == nil || err.Error() != errUIDTooLarge {
		t.Fatalf("expected %q, got %v", errUIDTooLarge, err)
	}
	if status, _ := toHTTPError(errors.New(errChannelNameTooLong)); status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
}

func mustJSON(t *testing.T, v interface{}) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(raw)
}
