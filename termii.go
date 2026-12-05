package swissecho

import (
	"context"
	"net/http"

	"go.laravel.com/httpclient"
)

func sendTermii(ctx context.Context, cfg *Config, out outgoing) ([]Result, error) {
	key, err := required(cfg.Termii.APIKey, "TERMII_API_KEY", "termii")
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"api_key": key,
		"channel": cfg.Termii.Channel,
		"to":      out.numbers,
		"from":    out.sender,
		"sms":     out.text,
		"type":    "plain",
	}

	return call{
		gateway: "termii",
		method:  http.MethodPost,
		url:     cfg.Termii.URL,
		request: httpclient.Timeout(out.timeout).JSON(body),
		to:      out.numbers,
		read:    readTermii,
	}.once(ctx)
}

// readTermii treats a 4xx or 5xx as a refusal with Termii's message. Otherwise
// the ID is message_id_str, which keeps every digit, or message_id.
func readTermii(status int, body string) verdict {
	v := byStatus(status)
	data := decode(body)
	if data == nil {
		return v
	}
	if !v.success {
		v.errorMessage = firstOf(text(dig(data, "message")), v.errorMessage)

		return v
	}

	return sent(firstOf(text(dig(data, "message_id_str")), text(dig(data, "message_id"))))
}
