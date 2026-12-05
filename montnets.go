package swissecho

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"
)

func sendMontnets(ctx context.Context, cfg *Config, out outgoing) ([]Result, error) {
	endpoint, err := required(cfg.Montnets.URL, "MONTNETS_SMS_URL", "montnets")
	if err != nil {
		return nil, err
	}
	username, err := required(cfg.Montnets.Username, "MONTNETS_SMS_USERNAME", "montnets")
	if err != nil {
		return nil, err
	}
	password, err := required(cfg.Montnets.Password, "MONTNETS_SMS_PASSWORD", "montnets")
	if err != nil {
		return nil, err
	}
	timestamp := date.Now(ctx).Format("0102150405")
	body := map[string]any{
		"userid":    username,
		"pwd":       montnetsPassword(username, password, timestamp),
		"content":   out.text,
		"exno":      out.sender,
		"mobile":    strings.Join(out.numbers, ","),
		"timestamp": timestamp,
	}

	return call{
		gateway: "montnets",
		method:  http.MethodPost,
		url:     endpoint,
		request: httpclient.Timeout(out.timeout).JSON(body),
		to:      out.numbers,
		read:    readMontnets,
	}.once(ctx)
}

// montnetsPassword is the md5 of the uppercased user ID, eight zeros, the
// password, and the MMDDhhmmss timestamp, as Montnets signs requests.
func montnetsPassword(username, password, timestamp string) string {
	sum := md5.Sum([]byte(strings.ToUpper(username) + "00000000" + password + timestamp))

	return hex.EncodeToString(sum[:])
}

// readMontnets treats a result of 0 as success, with the ID in msgid, and any
// other result as a refusal.
func readMontnets(status int, body string) verdict {
	data := decode(body)
	if dig(data, "result") == nil {
		return byStatus(status)
	}
	result := text(dig(data, "result"))
	if result != "0" {
		return refused(result, firstOf(text(dig(data, "desc")), "Montnets rejected the message with result "+result))
	}

	return sent(text(dig(data, "msgid")))
}
