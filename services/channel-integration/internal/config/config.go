// Package config loads the channel integration runtime configuration.
package config

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
)

const maxConfigBytes = 64 << 10
const defaultTemplateLanguage = "en_US"
const defaultOperatorAccountID = "default-operator-account"
const legacyOperatorAccountID = "zonited-solutions"

var graphVersionPattern = regexp.MustCompile(`^v[0-9]+(?:\.[0-9]+)?$`)
var channelIDPattern = regexp.MustCompile(`^[a-z][a-z0-9.-]{1,62}$`)

type ChannelConfig struct {
	VerifyToken                string
	AppSecret                  string
	ChannelID                  string
	Audience                   string
	PhoneNumberID              string
	GraphAccessToken           string
	GraphAPIVersion            string
	OperatorAccountID          string
	OTPTemplateName            string
	OTPTemplateLanguage        string
	OnboardingTemplateName     string
	OnboardingTemplateLanguage string
	OutreachKey                string
}

type WebhookCredential struct {
	VerifyToken string
	AppSecret   string
}

type Config struct {
	ListenAddress            string
	VerifyToken              string
	AppSecret                string
	IdentityURL              string
	IdentityKey              string
	MessagingURL             string
	OTPDeliveryKey           []byte
	OutreachKey              []byte
	Channels                 []ChannelConfig
	CustomerChannels         []ChannelConfig
	ProviderChannels         []ChannelConfig
	DefaultChannelID         string
	DefaultCustomerChannelID string
	DefaultProviderChannelID string
	WebhookCredentials       []WebhookCredential
	ProviderURL              string
	ProviderAuth             string
}

