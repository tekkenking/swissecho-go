package swissecho

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/httpclient"
)

// outgoing is a message ready for a gateway: its place, gateway, and sender
// are settled and its numbers formatted.
type outgoing struct {
	// numbers are digits only, country code first.
	numbers []string
	text    string
	sender  string
	// senderChosen reports that the message or the recipient named the
	// sender, rather than the configuration.
	senderChosen bool
	timeout      time.Duration
}

// gateway is one SMS provider swissecho can send through.
type gateway struct {
	name string
	// needsSender marks a provider that refuses a message with no sender,
	// so swissecho stops the message first.
	needsSender bool
	// sender returns the sender set on the gateway's own settings.
	sender func(cfg *Config) string
	send   func(ctx context.Context, cfg *Config, out outgoing) ([]Result, error)
}

var gateways = []gateway{
	{name: "termii", needsSender: true, sender: func(c *Config) string { return c.Termii.Sender }, send: sendTermii},
	{name: "twilio", sender: func(c *Config) string { return c.Twilio.From }, send: sendTwilio},
	{name: "vonage", needsSender: true, sender: func(c *Config) string { return c.Vonage.From }, send: sendVonage},
	{name: "nigerianbulksms", send: sendNigerianBulkSMS},
	{name: "routemobile", needsSender: true, sender: func(c *Config) string { return c.RouteMobile.Sender }, send: sendRouteMobile},
	{name: "smsbroadcast", needsSender: true, send: sendSMSBroadcast},
	{name: "tnz", send: sendTNZ},
	{name: "montnets", send: sendMontnets},
	{name: "wirepick", send: sendWirepick},
}

// gatewayNamed returns the gateway with this name, in any case.
func gatewayNamed(name string) (gateway, bool) {
	for _, g := range gateways {
		if strings.EqualFold(g.name, strings.TrimSpace(name)) {
			return g, true
		}
	}

	return gateway{}, false
}

// gatewayNames lists every gateway, for error messages.
func gatewayNames() string {
	names := make([]string, len(gateways))
	for i, g := range gateways {
		names[i] = g.name
	}

	return strings.Join(names, ", ")
}

// ownSender returns the sender on the gateway's own settings, or "".
func (g gateway) ownSender(cfg *Config) string {
	if g.sender == nil {
		return ""
	}

	return strings.TrimSpace(g.sender(cfg))
}

// setupError is a message that can't be routed, or a gateway that isn't set
// up. Sending again can't fix it, so a queued notification stops retrying.
type setupError struct {
	message string
}

func (e *setupError) Error() string { return e.message }

// Permanent tells the queue not to retry.
func (e *setupError) Permanent() bool { return true }

func problem(format string, args ...any) error {
	return &setupError{message: "swissecho: " + fmt.Sprintf(format, args...)}
}

// required returns value, or an error naming the variable to set.
func required(value, variable, gateway string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", problem("set %s for the %s gateway", variable, gateway)
	}

	return value, nil
}

// call is one request to a gateway and the rules for reading its reply.
type call struct {
	gateway string
	method  string
	url     string
	request *httpclient.Client
	to      []string
	read    func(status int, body string) verdict
}

// deliver sends the request and reads the reply. Only a request that got no
// reply is an error; a refusal is a Result whose Success is false.
func (c call) deliver(ctx context.Context) (Result, error) {
	res, err := c.request.Send(ctx, c.method, c.url)
	if err != nil {
		return Result{}, fmt.Errorf("swissecho couldn't reach the %s gateway: %w", c.gateway, err)
	}
	body := res.Text()
	v := c.read(res.Status, body)

	return Result{
		Success:      v.success,
		MessageID:    v.messageID,
		ErrorCode:    v.errorCode,
		ErrorMessage: v.errorMessage,
		Retryable:    v.retryable(res.Status),
		Status:       res.Status,
		Response:     body,
		To:           c.to,
		Gateway:      c.gateway,
	}, nil
}

// once sends a gateway's single request for every number.
func (c call) once(ctx context.Context) ([]Result, error) {
	result, err := c.deliver(ctx)
	if err != nil {
		return nil, err
	}

	return []Result{result}, nil
}
