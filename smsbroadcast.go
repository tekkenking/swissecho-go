package swissecho

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/httpclient"
	"go.laravel.com/str"
)

func sendSMSBroadcast(ctx context.Context, cfg *Config, out outgoing) ([]Result, error) {
	username, err := required(cfg.SMSBroadcast.Username, "SMSBRC_DOTCOM_DOT_AU_USERNAME", "smsbroadcast")
	if err != nil {
		return nil, err
	}
	password, err := required(cfg.SMSBroadcast.Password, "SMSBRC_DOTCOM_DOT_AU_PASSWORD", "smsbroadcast")
	if err != nil {
		return nil, err
	}
	form := url.Values{
		"username": {username},
		"password": {password},
		"to":       {strings.Join(out.numbers, ",")},
		"from":     {out.sender},
		"message":  {out.text},
		"ref":      {str.Random(10)},
	}

	return call{
		gateway: "smsbroadcast",
		method:  http.MethodPost,
		url:     cfg.SMSBroadcast.URL,
		request: httpclient.Timeout(out.timeout).Form(form),
		to:      out.numbers,
		read:    readSMSBroadcast,
	}.once(ctx)
}

// readSMSBroadcast reads a line per number, OK:number:id or BAD:number:reason,
// or one ERROR:reason line for the whole request.
func readSMSBroadcast(status int, body string) verdict {
	var lines []string
	for line := range strings.Lines(body) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 || !strings.Contains(lines[0], ":") || !slices.Contains([]string{"OK", "BAD", "ERROR"}, smsBroadcastKind(lines[0])) {
		return byStatus(status)
	}

	ids := make([]string, 0, len(lines))
	for _, line := range lines {
		fields := strings.SplitN(line, ":", 3)
		switch smsBroadcastKind(line) {
		case "ERROR":
			_, reason, _ := strings.Cut(line, ":")

			return refused("", strings.TrimSpace(reason))
		case "BAD":
			return refused("", firstOf(field(fields, 2), "SMS Broadcast rejected the number"))
		default:
			ids = append(ids, field(fields, 2))
		}
	}

	return sent(joinIDs(ids))
}

func smsBroadcastKind(line string) string {
	kind, _, _ := strings.Cut(line, ":")

	return strings.ToUpper(strings.TrimSpace(kind))
}

// field returns fields[i] trimmed, or "".
func field(fields []string, i int) string {
	if i >= len(fields) {
		return ""
	}

	return strings.TrimSpace(fields[i])
}
