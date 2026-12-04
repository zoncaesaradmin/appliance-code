package identityclient

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
var idPattern = regexp.MustCompile(`^[a-z][a-z0-9.-]{1,62}$`)

// Principal is the provider-neutral identity returned by application identity.
// It intentionally has no WhatsApp or other provider fields.
type Principal struct {
	ApplicationUserID string    `json:"application_user_id"`
	OperatorAccountID string    `json:"operator_account_id"`
	ChannelID         string    `json:"channel_id"`
	Audience          string    `json:"audience"`
	SubjectID         string    `json:"subject_id,omitempty"`
	SessionID         string    `json:"session_id,omitempty"`
	AuthMethod        string    `json:"auth_method"`
	ExpiresAt         time.Time `json:"expires_at"`
	Roles             []string  `json:"roles"`
	Permissions       []string  `json:"permissions"`
	ZoneScopes        []string  `json:"zone_scopes"`
	DiscoveryURL      string    `json:"discovery_url,omitempty"`
}

type InteractionInput struct {
	EventID   string
	Kind      string
	Text      string
	ActionID  string
	Latitude  *float64
	Longitude *float64
}

type Action struct {
	Kind    string   `json:"kind"`
	Text    string   `json:"text,omitempty"`
	Buttons []Button `json:"buttons,omitempty"`
	Rows    []Row    `json:"rows,omitempty"`
}

type Button struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type Row struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
}

type InteractionResult struct {
	UserState    string   `json:"user_state"`
	ContextState string   `json:"context_state"`
	Actions      []Action `json:"actions"`
}

type OutreachResult struct {
	Eligible  bool   `json:"eligible"`
	UserState string `json:"user_state"`
	Reason    string `json:"reason,omitempty"`
}

const CustomerAudience = "customer"

type Resolver interface {
	Resolve(context.Context, string, string) (Principal, error)
}

type Client struct {
	endpoint, interactionEndpoint, key, operatorAccountID, channelID string
	httpClient                                                       *http.Client
}

func New(endpoint, key, operatorAccountID, channelID string) (*Client, error) {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("application identity URL is invalid")
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil || len(decoded) < 32 {
		return nil, errors.New("application identity key is invalid")
	}
	if !idPattern.MatchString(operatorAccountID) || !idPattern.MatchString(channelID) {
		return nil, errors.New("application identity operator account or channel is invalid")
	}
	base := strings.TrimRight(parsed.String(), "/")
	return &Client{endpoint: base + "/internal/v1/application-principal/resolve", interactionEndpoint: base + "/internal/v1/channel/interactions", key: strings.TrimSpace(key), operatorAccountID: operatorAccountID, channelID: channelID, httpClient: &http.Client{Timeout: 10 * time.Second}}, nil
}