func Load(get func(string) string) (Config, error) {
	c := Config{ListenAddress: strings.TrimSpace(get("CAPP_LISTEN_ADDR"))}
	if c.ListenAddress == "" {
		c.ListenAddress = ":8080"
	}
	if _, _, err := net.SplitHostPort(c.ListenAddress); err != nil {
		return Config{}, errors.New("CAPP_LISTEN_ADDR must be a host:port address")
	}
	runtime, err := loadRuntimeConfig(strings.TrimSpace(get("CAPP_WHATSAPP_CONFIG_FILE")))
	if err != nil {
		return Config{}, err
	}
	c.IdentityURL = strings.TrimSpace(get("CAPP_APPLICATION_IDENTITY_URL"))
	c.IdentityKey = strings.TrimSpace(get("CAPP_APPLICATION_IDENTITY_KEY"))
	c.MessagingURL = strings.TrimSpace(get("CAPP_MESSAGING_URL"))
	c.ProviderURL = strings.TrimSpace(get("CAPP_PROVIDER_SERVICE_URL"))
	c.ProviderAuth = strings.TrimSpace(get("CAPP_PROVIDER_SERVICE_AUTH"))
	if c.ProviderURL != "" {
		parsed, parseErr := url.Parse(c.ProviderURL)
		if parseErr != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return Config{}, errors.New("CAPP_PROVIDER_SERVICE_URL must be an absolute HTTP(S) URL")
		}
	}
	if c.MessagingURL != "" {
		encodedKey := strings.TrimSpace(get("CAPP_OTP_DELIVERY_KEY"))
		decodedKey, decodeErr := base64.StdEncoding.DecodeString(encodedKey)
		if decodeErr != nil || len(decodedKey) != 32 {
			return Config{}, errors.New("CAPP_OTP_DELIVERY_KEY must be base64-encoded and 32 bytes")
		}
		c.OTPDeliveryKey = decodedKey
	}
	customerChannels, providerChannels, err := buildConfiguredChannels(runtime)
	if err != nil {
		return Config{}, err
	}
	channels := append(append([]ChannelConfig(nil), customerChannels...), providerChannels...)
	if len(channels) == 0 {
		return Config{}, errors.New("WhatsApp runtime configuration must contain at least one customer or provider channel")
	}
	c.Channels = channels
	c.CustomerChannels = customerChannels
	c.ProviderChannels = providerChannels
	seenChannelIDs := make(map[string]struct{}, len(channels))
	for _, channel := range channels {
		if _, exists := seenChannelIDs[channel.ChannelID]; exists {
			return Config{}, fmt.Errorf("WhatsApp runtime configuration contains duplicate channel_id %q", channel.ChannelID)
		}
		seenChannelIDs[channel.ChannelID] = struct{}{}
	}
	c.DefaultCustomerChannelID = configuredDefaultChannelID(runtime.CustomerWhatsApp, customerChannels)
	c.DefaultProviderChannelID = configuredDefaultChannelID(runtime.ProviderWhatsApp, providerChannels)
	if runtime.CustomerWhatsApp != nil && strings.TrimSpace(runtime.CustomerWhatsApp.DefaultChannelID) != "" && c.DefaultCustomerChannelID == "" {
		return Config{}, errors.New("customer_whatsapp.default_channel_id does not name a configured channel")
	}
	if runtime.ProviderWhatsApp != nil && strings.TrimSpace(runtime.ProviderWhatsApp.DefaultChannelID) != "" && c.DefaultProviderChannelID == "" {
		return Config{}, errors.New("provider_whatsapp.default_channel_id does not name a configured channel")
	}
	if c.DefaultCustomerChannelID == "" {
		c.DefaultChannelID = channels[0].ChannelID
	} else {
		c.DefaultChannelID = c.DefaultCustomerChannelID
	}
	for _, channel := range channels {
		credential := WebhookCredential{VerifyToken: channel.VerifyToken, AppSecret: channel.AppSecret}
		seen := false
		for _, existing := range c.WebhookCredentials {
			if existing == credential {
				seen = true
				break
			}
		}
		if !seen {
			c.WebhookCredentials = append(c.WebhookCredentials, credential)
		}
	}
	if len(c.WebhookCredentials) > 0 {
		c.VerifyToken = c.WebhookCredentials[0].VerifyToken
		c.AppSecret = c.WebhookCredentials[0].AppSecret
	}
	if c.IdentityURL != "" {
		if c.IdentityKey == "" {
			return Config{}, errors.New("CAPP_APPLICATION_IDENTITY_KEY is required when identity resolution is enabled")
		}
		decoded, err := base64.StdEncoding.DecodeString(c.IdentityKey)
		if err != nil || len(decoded) < 32 {
			return Config{}, errors.New("CAPP_APPLICATION_IDENTITY_KEY must be base64-encoded and at least 32 bytes")
		}
		if len(customerChannels) == 0 {
			return Config{}, errors.New("customer WhatsApp channels are required when identity resolution is enabled")
		}
		customerChannel := customerChannels[0]
		outreachKey, err := base64.StdEncoding.DecodeString(strings.TrimSpace(customerChannel.OutreachKey))
		if err != nil || len(outreachKey) != 32 {
			return Config{}, errors.New("outreach_key must be base64-encoded and 32 bytes when identity resolution is enabled")
		}
		c.OutreachKey = outreachKey
		for _, channel := range customerChannels {
			if channel.OutreachKey != customerChannel.OutreachKey {
				return Config{}, errors.New("all WhatsApp channels must use the same outreach_key")
			}
		}
	}
	if len(providerChannels) > 0 && (c.ProviderURL == "" || len(c.ProviderAuth) < 32) {
		return Config{}, errors.New("provider WhatsApp channels require CAPP_PROVIDER_SERVICE_URL and a protected CAPP_PROVIDER_SERVICE_AUTH")
	}
	if c.MessagingURL != "" && c.ProviderURL != "" && len(providerChannels) == 0 {
		return Config{}, errors.New("provider WhatsApp channels are required when provider OTP delivery is enabled")
	}
	if c.MessagingURL != "" {
		for _, channel := range channels {
			if channel.OTPTemplateName == "" || channel.OTPTemplateLanguage == "" {
				return Config{}, fmt.Errorf("WhatsApp OTP template name and language are required for channel %q when messaging is enabled", channel.ChannelID)
			}
		}
	}
	if c.IdentityURL != "" {
		for _, channel := range customerChannels {
			if channel.OnboardingTemplateName == "" || channel.OnboardingTemplateLanguage == "" {
				return Config{}, fmt.Errorf("WhatsApp onboarding template name and language are required for channel %q when identity resolution is enabled", channel.ChannelID)
			}
		}
	}
	if len(providerChannels) > 0 && c.DefaultProviderChannelID == "" {
		return Config{}, errors.New("provider WhatsApp configuration must select a default channel")
	}
	return c, nil
}

