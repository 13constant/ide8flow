package backend

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
)

type providerSpec struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	base string
}

// Clients choose a provider ID. Never accept a destination URL from a session.
var directProviders = []providerSpec{
	{"claude", "Claude", "https://api.anthropic.com/v1"},
	{"openai", "OpenAI", "https://api.openai.com/v1"},
	{"deepseek", "DeepSeek", "https://api.deepseek.com"},
	{"qwen", "Qwen", "https://dashscope-intl.aliyuncs.com/compatible-mode/v1"},
	{"gemini", "Gemini", "https://generativelanguage.googleapis.com/v1beta/openai"},
}

var directModelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_./:-]{0,191}$`)
var workspaceLabel = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,61}[a-z0-9]$`)
var directKey = regexp.MustCompile(`^[!-~]{12,}$`)

func directProvider(id string) (providerSpec, bool) {
	switch id {
	case "chatgpt":
		id = "openai"
	case "anthropic":
		id = "claude"
	}
	for _, p := range directProviders {
		if p.ID == id {
			return p, true
		}
	}
	return providerSpec{}, false
}

func (p providerSpec) endpoint() (string, error) {
	if p.ID != "qwen" {
		return p.base, nil
	}
	workspace, region := appSetting("QWEN_WORKSPACE"), appSetting("QWEN_REGION")
	if workspace == "" && region == "" {
		return p.base, nil
	}
	if !workspaceLabel.MatchString(workspace) {
		return "", errors.New("set IDE8FLOW_QWEN_WORKSPACE to a valid workspace ID")
	}
	switch region {
	case "":
		region = "ap-southeast-1"
	case "ap-southeast-1", "us-east-1", "cn-hongkong", "cn-beijing", "ap-northeast-1", "eu-central-1":
	default:
		return "", errors.New("invalid IDE8FLOW_QWEN_REGION")
	}
	return "https://" + workspace + "." + region + ".maas.aliyuncs.com/compatible-mode/v1", nil
}

func providerHTTP(transport http.RoundTripper) *http.Client {
	return &http.Client{Transport: transport, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
}

func (p providerSpec) generator(conn routerConnection, transport http.RoundTripper) (generator, error) {
	endpoint, err := p.endpoint()
	if err != nil {
		return generator{}, err
	}
	return generator{provider: p.ID, endpoint: endpoint, model: conn.model, key: conn.key, client: providerHTTP(transport)}, nil
}

func newGenerator() (generator, error) {
	id := strings.ToLower(strings.TrimSpace(appSetting("AI_PROVIDER")))
	url := strings.TrimRight(appSetting("AI_URL"), "/")
	key, model := strings.TrimSpace(appSetting("AI_KEY")), strings.TrimSpace(appSetting("AI_MODEL"))
	if id == "" || id == "custom" {
		return generator{endpoint: url, key: key, model: model, client: providerHTTP(nil)}, nil
	}
	p, ok := directProvider(id)
	if !ok {
		return generator{}, errors.New("unknown IDE8FLOW_AI_PROVIDER")
	}
	if url != "" {
		return generator{}, errors.New("unset IDE8FLOW_AI_URL when using a named IDE8FLOW_AI_PROVIDER")
	}
	conn, err := (routerConfiguration{provider: p.ID, Key: key, Model: model}).connection(routerConnection{})
	if err != nil {
		return generator{}, errors.New("set IDE8FLOW_AI_KEY and IDE8FLOW_AI_MODEL for the selected provider")
	}
	return p.generator(conn, nil)
}

func (g generator) providerName() string {
	if g.openRouter {
		return "OpenRouter"
	}
	if p, ok := directProvider(g.provider); ok {
		return p.Name
	}
	return "the configured provider"
}

func (g generator) authorize(req *http.Request) {
	if g.provider == "claude" {
		req.Header.Set("x-api-key", g.key)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else if g.key != "" {
		req.Header.Set("Authorization", "Bearer "+g.key)
	}
}

func (g generator) providerFailure(err error, fallback string) string {
	if g.openRouter {
		return routerFailure(err, fallback)
	}
	if g.provider == "" {
		return fallback
	}
	if errors.Is(err, errVisionRoute) {
		return "The provider could not accept the image reference. Choose a model with image input or remove the attachment."
	}
	return generationFailure(g.providerName(), err, fallback)
}