func (c *Client) Resolve(ctx context.Context, subjectID, phone string) (Principal, error) {
	if c == nil || strings.TrimSpace(subjectID) == "" || !phonePattern.MatchString(phone) {
		return Principal{}, errors.New("invalid application identity subject")
	}
	payload, err := json.Marshal(struct {
		OperatorAccountID string `json:"operator_account_id"`
		ChannelID         string `json:"channel_id"`
		SubjectID         string `json:"subject_id"`
		Phone             string `json:"phone"`
	}{c.operatorAccountID, c.channelID, subjectID, phone})
	if err != nil {
		return Principal{}, errors.New("encode application identity request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return Principal{}, errors.New("create application identity request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Application-Identity-Key", c.key)
	response, err := c.httpClient.Do(req)
	if err != nil {
		return Principal{}, errors.New("application identity request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return Principal{}, fmt.Errorf("application identity rejected subject: status %d", response.StatusCode)
	}
	var result struct {
		Principal    Principal `json:"principal"`
		DiscoveryURL string    `json:"discovery_url"`
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, 16<<10))
	if err := decoder.Decode(&result); err != nil || result.Principal.ApplicationUserID == "" {
		return Principal{}, errors.New("application identity response is invalid")
	}
	result.Principal.DiscoveryURL = result.DiscoveryURL
	return result.Principal, nil
}

func (c *Client) Interact(ctx context.Context, subjectID, phone string, input InteractionInput) (InteractionResult, error) {
	if c == nil || strings.TrimSpace(subjectID) == "" || !phonePattern.MatchString(phone) || strings.TrimSpace(input.Kind) == "" {
		return InteractionResult{}, errors.New("invalid channel interaction")
	}
	payload, err := json.Marshal(struct {
		OperatorAccountID string   `json:"operator_account_id"`
		ChannelID         string   `json:"channel_id"`
		SubjectID         string   `json:"subject_id"`
		Phone             string   `json:"phone"`
		EventID           string   `json:"event_id,omitempty"`
		Kind              string   `json:"kind"`
		Text              string   `json:"text,omitempty"`
		ActionID          string   `json:"action_id,omitempty"`
		Latitude          *float64 `json:"latitude,omitempty"`
		Longitude         *float64 `json:"longitude,omitempty"`
	}{c.operatorAccountID, c.channelID, subjectID, phone, input.EventID, input.Kind, input.Text, input.ActionID, input.Latitude, input.Longitude})
	if err != nil {
		return InteractionResult{}, errors.New("encode channel interaction request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.interactionEndpoint, bytes.NewReader(payload))
	if err != nil {
		return InteractionResult{}, errors.New("create channel interaction request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Application-Identity-Key", c.key)
	response, err := c.httpClient.Do(req)
	if err != nil {
		return InteractionResult{}, errors.New("channel interaction request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return InteractionResult{}, fmt.Errorf("channel interaction rejected: status %d", response.StatusCode)
	}
	var result InteractionResult
	if err := json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&result); err != nil {
		return InteractionResult{}, errors.New("channel interaction response is invalid")
	}
	return result, nil
}

func (c *Client) EnsureChannel(ctx context.Context, audience string, autoRegister, enabled bool) error {
	if c == nil || strings.TrimSpace(audience) == "" {
		return errors.New("invalid application identity channel registration")
	}
	payload, err := json.Marshal(struct {
		OperatorAccountID string `json:"operator_account_id"`
		ChannelID         string `json:"channel_id"`
		Audience          string `json:"audience"`
		AutoRegister      bool   `json:"auto_register"`
		Enabled           bool   `json:"enabled"`
	}{c.operatorAccountID, c.channelID, audience, autoRegister, enabled})
	if err != nil {
		return errors.New("encode application identity channel registration")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseEndpoint()+"/internal/v1/channel/registrations", bytes.NewReader(payload))
	if err != nil {
		return errors.New("create application identity channel registration request")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Application-Identity-Key", c.key)
	response, err := c.httpClient.Do(request)
	if err != nil {
		return errors.New("application identity channel registration request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("application identity channel registration rejected: status %d", response.StatusCode)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4<<10))
	return nil
}

func (c *Client) PrepareOnboarding(ctx context.Context, phone string, optInConfirmed bool) (OutreachResult, error) {
	if c == nil || !phonePattern.MatchString(phone) {
		return OutreachResult{}, errors.New("invalid channel outreach phone")
	}
	payload, err := json.Marshal(struct {
		OperatorAccountID string `json:"operator_account_id"`
		ChannelID         string `json:"channel_id"`
		Phone             string `json:"phone"`
		OptInConfirmed    bool   `json:"opt_in_confirmed"`
	}{c.operatorAccountID, c.channelID, phone, optInConfirmed})
	if err != nil {
		return OutreachResult{}, errors.New("encode channel outreach request")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseEndpoint()+"/internal/v1/channel/outreach/onboarding", bytes.NewReader(payload))
	if err != nil {
		return OutreachResult{}, errors.New("create channel outreach request")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Application-Identity-Key", c.key)
	response, err := c.httpClient.Do(request)
	if err != nil {
		return OutreachResult{}, errors.New("channel outreach request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return OutreachResult{}, fmt.Errorf("channel outreach rejected: status %d", response.StatusCode)
	}
	var result OutreachResult
	if err := json.NewDecoder(io.LimitReader(response.Body, 16<<10)).Decode(&result); err != nil {
		return OutreachResult{}, errors.New("channel outreach response is invalid")
	}
	return result, nil
}

func (c *Client) baseEndpoint() string {
	if c == nil {
		return ""
	}
	return strings.TrimSuffix(c.endpoint, "/internal/v1/application-principal/resolve")
}