type runtimeConfig struct {
	// Channels is retained for existing appliances. New configurations should
	// use the explicit customer_whatsapp and provider_whatsapp sections. The two
	// sections intentionally allow the same phone_number_id for a temporary
	// migration, but they never inherit credentials or templates from each
	// other.
	Channels         []runtimeChannel     `json:"channels,omitempty"`
	CustomerWhatsApp *runtimeChannelGroup `json:"customer_whatsapp,omitempty"`
	ProviderWhatsApp *runtimeChannelGroup `json:"provider_whatsapp,omitempty"`
}

type runtimeChannelGroup struct {
	DefaultChannelID string           `json:"default_channel_id,omitempty"`
	Channels         []runtimeChannel `json:"channels"`
}

func buildConfiguredChannels(runtime runtimeConfig) ([]ChannelConfig, []ChannelConfig, error) {
	if len(runtime.Channels) > 0 && (runtime.CustomerWhatsApp != nil || runtime.ProviderWhatsApp != nil) {
		return nil, nil, errors.New("use either legacy channels or customer_whatsapp/provider_whatsapp sections, not both")
	}
	if runtime.CustomerWhatsApp == nil && runtime.ProviderWhatsApp == nil {
		channels, err := buildChannels(runtime.Channels, "")
		if err != nil {
			return nil, nil, err
		}
		var customer, provider []ChannelConfig
		for _, channel := range channels {
			if channel.Audience == "provider" {
				provider = append(provider, channel)
			} else {
				customer = append(customer, channel)
			}
		}
		return customer, provider, nil
	}
	var customer, provider []ChannelConfig
	var err error
	if runtime.CustomerWhatsApp != nil {
		customer, err = buildChannels(runtime.CustomerWhatsApp.Channels, "customer")
		if err != nil {
			return nil, nil, fmt.Errorf("customer_whatsapp: %w", err)
		}
	}
	if runtime.ProviderWhatsApp != nil {
		provider, err = buildChannels(runtime.ProviderWhatsApp.Channels, "provider")
		if err != nil {
			return nil, nil, fmt.Errorf("provider_whatsapp: %w", err)
		}
	}
	return customer, provider, nil
}

func configuredDefaultChannelID(group *runtimeChannelGroup, channels []ChannelConfig) string {
	if group != nil {
		if requested := strings.TrimSpace(group.DefaultChannelID); requested != "" {
			for _, channel := range channels {
				if channel.ChannelID == requested {
					return requested
				}
			}
			return ""
		}
	}
	if len(channels) > 0 {
		return channels[0].ChannelID
	}
	return ""
}

type runtimeChannel struct {
	VerifyToken       string `json:"verify_token"`
	AppSecret         string `json:"app_secret"`
	ChannelID         string `json:"channel_id"`
	Audience          string `json:"audience"`
	PhoneNumberID     string `json:"phone_number_id"`
	GraphAccessToken  string `json:"graph_access_token"`
	GraphAPIVersion   string `json:"graph_api_version"`
	OperatorAccountID string `json:"operator_account_id"`
	// TenantID is accepted only as a compatibility alias for protected runtime
	// descriptors created before the operator-account terminology was adopted.
	// It is never exposed as runtime state; those descriptors use the default
	// operator account below.
	TenantID                   string `json:"tenant_id"`
	TemplateLanguage           string `json:"template_language"`
	OTPTemplateName            string `json:"otp_template_name"`
	OTPTemplateLanguage        string `json:"otp_template_language"`
	OutreachKey                string `json:"outreach_key"`
	OnboardingTemplateName     string `json:"onboarding_template_name"`
	OnboardingTemplateLanguage string `json:"onboarding_template_language"`
}

