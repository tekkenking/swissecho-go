package swissecho

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/httpclient"
)

// sendWirepick sends through Wirepick, whose reply isn't documented, so only
// the HTTP status decides.
func sendWirepick(ctx context.Context, cfg *Config, out outgoing) ([]Result, error) {
	endpoint, err := required(cfg.Wirepick.URL, "WIREPICK_SMS_URL", "wirepick")
	if err != nil {
		return nil, err
	}
	client, err := required(cfg.Wirepick.Client, "WIREPICK_SMS_CLIENT", "wirepick")
	if err != nil {
		return nil, err
	}
	password, err := required(cfg.Wirepick.Password, "WIREPICK_SMS_PASSWORD", "wirepick")
	if err != nil {
		return nil, err
	}
	query := url.Values{
		"client":    {client},
		"password":  {password},
		"affiliate": {cfg.Wirepick.Affiliate},
		"phone":     {strings.Join(out.numbers, ",")},
		"text":      {out.text},
		"from":      {out.sender},
	}

	return call{
		gateway: "wirepick",
		method:  http.MethodGet,
		url:     endpoint,
		request: httpclient.Timeout(out.timeout).Query(query),
		to:      out.numbers,
		read:    func(status int, _ string) verdict { return byStatus(status) },
	}.once(ctx)
}
