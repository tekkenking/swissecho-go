package swissecho

import (
	"context"
	"net/http"
	"net/url"

	"go.laravel.com/httpclient"
)

// sendTwilio sends one request per number, because Twilio takes one To at a
// time.
func sendTwilio(ctx context.Context, cfg *Config, out outgoing) ([]Result, error) {
	sid, err := required(cfg.Twilio.AccountSID, "TWILIO_ACCOUNT_SID", "twilio")
	if err != nil {
		return nil, err
	}
	token, err := required(cfg.Twilio.AuthToken, "TWILIO_AUTH_TOKEN", "twilio")
	if err != nil {
		return nil, err
	}
	field, origin, err := twilioOrigin(cfg.Twilio, out)
	if err != nil {
		return nil, err
	}
	endpoint := firstOf(cfg.Twilio.URL, "https://api.twilio.com/2010-04-01/Accounts/"+url.PathEscape(sid)+"/Messages.json")

	results := make([]Result, 0, len(out.numbers))
	for _, number := range out.numbers {
		form := url.Values{"To": {"+" + number}, "Body": {out.text}, field: {origin}}
		result, err := call{
			gateway: "twilio",
			method:  http.MethodPost,
			url:     endpoint,
			request: httpclient.Timeout(out.timeout).BasicAuth(sid, token).Form(form),
			to:      []string{number},
			read:    readTwilio,
		}.deliver(ctx)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	return results, nil
}

// twilioOrigin picks the Messaging Service, unless the message or the
// recipient chose a sender, and otherwise From.
func twilioOrigin(cfg TwilioConfig, out outgoing) (field, value string, err error) {
	if cfg.MessagingServiceSID != "" && !out.senderChosen {
		return "MessagingServiceSid", cfg.MessagingServiceSID, nil
	}
	if out.sender == "" {
		return "", "", problem("set TWILIO_FROM or TWILIO_MESSAGING_SERVICE_SID, or a sender on the message")
	}

	return "From", out.sender, nil
}

// readTwilio treats a 4xx or 5xx as a refusal with Twilio's code and message.
// Otherwise the ID is sid.
func readTwilio(status int, body string) verdict {
	v := byStatus(status)
	data := decode(body)
	if data == nil {
		return v
	}
	if !v.success {
		v.errorCode = firstOf(text(dig(data, "code")), v.errorCode)
		v.errorMessage = firstOf(text(dig(data, "message")), v.errorMessage)

		return v
	}

	return sent(text(dig(data, "sid")))
}
