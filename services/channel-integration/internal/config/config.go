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

type Config struct {
	ListenAddress    string
	VerifyToken      string
	AppSecret        string
	IdentityURL      string
	IdentityKey      string
	MessagingURL     string
	OTPDeliveryKey   []byte
	OutreachKey      []byte
	Channels         []ChannelConfig
	DefaultChannelID string
	ProviderURL      string
	ProviderAuth     string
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
	channels, err := buildChannels(runtime)
	if err != nil {
		return Config{}, err
	}
	c.Channels = channels
	c.DefaultChannelID = channels[0].ChannelID
	c.VerifyToken = channels[0].VerifyToken
	c.AppSecret = channels[0].AppSecret
	for _, channel := range channels[1:] {
		if channel.VerifyToken != c.VerifyToken || channel.AppSecret != c.AppSecret {
			return Config{}, errors.New("all WhatsApp channels must use the same verify_token and app_secret")
		}
	}
	if c.IdentityURL != "" {
		if c.IdentityKey == "" {
			return Config{}, errors.New("CAPP_APPLICATION_IDENTITY_KEY is required when identity resolution is enabled")
		}
		decoded, err := base64.StdEncoding.DecodeString(c.IdentityKey)
		if err != nil || len(decoded) < 32 {
			return Config{}, errors.New("CAPP_APPLICATION_IDENTITY_KEY must be base64-encoded and at least 32 bytes")
		}
		customerChannel := channels[0]
		for _, channel := range channels {
			if channel.Audience == "customer" {
				customerChannel = channel
				break
			}
		}
		outreachKey, err := base64.StdEncoding.DecodeString(strings.TrimSpace(customerChannel.OutreachKey))
		if err != nil || len(outreachKey) != 32 {
			return Config{}, errors.New("outreach_key must be base64-encoded and 32 bytes when identity resolution is enabled")
		}
		c.OutreachKey = outreachKey
		for _, channel := range channels {
			if channel.Audience == "customer" && channel.OutreachKey != customerChannel.OutreachKey {
				return Config{}, errors.New("all WhatsApp channels must use the same outreach_key")
			}
		}
	}
	for _, channel := range channels {
		if channel.Audience == "provider" && (c.ProviderURL == "" || len(c.ProviderAuth) < 32) {
			return Config{}, errors.New("provider channels require CAPP_PROVIDER_SERVICE_URL and a protected CAPP_PROVIDER_SERVICE_AUTH")
		}
	}
	if c.MessagingURL != "" {
		for _, channel := range channels {
			if channel.Audience != "customer" {
				continue
			}
			if channel.OTPTemplateName == "" || channel.OTPTemplateLanguage == "" {
				return Config{}, fmt.Errorf("WhatsApp OTP template name and language are required for channel %q when messaging is enabled", channel.ChannelID)
			}
		}
	}
	if c.IdentityURL != "" {
		for _, channel := range channels {
			if channel.Audience != "customer" {
				continue
			}
			if channel.OnboardingTemplateName == "" || channel.OnboardingTemplateLanguage == "" {
				return Config{}, fmt.Errorf("WhatsApp onboarding template name and language are required for channel %q when identity resolution is enabled", channel.ChannelID)
			}
		}
	}
	return c, nil
}

type runtimeConfig struct {
	Channels []runtimeChannel `json:"channels"`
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

func buildChannels(runtime runtimeConfig) ([]ChannelConfig, error) {
	if len(runtime.Channels) == 0 {
		return nil, errors.New("channels must contain at least one WhatsApp channel")
	}
	channels := make([]ChannelConfig, 0, len(runtime.Channels))
	seenIDs := make(map[string]struct{}, len(runtime.Channels))
	seenPhoneNumbers := make(map[string]struct{}, len(runtime.Channels))
	for index, raw := range runtime.Channels {
		verifyToken := strings.TrimSpace(raw.VerifyToken)
		appSecret := strings.TrimSpace(raw.AppSecret)
		channelID := strings.TrimSpace(raw.ChannelID)
		audience := strings.TrimSpace(raw.Audience)
		if audience == "" {
			audience = "customer"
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
