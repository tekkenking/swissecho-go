package swissecho

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"
)

// Config holds swissecho's settings. [Swissecho.Register] reads each one from
// the environment, then applies the functions given to [New], so an
// application may change any setting in code:
//
//	swissecho.New(func(cfg *swissecho.Config) {
//		cfg.Places["gbr"] = swissecho.Place{PhoneCode: "44", Gateway: "twilio"}
//	})
type Config struct {
	// Live sends messages for real. While it is off, each message is
	// logged and reported as sent. SWISSECHO_ENABLED sets it; it is off
	// unless set.
	Live bool
	// Sender is the sender ID or number used when the message, the
	// recipient, and the gateway name none. SWISSECHO_SENDER sets it.
	Sender string
	// Gateway is the SMS gateway for a place that names none of its own.
	// SWISSECHO_SMS_GATEWAY sets it; it defaults to termii.
	Gateway string
	// DefaultPlace is the place for a message and recipient that name none.
	// SWISSECHO_DEFAULT_PLACE sets it.
	DefaultPlace string
	// Timeout limits each request to a gateway. SWISSECHO_TIMEOUT sets it in
	// seconds; it defaults to 30.
	Timeout time.Duration
	// Places are the places a message can be routed as, keyed by a code
	// such as nga. They start as [DefaultPlaces].
	Places map[string]Place

	Termii          TermiiConfig
	Twilio          TwilioConfig
	Vonage          VonageConfig
	NigerianBulkSMS NigerianBulkSMSConfig
	RouteMobile     RouteMobileConfig
	SMSBroadcast    SMSBroadcastConfig
	TNZ             TNZConfig
	Montnets        MontnetsConfig
	Wirepick        WirepickConfig
	WhatsApp        WhatsAppConfig
}

// Place is a country or region that messages are routed as: its dialling
// code and, optionally, the gateway its messages go through.
type Place struct {
	// PhoneCode is the dialling code, such as 234, with or without +.
	PhoneCode string
	// Gateway names the place's SMS gateway, over [Config.Gateway].
	Gateway string
}

// DefaultPlaces returns the places swissecho starts with, the same ones the
// PHP package ships.
func DefaultPlaces() map[string]Place {
	return map[string]Place{
		"nga": {PhoneCode: "234", Gateway: "nigerianbulksms"},
		"gha": {PhoneCode: "233", Gateway: "wirepick"},
		"ken": {PhoneCode: "254", Gateway: "wirepick"},
		"aus": {PhoneCode: "61", Gateway: "smsbroadcast"},
		"nzl": {PhoneCode: "64", Gateway: "tnz"},
	}
}

// TermiiConfig holds the settings for Termii, https://developers.termii.com.
type TermiiConfig struct {
	APIKey string // TERMII_API_KEY
	// URL is the send endpoint on the base URL Termii gives the account.
	// TERMII_URL sets it.
	URL     string
	Sender  string // TERMII_SENDER_ID
	Channel string // TERMII_CHANNEL: dnd (the default), generic, or whatsapp
}

// TwilioConfig holds the settings for Twilio Programmable Messaging.
type TwilioConfig struct {
	AccountSID string // TWILIO_ACCOUNT_SID
	AuthToken  string // TWILIO_AUTH_TOKEN
	From       string // TWILIO_FROM
	// MessagingServiceSID is used in place of From unless the message or
	// the recipient names a sender. TWILIO_MESSAGING_SERVICE_SID sets it.
	MessagingServiceSID string
	// URL pins a proxy. Unset, the account's Messages endpoint is used.
	// TWILIO_URL sets it.
	URL string
}

// VonageConfig holds the settings for the Vonage SMS API.
type VonageConfig struct {
	APIKey    string // VONAGE_API_KEY
	APISecret string // VONAGE_API_SECRET
	From      string // VONAGE_FROM
	URL       string // VONAGE_URL
}

// NigerianBulkSMSConfig holds the settings for Nigeria Bulk SMS.
type NigerianBulkSMSConfig struct {
	Username string // NIGERIANBULKSMS_USERNAME
	Password string // NIGERIANBULKSMS_PASSWORD
	URL      string // NIGERIANBULKSMS_URL
}

// RouteMobileConfig holds the settings for Route Mobile's HTTP API.
type RouteMobileConfig struct {
	Username string // ROUTEMOBILE_USERNAME
	Password string // ROUTEMOBILE_PASSWORD
	URL      string // ROUTEMOBILE_URL, which Route Mobile gives each account
	Sender   string // ROUTEMOBILE_SENDER_ID
}

