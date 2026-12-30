package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"appliance-code/sdk/golang/messaging"
	"appliance-code/sdk/golang/servicehealth"
	"appliance-code/services/channel-integration/internal/config"
	"appliance-code/services/channel-integration/internal/delivery"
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
		if c.IdentityURL != "" {
			resolver, err = identityclient.New(c.IdentityURL, c.IdentityKey, channel.OperatorAccountID, channel.ChannelID)
			if err != nil {
				logger.Error("cannot initialize application identity resolver")
				os.Exit(1)
			}
			identityResolvers = append(identityResolvers, resolver)
			if channel.Audience == identityclient.CustomerAudience {
				outreachChannels = append(outreachChannels, outreach.Channel{ID: channel.ChannelID, Audience: channel.Audience, Resolver: resolver, Sender: sender, TemplateName: channel.OnboardingTemplateName, TemplateLanguage: channel.OnboardingTemplateLanguage})
			}
		}
		webhookChannel := webhook.Channel{ID: channel.ChannelID, Audience: channel.Audience, PhoneNumberID: channel.PhoneNumberID, Sender: sender}
		if resolver != nil {
			webhookChannel.InteractionResolver = resolver
		}
		webhookChannels = append(webhookChannels, webhookChannel)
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
	journal := delivery.NewMemory()
	if c.DeliveryLedgerURL != "" {
		policy := servicehealth.RetryPolicy{InitialDelay: time.Second, MaxDelay: 30 * time.Second, AttemptTimeout: 5 * time.Second}
		var ledgerClient *messaging.Client
		var keys *messaging.RevisionKeys
		err := policy.Wait(ctx, func(attemptCtx context.Context) error {
			candidate, err := messaging.Connect(messaging.Options{URL: c.DeliveryLedgerURL, Replicas: c.MessagingReplicas, Name: "channel-delivery-journal", JetStream: true, Timeout: 5 * time.Second})
			if err != nil {
				return err
			}
			keys, err = candidate.OpenRevisionKeys(attemptCtx, delivery.Bucket, delivery.Retention)
			if err != nil {
				candidate.Close()
				return err
			}
			ledgerClient = candidate
			return nil
		}, func(_ error, retryIn time.Duration) {
			logger.Warnw("channel delivery journal unavailable", "event", "delivery_journal_retry", "retry_in", retryIn.String())
		})
		if err != nil {
			return
		}
		defer ledgerClient.Close()
		journal = delivery.New(keys)
		handler.SetJournal(journal, func(probeCtx context.Context) error {
			probeCtx, cancel := context.WithTimeout(probeCtx, 800*time.Millisecond)
			defer cancel()
			if err := keys.Ready(probeCtx); err != nil {
				return err
			}
			if c.MessagingURL != "" && c.MessagingURL == c.DeliveryLedgerURL {
				return ledgerClient.DurableReady(probeCtx, "event.identity.otp.requested", "channel-integration-whatsapp-otp")
			}
			return nil
		})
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
			channel := c.Channels[index]
			channelID := channel.ChannelID
			autoRegister := channel.Audience == identityclient.CustomerAudience
			err := policy.Wait(ctx, func(attemptCtx context.Context) error {
				return resolver.EnsureChannel(attemptCtx, channel.Audience, autoRegister, true)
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
			logger.Infow("application identity channel registered", "event", "channel_registered", "channel_id", channelID, "operator_account_id", channel.OperatorAccountID, "auto_register", autoRegister)
		}
		if c.MessagingURL == "" {
			handler.SetReady(true)
		}
	}
	if c.MessagingURL != "" {
		go runOTPDelivery(ctx, c, metaSenders, logger, handler, journal)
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

func runOTPDelivery(ctx context.Context, c config.Config, senders map[string]*meta.Client, logger logging.Logger, handler *webhook.Handler, journal *delivery.Journal) {
	policy := servicehealth.RetryPolicy{InitialDelay: time.Second, MaxDelay: 30 * time.Second, AttemptTimeout: 5 * time.Second}
	for ctx.Err() == nil {
		var client *messaging.Client
		err := policy.Wait(ctx, func(attemptCtx context.Context) error {
			candidate, err := messaging.Connect(messaging.Options{URL: c.MessagingURL, Replicas: c.MessagingReplicas, Name: "channel-integration", JetStream: true, Timeout: 5 * time.Second})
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
		// The durable's existing acknowledgement position is retained.
		// One replica binds it; standby replicas keep serving webhooks and
		// periodically attempt to take over when the active subscriber exits.
		for ctx.Err() == nil {
			err = otpdelivery.RunWithJournal(ctx, client, c.OTPDeliveryKey, otpChannels, c.DefaultCustomerChannelID, c.DefaultProviderChannelID, logger, journal)
			if !errors.Is(err, messaging.ErrDurableBusy) {
				break
			}
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
		}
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
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}
