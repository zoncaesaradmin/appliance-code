package config

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadValidRuntime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime.json")
	if err := os.WriteFile(path, []byte(`{"channels":[{"verify_token":"verify","app_secret":"secret","graph_access_token":"token","phone_number_id":"123","graph_api_version":"v21.0","channel_id":"customer-whatsapp-main"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	get := func(key string) string {
		if key == "CAPP_WHATSAPP_CONFIG_FILE" {
			return path
		}
		return ""
	}
	got, err := Load(get)
	if err != nil {
		t.Fatal(err)
	}
	if got.ListenAddress != ":8080" || len(got.Channels) != 1 || got.Channels[0].PhoneNumberID != "123" || got.Channels[0].OperatorAccountID != "default-operator-account" || got.Channels[0].ChannelID != "customer-whatsapp-main" {
		t.Fatalf("unexpected config: %+v", got)
	}
}

func TestLoadNormalizesLegacyOperatorAccount(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime.json")
	if err := os.WriteFile(path, []byte(`{"channels":[{"verify_token":"verify","app_secret":"secret","graph_access_token":"token","phone_number_id":"123","graph_api_version":"v21.0","operator_account_id":"zonited-solutions","channel_id":"customer-whatsapp-main"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(func(key string) string {
		if key == "CAPP_WHATSAPP_CONFIG_FILE" {
			return path
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Channels[0].OperatorAccountID != defaultOperatorAccountID {
		t.Fatalf("operator account ID = %q, want %q", got.Channels[0].OperatorAccountID, defaultOperatorAccountID)
	}
}

func TestLoadNormalizesLegacyTenantDescriptor(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime.json")
	if err := os.WriteFile(path, []byte(`{"channels":[{"verify_token":"verify","app_secret":"secret","graph_access_token":"token","phone_number_id":"123","graph_api_version":"v21.0","tenant_id":"zonited-solutions","channel_id":"customer-whatsapp-main"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(func(key string) string {
		if key == "CAPP_WHATSAPP_CONFIG_FILE" {
			return path
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Channels[0].OperatorAccountID != defaultOperatorAccountID {
		t.Fatalf("operator account ID = %q, want %q", got.Channels[0].OperatorAccountID, defaultOperatorAccountID)
	}
}

func TestLoadRejectsMissingRuntime(t *testing.T) {
	if _, err := Load(func(string) string { return "" }); err == nil {
		t.Fatal("expected missing runtime error")
	}
}

func TestLoadRequiresProactiveOutreachConfigurationWithIdentity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime.json")
	key := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	if err := os.WriteFile(path, []byte(`{"channels":[{"verify_token":"verify","app_secret":"secret","graph_access_token":"token","phone_number_id":"123","graph_api_version":"v21.0","channel_id":"customer-whatsapp-main","outreach_key":"`+key+`","onboarding_template_name":"zonity_onboarding"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	identityKey := base64.StdEncoding.EncodeToString([]byte("abcdefghijklmnopqrstuvwxyz012345"))
	got, err := Load(func(name string) string {
		switch name {
		case "CAPP_WHATSAPP_CONFIG_FILE":
			return path
		case "CAPP_APPLICATION_IDENTITY_URL":
			return "http://identity"
		case "CAPP_APPLICATION_IDENTITY_KEY":
			return identityKey
		default:
			return ""
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Channels[0].OnboardingTemplateName != "zonity_onboarding" || got.Channels[0].OnboardingTemplateLanguage != "en_US" || len(got.OutreachKey) != 32 {
		t.Fatalf("unexpected proactive config: %+v", got)
	}
}

func TestLoadUsesPerTemplateLanguageOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime.json")
	key := base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
	content := `{"channels":[{"verify_token":"verify","app_secret":"secret","graph_access_token":"token","phone_number_id":"123","graph_api_version":"v21.0","channel_id":"customer-whatsapp-main","template_language":"en_US","otp_template_name":"login_code","otp_template_language":"en","outreach_key":"` + key + `","onboarding_template_name":"zonity_onboarding","onboarding_template_language":"hi"}]}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	identityKey := base64.StdEncoding.EncodeToString([]byte("abcdefghijklmnopqrstuvwxyz012345"))
	got, err := Load(func(name string) string {
		switch name {
		case "CAPP_WHATSAPP_CONFIG_FILE":
			return path
		case "CAPP_APPLICATION_IDENTITY_URL":
			return "http://identity"
		case "CAPP_APPLICATION_IDENTITY_KEY":
			return identityKey
		case "CAPP_MESSAGING_URL":
			return "http://messaging"
		case "CAPP_OTP_DELIVERY_KEY":
			return key
		default:
			return ""
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Channels[0].OTPTemplateLanguage != "en" || got.Channels[0].OnboardingTemplateLanguage != "hi" {
		t.Fatalf("unexpected template language overrides: OTP=%q onboarding=%q", got.Channels[0].OTPTemplateLanguage, got.Channels[0].OnboardingTemplateLanguage)
	}
}

func TestLoadSupportsMultipleCompleteChannelEntries(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime.json")
	content := `{"channels":[{"verify_token":"verify","app_secret":"secret","graph_access_token":"token-1","phone_number_id":"123","graph_api_version":"v21.0","operator_account_id":"default-operator-account","channel_id":"customer-whatsapp-main"},{"verify_token":"verify","app_secret":"secret","graph_access_token":"token-2","phone_number_id":"456","graph_api_version":"v21.0","operator_account_id":"default-operator-account","channel_id":"customer-whatsapp-support"}]}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(func(name string) string {
		if name == "CAPP_WHATSAPP_CONFIG_FILE" {
			return path
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Channels) != 2 || got.DefaultChannelID != "customer-whatsapp-main" || got.Channels[1].PhoneNumberID != "456" {
		t.Fatalf("unexpected channels: %+v", got.Channels)
	}
}

func TestLoadSeparatesCustomerAndProviderWhatsAppConfiguration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime.json")
	content := `{"customer_whatsapp":{"default_channel_id":"customer-whatsapp-main","channels":[{"verify_token":"customer-verify","app_secret":"customer-secret","graph_access_token":"customer-token","phone_number_id":"123","graph_api_version":"v27.0","channel_id":"customer-whatsapp-main","otp_template_name":"customer_login","onboarding_template_name":"customer_onboarding","outreach_key":"` + base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901")) + `"}]},"provider_whatsapp":{"default_channel_id":"provider-whatsapp-main","channels":[{"verify_token":"provider-verify","app_secret":"provider-secret","graph_access_token":"provider-token","phone_number_id":"123","graph_api_version":"v27.0","channel_id":"provider-whatsapp-main","otp_template_name":"provider_login"}]}}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(func(name string) string {
		switch name {
		case "CAPP_WHATSAPP_CONFIG_FILE":
			return path
		case "CAPP_MESSAGING_URL":
			return "http://messaging"
		case "CAPP_PROVIDER_SERVICE_URL":
			return "http://provider"
		case "CAPP_PROVIDER_SERVICE_AUTH":
			return "01234567890123456789012345678901"
		case "CAPP_OTP_DELIVERY_KEY":
			return base64.StdEncoding.EncodeToString([]byte("01234567890123456789012345678901"))
		default:
			return ""
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.CustomerChannels) != 1 || len(got.ProviderChannels) != 1 {
		t.Fatalf("customer/provider channel counts = %d/%d", len(got.CustomerChannels), len(got.ProviderChannels))
	}
	if got.DefaultCustomerChannelID != "customer-whatsapp-main" || got.DefaultProviderChannelID != "provider-whatsapp-main" {
		t.Fatalf("defaults = %q/%q", got.DefaultCustomerChannelID, got.DefaultProviderChannelID)
	}
	if got.CustomerChannels[0].PhoneNumberID != got.ProviderChannels[0].PhoneNumberID {
		t.Fatal("test must exercise temporary shared phone number ID")
	}
	if got.CustomerChannels[0].AppSecret == got.ProviderChannels[0].AppSecret || len(got.WebhookCredentials) != 2 {
		t.Fatalf("customer/provider webhook credentials were not kept separate: %#v", got.WebhookCredentials)
	}
}

func TestLoadRejectsProviderAudienceInCustomerWhatsAppSection(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runtime.json")
	content := `{"customer_whatsapp":{"channels":[{"verify_token":"verify","app_secret":"secret","graph_access_token":"token","phone_number_id":"123","graph_api_version":"v27.0","channel_id":"customer-whatsapp-main","audience":"provider"}]}}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(func(name string) string {
		if name == "CAPP_WHATSAPP_CONFIG_FILE" {
			return path
		}
		return ""
	}); err == nil {
		t.Fatal("expected audience mismatch to be rejected")
	}
}
