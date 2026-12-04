package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"appliance-code/sdk/golang/messaging"
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/channel-integration/internal/config"
	"appliance-code/services/channel-integration/internal/identityclient"
	"appliance-code/services/channel-integration/internal/meta"
	"appliance-code/services/channel-integration/internal/otpdelivery"
	"appliance-code/services/channel-integration/internal/outreach"
	"appliance-code/services/channel-integration/internal/webhook"
	"github.com/zoncaesaradmin/platformkit/logging"
)

var buildVersion = "development"

func main() {
	logger, err := logging.NewLogger(&logging.LoggerConfig{Level: logging.InfoLevel, OutputTarget: logging.OutputTargetStdout, LoggerName: "channel-integration", ServiceName: "channel-integration"})
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot initialize logger")
		os.Exit(1)
	}
	defer logger.Close()
	c, err := config.Load(os.Getenv)
	if err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	mux := http.NewServeMux()
	webhookChannels := make([]webhook.Channel, 0, len(c.Channels))
	outreachChannels := make([]outreach.Channel, 0, len(c.Channels))
	identityResolvers := make([]*identityclient.Client, 0, len(c.Channels))
	metaSenders := make(map[string]*meta.Client, len(c.Channels))
	var defaultSender *meta.Client
	for _, channel := range c.Channels {
		sender := meta.NewClient(channel.GraphAccessToken, channel.PhoneNumberID, channel.GraphAPIVersion)
		metaSenders[channel.ChannelID] = sender
		if channel.ChannelID == c.DefaultChannelID {
			defaultSender = sender
		}
		var resolver *identityclient.Client
		if c.IdentityURL != "" && channel.Audience == "customer" {
			resolver, err = identityclient.New(c.IdentityURL, c.IdentityKey, channel.OperatorAccountID, channel.ChannelID)
			if err != nil {
				logger.Error("cannot initialize application identity resolver")
				os.Exit(1)
			}
			identityResolvers = append(identityResolvers, resolver)
			outreachChannels = append(outreachChannels, outreach.Channel{ID: channel.ChannelID, Audience: channel.Audience, Resolver: resolver, Sender: sender, TemplateName: channel.OnboardingTemplateName, TemplateLanguage: channel.OnboardingTemplateLanguage})
		}
		webhookChannels = append(webhookChannels, webhook.Channel{ID: channel.ChannelID, Audience: channel.Audience, PhoneNumberID: channel.PhoneNumberID, Sender: sender, InteractionResolver: resolver})
	}
	if defaultSender == nil {
		logger.Error("default WhatsApp channel is not configured")
		os.Exit(1)
	}
	credentials := make([]webhook.Credential, 0, len(c.WebhookCredentials))
	for _, credential := range c.WebhookCredentials {
		credentials = append(credentials, webhook.Credential{VerifyToken: credential.VerifyToken, AppSecret: credential.AppSecret})
	}
	handler := webhook.NewMultiHandlerWithCredentials(credentials, webhookChannels, logger)
	if c.ProviderURL != "" {
		handler.SetProviderEventSink(providerEventSink{url: strings.TrimRight(c.ProviderURL, "/") + "/internal/v1/provider-channel/events", auth: c.ProviderAuth})
	}
	handler.SetReady(c.MessagingURL == "" && c.IdentityURL == "")
	handler.Register(mux)
	if c.IdentityURL != "" {
		outreach.NewMultiHandler(c.OutreachKey, c.DefaultChannelID, outreachChannels, logger).Register(mux)
	}
	server := &http.Server{Addr: c.ListenAddress, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	listener, err := net.Listen("tcp", c.ListenAddress)
	if err != nil {
		logger.Error("cannot bind HTTP listener")
		os.Exit(1)
	}
	errs := make(chan error, 1)
	go func() {
		err := server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errs <- err
	}()
	logger.Infow("channel integration started", "event", "service_started", "address", c.ListenAddress, "version", buildVersion)
	if len(identityResolvers) > 0 {
		policy := servicehealth.RetryPolicy{InitialDelay: time.Second, MaxDelay: 30 * time.Second, AttemptTimeout: 5 * time.Second}
		for index, resolver := range identityResolvers {
			channelID := c.CustomerChannels[index].ChannelID
			err := policy.Wait(ctx, func(attemptCtx context.Context) error {
				return resolver.EnsureChannel(attemptCtx, identityclient.CustomerAudience, true, true)
			}, func(err error, retryIn time.Duration) {
				logger.Warnw("application identity channel registration unavailable", "event", "channel_registration_retry", "channel_id", channelID, "retry_in", retryIn.String(), "error_kind", "identity_unavailable", "error", err.Error())
			})
			if err != nil {
				logger.Error("cannot register application identity channel")
				shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				_ = server.Shutdown(shutdownCtx)
				cancel()
				return
			}
			logger.Infow("application identity channel registered", "event", "channel_registered", "channel_id", channelID, "operator_account_id", c.CustomerChannels[index].OperatorAccountID, "auto_register", true)
		}
		if c.MessagingURL == "" {
			handler.SetReady(true)
		}
	}
	if c.MessagingURL != "" {
		go runOTPDelivery(ctx, c, metaSenders, logger, handler)
	}
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("HTTP shutdown failed")
			os.Exit(1)
		}
	case err := <-errs:
		if err != nil {
			logger.Error("HTTP server stopped unexpectedly")
			os.Exit(1)
		}
	}
}

