// Package swissecho sends Laravel Go notifications by SMS and WhatsApp,
// routed per country.
//
// It is a port of the swissecho Laravel package. Each message is routed by
// its place, such as nga or aus, which picks the gateway and the dialling
// code, so one application can reach several countries through the provider
// that works best in each: Termii, Twilio, Vonage, Nigeria Bulk SMS, Route
// Mobile, SMS Broadcast, TNZ, Montnets, Wirepick, and Meta's WhatsApp Cloud
// API.
//
// Install the package in bootstrap/app.go:
//
//	Packages: []laravel.Package{swissecho.New()},
package swissecho

import (
	"context"
	"maps"
	"strings"
	"sync"

	laravel "go.laravel.com"
)

// Swissecho is the package. Install it with laravel.Options.Packages, and
// reach it from a context with [From].
type Swissecho struct {
	configure []func(cfg *Config)

	mu  sync.RWMutex
	cfg Config
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment, before the package checks them.
func New(configure ...func(cfg *Config)) *Swissecho {
	return &Swissecho{configure: configure}
}

// Register reads the settings, checks them, and adds the SMS and WhatsApp
// notification channels. A gateway or place that doesn't exist stops the
// application from starting, rather than failing on the first message.
func (s *Swissecho) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range s.configure {
		change(&cfg)
	}
	cfg = cfg.normalized()
	if err := cfg.check(); err != nil {
		return err
	}

	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	app.Services(s)
	app.NotificationChannels(SMSChannel, WhatsAppChannel)

	return nil
}

// From returns the Swissecho that ctx's application installed. It panics
// when the application didn't list the package in its options.
func From(ctx context.Context) *Swissecho {
	return laravel.ServicesOf[*Swissecho](ctx)
}

// Config returns a copy of the settings the application started with.
func (s *Swissecho) Config() Config {
	return s.config()
}

func (s *Swissecho) config() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg := s.cfg
	cfg.Places = maps.Clone(s.cfg.Places)

	return cfg
}

// check stops the application from starting with a gateway or a default place
// that doesn't exist.
func (cfg Config) check() error {
	if _, ok := gatewayNamed(cfg.Gateway); !ok {
		return problem("SWISSECHO_SMS_GATEWAY names the gateway %q, which doesn't exist (known: %s)", cfg.Gateway, gatewayNames())
	}
	for code, place := range cfg.Places {
		if strings.TrimSpace(place.PhoneCode) == "" {
			return problem("the place %q has no PhoneCode", code)
		}
		if _, ok := gatewayNamed(place.Gateway); place.Gateway != "" && !ok {
			return problem("the place %q names the gateway %q, which doesn't exist (known: %s)", code, place.Gateway, gatewayNames())
		}
	}
	if code := strings.ToLower(strings.TrimSpace(cfg.DefaultPlace)); code != "" {
		if _, ok := cfg.Places[code]; !ok {
			return problem("SWISSECHO_DEFAULT_PLACE is %q, which isn't a configured place (configured: %s)", code, cfg.placeCodes())
		}
	}

	return nil
}