// SMSBroadcastConfig holds the settings for SMS Broadcast (Australia).
type SMSBroadcastConfig struct {
	Username string // SMSBRC_DOTCOM_DOT_AU_USERNAME
	Password string // SMSBRC_DOTCOM_DOT_AU_PASSWORD
	URL      string // SMSBRC_DOTCOM_DOT_AU_URL
}

// TNZConfig holds the settings for TNZ's REST API v3 (New Zealand).
type TNZConfig struct {
	AuthToken string // TNZ_AUTH_TOKEN, the v3 JWT from the TNZ dashboard
	URL       string // TNZ_URL
}

// MontnetsConfig holds the settings for Montnets' JSON API.
type MontnetsConfig struct {
	Username string // MONTNETS_SMS_USERNAME
	Password string // MONTNETS_SMS_PASSWORD
	URL      string // MONTNETS_SMS_URL
}

// WirepickConfig holds the settings for Wirepick (Ghana, Kenya).
type WirepickConfig struct {
	Client    string // WIREPICK_SMS_CLIENT
	Password  string // WIREPICK_SMS_PASSWORD
	Affiliate string // WIREPICK_SMS_AFFILIATE
	URL       string // WIREPICK_SMS_URL
}

// WhatsAppConfig holds the settings for Meta's WhatsApp Cloud API.
type WhatsAppConfig struct {
	AccessToken   string // WHATSAPP_ACCESS_TOKEN
	PhoneNumberID string // WHATSAPP_PHONE_NUMBER_ID
	Host          string // WHATSAPP_CLOUD_HOST
	Version       string // WHATSAPP_CLOUD_API_VERSION
	// URL pins a proxy or another host. Unset, the endpoint is built from
	// Host, Version, and PhoneNumberID. WHATSAPP_CLOUD_URL sets it.
	URL string
	// PreviewURL shows a preview card for a link in the text.
	// WHATSAPP_PREVIEW_URL sets it.
	PreviewURL bool
	// Template sends every message as this approved template, with the
	// text as its one body parameter. It is needed to reach someone
	// outside the 24-hour customer service window. WHATSAPP_TEMPLATE_NAME
	// sets it.
	Template         string
	TemplateLanguage string // WHATSAPP_TEMPLATE_LANGUAGE
}

func configFromEnv(env *config.Env) Config {
	return Config{
		Live:            env.Bool("SWISSECHO_ENABLED", false),
		Sender:          env.String("SWISSECHO_SENDER", ""),
		Gateway:         cmp.Or(env.String("SWISSECHO_SMS_GATEWAY", ""), "termii"),
		DefaultPlace:    env.String("SWISSECHO_DEFAULT_PLACE", ""),
		Timeout:         env.Value("SWISSECHO_TIMEOUT", 30*time.Second, parseSeconds),
		Places:          DefaultPlaces(),
		Termii:          termiiFromEnv(env),
		Twilio:          twilioFromEnv(env),
		Vonage:          vonageFromEnv(env),
		NigerianBulkSMS: nigerianBulkSMSFromEnv(env),
		RouteMobile:     routeMobileFromEnv(env),
		SMSBroadcast:    smsBroadcastFromEnv(env),
		TNZ:             TNZConfig{AuthToken: either(env, "TNZ_AUTH_TOKEN", "TNZ_API_KEY"), URL: or(env, "TNZ_URL", "https://api.tnz.co.nz/api/v3.00/sms")},
		Montnets:        MontnetsConfig{Username: env.String("MONTNETS_SMS_USERNAME", ""), Password: env.String("MONTNETS_SMS_PASSWORD", ""), URL: env.String("MONTNETS_SMS_URL", "")},
		Wirepick:        wirepickFromEnv(env),
		WhatsApp:        whatsAppFromEnv(env),
	}
}

func termiiFromEnv(env *config.Env) TermiiConfig {
	return TermiiConfig{
		APIKey:  env.String("TERMII_API_KEY", ""),
		URL:     or(env, "TERMII_URL", "https://api.ng.termii.com/api/sms/send"),
		Sender:  env.String("TERMII_SENDER_ID", ""),
		Channel: or(env, "TERMII_CHANNEL", "dnd"),
	}
}

func twilioFromEnv(env *config.Env) TwilioConfig {
	return TwilioConfig{
		AccountSID:          env.String("TWILIO_ACCOUNT_SID", ""),
		AuthToken:           env.String("TWILIO_AUTH_TOKEN", ""),
		From:                env.String("TWILIO_FROM", ""),
		MessagingServiceSID: env.String("TWILIO_MESSAGING_SERVICE_SID", ""),
		URL:                 env.String("TWILIO_URL", ""),
	}
}