type providerEventSink struct {
	url  string
	auth string
}

func (s providerEventSink) Deliver(ctx context.Context, channelID string, message meta.Message) error {
	raw, err := json.Marshal(message)
	if err != nil {
		return err
	}
	var messageMap map[string]any
	if err := json.Unmarshal(raw, &messageMap); err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{
		"channel_id": channelID,
		"event": map[string]any{
			"message_id": message.ID,
			"sender":     message.From,
			"message":    messageMap,
		},
	})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Appliance-Internal-Auth", s.auth)
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("provider service returned HTTP %d", response.StatusCode)
	}
	return nil
}

func runOTPDelivery(ctx context.Context, c config.Config, senders map[string]*meta.Client, logger logging.Logger, handler *webhook.Handler) {
	policy := servicehealth.RetryPolicy{InitialDelay: time.Second, MaxDelay: 30 * time.Second, AttemptTimeout: 5 * time.Second}
	for ctx.Err() == nil {
		var client *messaging.Client
		err := policy.Wait(ctx, func(attemptCtx context.Context) error {
			candidate, err := messaging.Connect(messaging.Options{URL: c.MessagingURL, Name: "channel-integration", JetStream: true, Timeout: 5 * time.Second})
			if err != nil {
				return err
			}
			if err := candidate.EnsureStream(attemptCtx, messaging.StreamSpec{Name: "identity", Subjects: []string{"event.identity.>"}, MaxAge: 24 * time.Hour}); err != nil {
				candidate.Close()
				return err
			}
			client = candidate
			return nil
		}, func(err error, retryIn time.Duration) {
			handler.SetReady(false)
			logger.Warnw("OTP delivery messaging unavailable", "event", "otp_delivery_dependency_unavailable", "retry_in", retryIn.String(), "error_kind", "messaging_unavailable", "error", err.Error())
		})
		if err != nil {
			handler.SetReady(false)
			return
		}
		handler.SetReady(true)
		logger.Infow("OTP delivery dependencies ready", "event", "dependencies_ready", "dependency", "jetstream")
		otpChannels := make([]otpdelivery.Channel, 0, len(c.Channels))
		for _, configured := range c.Channels {
			otpChannels = append(otpChannels, otpdelivery.Channel{ID: configured.ChannelID, Audience: configured.Audience, Sender: senders[configured.ChannelID], TemplateName: configured.OTPTemplateName, TemplateLanguage: configured.OTPTemplateLanguage})
		}
		err = otpdelivery.RunMulti(ctx, client, c.OTPDeliveryKey, otpChannels, c.DefaultCustomerChannelID, c.DefaultProviderChannelID, logger)
		client.Close()
		handler.SetReady(false)
		if ctx.Err() != nil {
			return
		}
		errorKind := "consumer_stopped"
		if err != nil {
			errorKind = "consumer_error"
		}
		logger.Warnw("OTP delivery consumer stopped; reconnecting", "event", "otp_delivery_consumer_stopped", "error_kind", errorKind)
	}
}
