package swissecho

import (
	"context"
	"log/slog"
	"strings"
)

// SendSMS sends message to numbers now, outside a notification, and returns
// each gateway request's result:
//
//	results, err := swissecho.SendSMS(ctx, swissecho.SMS{Text: "Your order has shipped", Place: "aus"}, "0412 345 678")
//
// It returns an error only when nothing could be tried: no place, an unknown
// gateway, a missing setting, or a gateway that couldn't be reached. A
// gateway that refused the message gives a Result whose Success is false, so
// check every result.
func SendSMS(ctx context.Context, message SMS, numbers ...string) ([]Result, error) {
	return From(ctx).sendSMS(ctx, Recipient{}, message, numbers)
}

// SendWhatsApp sends message to numbers now through the WhatsApp Cloud API,
// outside a notification. It reports refusals as [SendSMS] does.
func SendWhatsApp(ctx context.Context, message WhatsApp, numbers ...string) ([]Result, error) {
	return From(ctx).sendWhatsApp(ctx, Recipient{}, message, numbers)
}

func (s *Swissecho) sendSMS(ctx context.Context, to Recipient, message SMS, numbers []string) ([]Result, error) {
	cfg := s.config()
	place, err := cfg.place(message.Place, to.Place)
	if err != nil {
		return nil, err
	}
	g, err := cfg.gateway(message.Gateway, place)
	if err != nil {
		return nil, err
	}
	sender, chosen := cfg.sender(message.Sender, to.Sender, g.ownSender(&cfg))
	if g.needsSender && sender == "" {
		return nil, problem("the %s gateway needs a sender ID and none is set; set SWISSECHO_SENDER, the gateway's own sender, or a sender on the message", g.name)
	}
	out, err := cfg.outgoing(place, numbers, message.Text, sender, chosen)
	if err != nil {
		return nil, err
	}
	if !cfg.Live {
		return logged(ctx, g.name, out), nil
	}

	return g.send(ctx, &cfg, out)
}

func (s *Swissecho) sendWhatsApp(ctx context.Context, to Recipient, message WhatsApp, numbers []string) ([]Result, error) {
	cfg := s.config()
	place, err := cfg.place(message.Place, to.Place)
	if err != nil {
		return nil, err
	}
	out, err := cfg.outgoing(place, numbers, message.Text, "", false)
	if err != nil {
		return nil, err
	}
	if !cfg.Live {
		return logged(ctx, whatsAppGateway, out), nil
	}

	return sendWhatsAppCloud(ctx, &cfg, out)
}

// place returns the message's place, else the recipient's, else
// SWISSECHO_DEFAULT_PLACE.
func (cfg Config) place(fromMessage, fromRecipient string) (Place, error) {
	code := strings.ToLower(firstOf(fromMessage, fromRecipient, cfg.DefaultPlace))
	code = strings.TrimSpace(code)
	if code == "" {
		return Place{}, problem("no place for this message; set SWISSECHO_DEFAULT_PLACE, or a place on the recipient or the message (configured: %s)", cfg.placeCodes())
	}
	place, ok := cfg.Places[code]
	if !ok {
		return Place{}, problem("the place %q isn't configured (configured: %s)", code, cfg.placeCodes())
	}

	return place, nil
}

// gateway returns the message's gateway, else the place's, else
// SWISSECHO_SMS_GATEWAY.
func (cfg Config) gateway(fromMessage string, place Place) (gateway, error) {
	name := firstOf(fromMessage, place.Gateway, cfg.Gateway)
	g, ok := gatewayNamed(name)
	if !ok {
		return gateway{}, problem("there's no gateway named %q (known: %s)", name, gatewayNames())
	}

	return g, nil
}

// sender returns the message's sender, else the recipient's, else the
// gateway's, else SWISSECHO_SENDER, and whether the message or the
// recipient chose it.
func (cfg Config) sender(fromMessage, fromRecipient, fromGateway string) (string, bool) {
	if chosen := strings.TrimSpace(firstOf(fromMessage, fromRecipient)); chosen != "" {
		return chosen, true
	}

	return strings.TrimSpace(firstOf(fromGateway, cfg.Sender)), false
}

func (cfg Config) outgoing(place Place, numbers []string, text, sender string, chosen bool) (outgoing, error) {
	formatted := make([]string, 0, len(numbers))
	for _, number := range numbers {
		if number = Normalize(number, place.PhoneCode); number != "" {
			formatted = append(formatted, number)
		}
	}
	if len(formatted) == 0 {
		return outgoing{}, problem("the recipient has no phone number")
	}
	if err := requireText(text); err != nil {
		return outgoing{}, &setupError{message: err.Error()}
	}

	return outgoing{numbers: formatted, text: text, sender: sender, senderChosen: chosen, timeout: cfg.Timeout}, nil
}

// logged is what a send does while SWISSECHO_ENABLED is off: it logs the
// message and reports it sent.
func logged(ctx context.Context, gateway string, out outgoing) []Result {
	slog.InfoContext(ctx, "swissecho isn't live (SWISSECHO_ENABLED is off), so the message was logged, not sent",
		"gateway", gateway, "to", out.numbers, "sender", out.sender, "text", out.text)

	return []Result{{Success: true, To: out.numbers, Gateway: gateway, Mocked: true}}
}

// rejection returns the first rejected result as a [RejectedError], or nil
// when every request succeeded.
func rejection(results []Result) error {
	for _, result := range results {
		if !result.Success {
			return &RejectedError{Result: result}
		}
	}

	return nil
}
