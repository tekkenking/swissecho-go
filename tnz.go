package swissecho

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/httpclient"
)

func sendTNZ(ctx context.Context, cfg *Config, out outgoing) ([]Result, error) {
	token, err := required(cfg.TNZ.AuthToken, "TNZ_AUTH_TOKEN", "tnz")
	if err != nil {
		return nil, err
	}

	return call{
		gateway: "tnz",
		method:  http.MethodPost,
		url:     cfg.TNZ.URL,
		request: httpclient.Timeout(out.timeout).Token(token).AcceptJSON().JSON(tnzBody(out)),
		to:      out.numbers,
		read:    readTNZ,
	}.once(ctx)
}

// tnzBody gives TNZ its numbers with +, and a FromNumber only when the sender
// is a number.
func tnzBody(out outgoing) map[string]any {
	destinations := make([]map[string]string, len(out.numbers))
	for i, number := range out.numbers {
		destinations[i] = map[string]string{"ToNumber": "+" + number}
	}
	body := map[string]any{"Message": out.text, "Destinations": destinations}
	from := strings.TrimPrefix(out.sender, "+")
	if from != "" && strings.Trim(from, "0123456789") == "" {
		body["FromNumber"] = from
	}

	return body
}

// readTNZ treats a Result of Failed or Unauthorized as a refusal, with
// ErrorMessage as a string or a list.
func readTNZ(status int, body string) verdict {
	v := byStatus(status)
	data := decode(body)
	if data == nil {
		return v
	}
	result := text(dig(data, "Result"))
	if result != "Failed" && result != "Unauthorized" {
		return byStatusWithID(status, text(dig(data, "MessageID")))
	}

	reason := text(dig(data, "ErrorMessage"))
	if reasons, ok := dig(data, "ErrorMessage").([]any); ok {
		parts := make([]string, 0, len(reasons))
		for _, r := range reasons {
			if part := text(r); part != "" {
				parts = append(parts, part)
			}
		}
		reason = strings.Join(parts, "; ")
	}

	return refused(v.errorCode, firstOf(reason, result))
}
