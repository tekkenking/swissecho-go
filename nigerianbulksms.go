package swissecho

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/httpclient"
)

func sendNigerianBulkSMS(ctx context.Context, cfg *Config, out outgoing) ([]Result, error) {
	username, err := required(cfg.NigerianBulkSMS.Username, "NIGERIANBULKSMS_USERNAME", "nigerianbulksms")
	if err != nil {
		return nil, err
	}
	password, err := required(cfg.NigerianBulkSMS.Password, "NIGERIANBULKSMS_PASSWORD", "nigerianbulksms")
	if err != nil {
		return nil, err
	}
	query := url.Values{
		"username": {username},
		"password": {password},
		"message":  {out.text},
		"sender":   {out.sender},
		"mobiles":  {strings.Join(out.numbers, ",")},
		"verbose":  {"true"},
	}

	return call{
		gateway: "nigerianbulksms",
		method:  http.MethodGet,
		url:     cfg.NigerianBulkSMS.URL,
		request: httpclient.Timeout(out.timeout).Query(query),
		to:      out.numbers,
		read:    readNigerianBulkSMS,
	}.once(ctx)
}

// readNigerianBulkSMS reads a reply that is 200 either way: a JSON error, with
// its errno, is a refusal.
func readNigerianBulkSMS(status int, body string) verdict {
	data := decode(body)
	if dig(data, "error") == nil {
		return byStatus(status)
	}

	return refused(text(dig(data, "errno")), firstOf(text(dig(data, "error")), "Nigeria Bulk SMS refused the message"))
}
