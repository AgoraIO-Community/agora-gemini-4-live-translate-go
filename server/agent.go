package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	Agora "github.com/AgoraIO/agora-agents-go/v2"
	"github.com/AgoraIO/agora-agents-go/v2/agentkit"
	"github.com/AgoraIO/agora-agents-go/v2/agentkit/vendors"
	"github.com/AgoraIO/agora-agents-go/v2/core"
	"github.com/AgoraIO/agora-agents-go/v2/option"
)

type agentService struct {
	appID         string
	certificate   string
	googleAPIKey  string
	sessionClient *agentkit.AgoraClient
	stopClient    agentStopper

	mu       sync.Mutex
	sessions map[string]sessionStopper
}

type agentStopper interface {
	StopAgent(ctx context.Context, agentID string) error
}

// previewStopClient stops an agent by ID when its in-memory session is gone,
// for example after a server restart. AgoraClient.StopAgent is production-only,
// so the SDK's PreviewRequestOptions route this call to the same preview host
// and agora-feature gate that the session start used.
type previewStopClient struct {
	client *agentkit.AgoraClient
}

func (p *previewStopClient) StopAgent(ctx context.Context, agentID string) error {
	token, err := agentkit.GenerateConvoAIToken(agentkit.GenerateConvoAITokenOptions{
		AppID: p.client.AppID(), AppCertificate: p.client.AppCertificate(), ChannelName: "stop", UID: 0,
	})
	if err != nil {
		return err
	}
	opts := append([]option.RequestOption{option.WithToken(token)},
		p.client.PreviewRequestOptions(agentkit.PreviewFeatureGemini)...)
	err = p.client.Agents.Stop(ctx, &Agora.StopAgentsRequest{Appid: p.client.AppID(), AgentID: agentID}, opts...)
	var apiErr *core.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
		return nil
	}
	return err
}

type sessionStopper interface {
	Stop(ctx context.Context) error
}

type configData struct {
	AppID       string `json:"app_id"`
	Token       string `json:"token"`
	UID         string `json:"uid"`
	ChannelName string `json:"channel_name"`
	AgentUID    string `json:"agent_uid"`
}

type startAgentResult struct {
	AgentID     string `json:"agent_id"`
	ChannelName string `json:"channel_name"`
	Status      string `json:"status"`
}

func newAgentService() (*agentService, error) {
	appID := strings.TrimSpace(os.Getenv("AGORA_APP_ID"))
	certificate := strings.TrimSpace(os.Getenv("AGORA_APP_CERTIFICATE"))
	if appID == "" || certificate == "" {
		return nil, errors.New("AGORA_APP_ID and AGORA_APP_CERTIFICATE are required")
	}
	googleAPIKey := strings.TrimSpace(os.Getenv("GOOGLE_API_KEY"))
	if googleAPIKey == "" {
		return nil, errors.New("GOOGLE_API_KEY is required for gemini-4-live-translate")
	}

	// AgentSession detects the Gemini MLLM and pins its preview route and gate.
	agoraClient := agentkit.NewAgoraClient(agentkit.AgoraClientOptions{
		Area:           option.AreaUS,
		AppID:          appID,
		AppCertificate: certificate,
	})

	return &agentService{
		appID:         appID,
		certificate:   certificate,
		googleAPIKey:  googleAPIKey,
		sessionClient: agoraClient,
		stopClient:    &previewStopClient{client: agoraClient},
		sessions:      make(map[string]sessionStopper),
	}, nil
}

func (s *agentService) generateConfig(channel string, uid int) (*configData, error) {
	userUID := uid
	if userUID <= 0 {
		userUID = randomInt(1000, 9999999)
	}

	channelName := strings.TrimSpace(channel)
	if channelName == "" {
		channelName = generateChannelName()
	}

	agentUID := randomInt(10000000, 99999999)
	expiry, err := agentkit.ExpiresInHours(1)
	if err != nil {
		return nil, fmt.Errorf("resolve token expiry: %w", err)
	}

	token, err := agentkit.GenerateConvoAIToken(agentkit.GenerateConvoAITokenOptions{
		AppID:          s.appID,
		AppCertificate: s.certificate,
		ChannelName:    channelName,
		UID:            userUID,
		TokenExpire:    expiry,
	})
	if err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}

	return &configData{
		AppID:       s.appID,
		Token:       token,
		UID:         strconv.Itoa(userUID),
		ChannelName: channelName,
		AgentUID:    strconv.Itoa(agentUID),
	}, nil
}

// translateSelection is the browser's Live Translate options for one session.
type translateSelection struct {
	// Model is optional; when set it must be gemini-4-live-translate.
	Model string
	// ThinkingLevelSet reports that the request carried a thinkingLevel.
	// gemini-4-live-translate takes no thinking level, so the server rejects it.
	ThinkingLevelSet   bool
	TranslateTo        string
	EchoTargetLanguage *bool
}

const (
	// translateModel is the only model this recipe runs.
	translateModel        = vendors.GeminiLiveModel4LiveTranslate
	defaultTranslateTo    = "es"
	errInvalidModel       = "invalid model"
	errInvalidTranslateTo = "invalid translateTo for gemini-4-live-translate"
	errThinkingNotAllowed = "thinkingLevel is not supported by gemini-4-live-translate"
)

// translateToAllowList is the vendor allow-list for gemini-4-live-translate. The SDK does not
// validate it, and a rejected code closes the session mid-stream with an opaque
// 1007 (es-ES, en-US, ja-JP, de-DE, ko-KR, es-MX, and spa all fail), so the
// server rejects anything else up front.
var translateToAllowList = map[string]bool{
	"es": true, "fr": true, "ja": true, "pt": true, "zh": true, "ko": true, "hi": true,
	"ar": true, "de": true, "pt-BR": true, "pt-PT": true, "zh-CN": true, "zh-Hans": true, "cmn": true,
}