func buildChannels(rawChannels []runtimeChannel, expectedAudience string) ([]ChannelConfig, error) {
	if len(rawChannels) == 0 {
		return nil, errors.New("channels must contain at least one WhatsApp channel")
	}
	channels := make([]ChannelConfig, 0, len(rawChannels))
	seenIDs := make(map[string]struct{}, len(rawChannels))
	seenPhoneNumbers := make(map[string]struct{}, len(rawChannels))
	for index, raw := range rawChannels {
		verifyToken := strings.TrimSpace(raw.VerifyToken)
		appSecret := strings.TrimSpace(raw.AppSecret)
		channelID := strings.TrimSpace(raw.ChannelID)
		audience := strings.TrimSpace(raw.Audience)
		if audience == "" {
			if expectedAudience != "" {
				audience = expectedAudience
			} else {
				audience = "customer"
			}
		}
		if expectedAudience != "" && audience != expectedAudience {
			return nil, fmt.Errorf("channels[%d].audience must be %s in this section", index, expectedAudience)
		}
		phoneNumberID := strings.TrimSpace(raw.PhoneNumberID)
		accessToken := strings.TrimSpace(raw.GraphAccessToken)
		graphAPIVersion := strings.TrimSpace(raw.GraphAPIVersion)
		operatorAccountID := strings.TrimSpace(raw.OperatorAccountID)
		if operatorAccountID == "" && strings.TrimSpace(raw.TenantID) != "" {
			operatorAccountID = defaultOperatorAccountID
		}
		if operatorAccountID == "" || operatorAccountID == legacyOperatorAccountID {
			operatorAccountID = defaultOperatorAccountID
		}
		if verifyToken == "" || appSecret == "" || accessToken == "" {
			return nil, fmt.Errorf("channels[%d] requires verify_token, app_secret, and graph_access_token", index)
		}
		if !channelIDPattern.MatchString(channelID) {
			return nil, fmt.Errorf("channels[%d].channel_id is invalid", index)
		}
		if audience != "customer" && audience != "provider" {
			return nil, fmt.Errorf("channels[%d].audience must be customer or provider", index)
		}
		if phoneNumberID == "" || !digitsOnly(phoneNumberID) {
			return nil, fmt.Errorf("channels[%d].phone_number_id must contain only digits", index)
		}
		if !graphVersionPattern.MatchString(graphAPIVersion) {
			return nil, fmt.Errorf("channels[%d].graph_api_version must look like v21.0", index)
		}
		if !channelIDPattern.MatchString(operatorAccountID) {
			return nil, fmt.Errorf("channels[%d].operator_account_id is invalid", index)
		}
		if _, exists := seenIDs[channelID]; exists {
			return nil, fmt.Errorf("channels contains duplicate channel_id %q", channelID)
		}
		if _, exists := seenPhoneNumbers[phoneNumberID]; exists {
			return nil, fmt.Errorf("channels contains duplicate phone_number_id %q", phoneNumberID)
		}
		seenIDs[channelID] = struct{}{}
		seenPhoneNumbers[phoneNumberID] = struct{}{}
		channels = append(channels, ChannelConfig{
			VerifyToken:                verifyToken,
			AppSecret:                  appSecret,
			ChannelID:                  channelID,
			Audience:                   audience,
			PhoneNumberID:              phoneNumberID,
			GraphAccessToken:           accessToken,
			GraphAPIVersion:            graphAPIVersion,
			OperatorAccountID:          operatorAccountID,
			OTPTemplateName:            strings.TrimSpace(raw.OTPTemplateName),
			OTPTemplateLanguage:        templateLanguage(raw.OTPTemplateLanguage, raw.TemplateLanguage),
			OnboardingTemplateName:     strings.TrimSpace(raw.OnboardingTemplateName),
			OnboardingTemplateLanguage: templateLanguage(raw.OnboardingTemplateLanguage, raw.TemplateLanguage),
			OutreachKey:                strings.TrimSpace(raw.OutreachKey),
		})
	}
	return channels, nil
}

func digitsOnly(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func loadRuntimeConfig(path string) (runtimeConfig, error) {
	if path == "" {
		return runtimeConfig{}, errors.New("CAPP_WHATSAPP_CONFIG_FILE is required")
	}
	file, err := os.Open(path)
	if err != nil {
		return runtimeConfig{}, errors.New("channel integration runtime configuration is unavailable")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxConfigBytes {
		return runtimeConfig{}, errors.New("channel integration runtime configuration is invalid")
	}
	decoder := json.NewDecoder(io.LimitReader(file, maxConfigBytes+1))
	decoder.DisallowUnknownFields()
	var config runtimeConfig
	if err := decoder.Decode(&config); err != nil {
		return runtimeConfig{}, errors.New("channel integration runtime configuration is invalid")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return runtimeConfig{}, errors.New("channel integration runtime configuration is invalid")
	}
	return config, nil
}

func templateLanguage(override, defaultLanguage string) string {
	if language := strings.TrimSpace(override); language != "" {
		return language
	}
	if language := strings.TrimSpace(defaultLanguage); language != "" {
		return language
	}
	return defaultTemplateLanguage
}
