package swissecho

import (
	"context"
	"net/http"
	"net/url"

	"go.laravel.com/httpclient"
)

// sendVonage sends one request per number, because Vonage's SMS API takes one
// to at a time.
func sendVonage(ctx context.Context, cfg *Config, out outgoing) ([]Result, error) {
	key, err := required(cfg.Vonage.APIKey, "VONAGE_API_KEY", "vonage")
	if err != nil {
		return nil, err
	}
	secret, err := required(cfg.Vonage.APISecret, "VONAGE_API_SECRET", "vonage")
	if err != nil {
		return nil, err
	}
	from, err := required(out.sender, "VONAGE_FROM", "vonage")
	if err != nil {
		return nil, err
	}

	results := make([]Result, 0, len(out.numbers))
	for _, number := range out.numbers {
		form := url.Values{"api_key": {key}, "api_secret": {secret}, "to": {number}, "from": {from}, "text": {out.text}}
		result, err := call{
			gateway: "vonage",
			method:  http.MethodPost,
			url:     cfg.Vonage.URL,
			request: httpclient.Timeout(out.timeout).Form(form),
			to:      []string{number},
			read:    readVonage,
		}.deliver(ctx)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	return results, nil
}

// readVonage reads Vonage's 200 reply, a messages list in which every part
// needs status "0".
func readVonage(status int, body string) verdict {
	parts, _ := dig(decode(body), "messages").([]any)
	if len(parts) == 0 {
		return byStatus(status)
	}

	ids := make([]string, 0, len(parts))
	for _, part := range parts {
		if code := text(dig(part, "status")); code != "0" {
			return refused(code, firstOf(text(dig(part, "error-text")), "Vonage rejected the message"))
		}
		ids = append(ids, text(dig(part, "message-id")))
	}

	return sent(joinIDs(ids))
}