// normalizeSelection applies defaults and validates the translate options.
func normalizeSelection(selected translateSelection) (translateSelection, error) {
	selected.Model = strings.TrimSpace(selected.Model)
	selected.TranslateTo = strings.TrimSpace(selected.TranslateTo)
	if selected.Model == "" {
		selected.Model = translateModel
	}
	if selected.Model != translateModel {
		return selected, errors.New(errInvalidModel)
	}
	if selected.ThinkingLevelSet {
		return selected, errors.New(errThinkingNotAllowed)
	}
	if selected.TranslateTo == "" {
		selected.TranslateTo = defaultTranslateTo
	}
	if !translateToAllowList[selected.TranslateTo] {
		return selected, errors.New(errInvalidTranslateTo)
	}
	return selected, nil
}

// buildMllm builds the single Gemini Live Translate provider: speech in,
// translated speech out. The SDK builds the EAP model exactly like the GA
// Gemini 3.8 model (URL, Puck voice, advanced_features.enable_mllm, default
// audio_scenario) and picks the EAP host and the `agora-feature: gemini` header
// from the model name; do not set them here. The only translate params are
// TranslateTo (mllm.params.translate_to) and EchoTargetLanguage
// (mllm.params.echo_target_language). transcribe_agent and transcribe_user feed
// the client transcript panel: the user's speech is the source, the agent's
// speech is the translation.
//
// No system prompt, greeting, or thinking level is sent. Live-tested on the
// preview host: the translate model never speaks a greeting and ignores a
// prompt, and the SDK preview guide warns that a translating session can close
// with a Gemini 1007 on instructions, tools, or media_resolution.
func buildMllm(selected translateSelection, apiKey string) *vendors.GeminiLive {
	echo := selected.EchoTargetLanguage
	if echo == nil {
		echo = boolPtr(false)
	}
	return vendors.NewGeminiLive(vendors.GeminiLiveOptions{
		APIKey:             apiKey,
		Model:              translateModel,
		TranslateTo:        selected.TranslateTo,
		EchoTargetLanguage: echo,
		TranscribeAgent:    boolPtr(true),
		TranscribeUser:     boolPtr(true),
	})
}

func (s *agentService) start(channelName string, agentUID, userUID int, selections ...translateSelection) (*startAgentResult, error) {
	channelName = strings.TrimSpace(channelName)
	if channelName == "" {
		return nil, errors.New("channel_name is required and cannot be empty")
	}
	if agentUID <= 0 {
		return nil, errors.New("agent_uid is required and cannot be empty")
	}
	if userUID <= 0 {
		return nil, errors.New("user_uid is required and cannot be empty")
	}

	var requested translateSelection
	if len(selections) > 0 {
		requested = selections[0]
	}
	selected, err := normalizeSelection(requested)
	if err != nil {
		return nil, err
	}

	expiresIn, err := agentkit.ExpiresInHours(1)
	if err != nil {
		return nil, fmt.Errorf("resolve session expiry: %w", err)
	}

	// Same as the original recipe: RTM carries transcripts (Agora toolkit),
	// state, latency metrics, and errors to the client.
	enableRTM := true
	enableMetrics := true
	enableErrorMessage := true
	dataChannel := agentkit.ParametersDataChannel("rtm")

	agent := agentkit.NewAgent(s.sessionClient,
		agentkit.WithAdvancedFeatures(&agentkit.AdvancedFeatures{EnableRtm: &enableRTM}),
		agentkit.WithParameters(&agentkit.SessionParams{
			DataChannel:        &dataChannel,
			EnableErrorMessage: &enableErrorMessage,
			EnableMetrics:      &enableMetrics,
		}),
	).WithMllm(buildMllm(selected, s.googleAPIKey))

	session := agent.CreateSession(agentkit.CreateSessionOptions{
		Channel:    channelName,
		AgentUID:   strconv.Itoa(agentUID),
		RemoteUIDs: []string{strconv.Itoa(userUID)},
		ExpiresIn:  expiresIn,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	agentID, err := session.Start(ctx)
	if err != nil {
		return nil, fmt.Errorf("start agent: %w", err)
	}

	s.mu.Lock()
	s.sessions[agentID] = session
	s.mu.Unlock()

	return &startAgentResult{
		AgentID:     agentID,
		ChannelName: channelName,
		Status:      "started",
	}, nil
}

func (s *agentService) stop(agentID string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return errors.New("agent_id is required and cannot be empty")
	}

	s.mu.Lock()
	session, ok := s.sessions[agentID]
	if ok {
		delete(s.sessions, agentID)
	}
	s.mu.Unlock()

	if ok {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		if err := session.Stop(ctx); err == nil {
			return nil
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := s.stopClient.StopAgent(ctx, agentID); err != nil {
		return fmt.Errorf("stop agent: %w", err)
	}

	return nil
}

func generateChannelName() string {
	return fmt.Sprintf("ai-conversation-%d-%d", time.Now().Unix(), randomInt(1000, 9999))
}

func randomInt(minInclusive, maxInclusive int) int {
	if maxInclusive <= minInclusive {
		return minInclusive
	}
	return minInclusive + rand.Intn(maxInclusive-minInclusive+1)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func intPtr(value int) *int {
	return &value
}

func boolPtr(value bool) *bool {
	return &value
}

func float64Ptr(value float64) *float64 {
	return &value
}