func vonageFromEnv(env *config.Env) VonageConfig {
	return VonageConfig{
		APIKey:    env.String("VONAGE_API_KEY", ""),
		APISecret: env.String("VONAGE_API_SECRET", ""),
		From:      env.String("VONAGE_FROM", ""),
		URL:       or(env, "VONAGE_URL", "https://rest.nexmo.com/sms/json"),
	}
}

func nigerianBulkSMSFromEnv(env *config.Env) NigerianBulkSMSConfig {
	return NigerianBulkSMSConfig{
		Username: env.String("NIGERIANBULKSMS_USERNAME", ""),
		// NIGERIANBULKSM_PASSWORD is the misspelling older PHP configs use.
		Password: either(env, "NIGERIANBULKSMS_PASSWORD", "NIGERIANBULKSM_PASSWORD"),
		URL:      or(env, "NIGERIANBULKSMS_URL", "https://portal.nigeriabulksms.com/api/"),
	}
}

func routeMobileFromEnv(env *config.Env) RouteMobileConfig {
	return RouteMobileConfig{
		Username: env.String("ROUTEMOBILE_USERNAME", ""),
		Password: env.String("ROUTEMOBILE_PASSWORD", ""),
		URL:      env.String("ROUTEMOBILE_URL", ""),
		Sender:   env.String("ROUTEMOBILE_SENDER_ID", ""),
	}
}

func smsBroadcastFromEnv(env *config.Env) SMSBroadcastConfig {
	return SMSBroadcastConfig{
		Username: env.String("SMSBRC_DOTCOM_DOT_AU_USERNAME", ""),
		Password: env.String("SMSBRC_DOTCOM_DOT_AU_PASSWORD", ""),
		URL:      or(env, "SMSBRC_DOTCOM_DOT_AU_URL", "https://api.smsbroadcast.com.au/api-adv.php"),
	}
}

func wirepickFromEnv(env *config.Env) WirepickConfig {
	return WirepickConfig{
		Client:   env.String("WIREPICK_SMS_CLIENT", ""),
		Password: env.String("WIREPICK_SMS_PASSWORD", ""),
		// WIREPICK_SMS_AFFLIATE is the misspelling older PHP configs use.
		Affiliate: either(env, "WIREPICK_SMS_AFFILIATE", "WIREPICK_SMS_AFFLIATE"),
		URL:       env.String("WIREPICK_SMS_URL", ""),
	}
}

func whatsAppFromEnv(env *config.Env) WhatsAppConfig {
	return WhatsAppConfig{
		AccessToken:      env.String("WHATSAPP_ACCESS_TOKEN", ""),
		PhoneNumberID:    env.String("WHATSAPP_PHONE_NUMBER_ID", ""),
		Host:             or(env, "WHATSAPP_CLOUD_HOST", "https://graph.facebook.com"),
		Version:          or(env, "WHATSAPP_CLOUD_API_VERSION", "v21.0"),
		URL:              env.String("WHATSAPP_CLOUD_URL", ""),
		PreviewURL:       env.Bool("WHATSAPP_PREVIEW_URL", false),
		Template:         env.String("WHATSAPP_TEMPLATE_NAME", ""),
		TemplateLanguage: or(env, "WHATSAPP_TEMPLATE_LANGUAGE", "en_US"),
	}
}

// or returns the variable's value, or fallback when it is unset or empty.
func or(env *config.Env, name, fallback string) string {
	return cmp.Or(strings.TrimSpace(env.String(name, "")), fallback)
}

// either returns the first of two variables that is set, for settings whose
// name changed.
func either(env *config.Env, name, older string) string {
	return cmp.Or(env.String(name, ""), env.String(older, ""))
}

func parseSeconds(value string) (time.Duration, error) {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || seconds <= 0 {
		return 0, errors.New("isn't a whole number of seconds above 0")
	}

	return time.Duration(seconds) * time.Second, nil
}

// normalized returns a copy of cfg whose place codes are lowercase, so a
// place may be named in any case.
func (cfg Config) normalized() Config {
	places := make(map[string]Place, len(cfg.Places))
	for code, place := range cfg.Places {
		places[strings.ToLower(strings.TrimSpace(code))] = place
	}
	cfg.Places = places
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}

	return cfg
}

// placeCodes lists the configured place codes in order, for error messages.
func (cfg Config) placeCodes() string {
	if len(cfg.Places) == 0 {
		return "none"
	}

	return strings.Join(slices.Sorted(maps.Keys(cfg.Places)), ", ")
}
