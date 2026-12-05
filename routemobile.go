package swissecho

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/httpclient"
)

func sendRouteMobile(ctx context.Context, cfg *Config, out outgoing) ([]Result, error) {
	endpoint, err := required(cfg.RouteMobile.URL, "ROUTEMOBILE_URL", "routemobile")
	if err != nil {
		return nil, err
	}
	username, err := required(cfg.RouteMobile.Username, "ROUTEMOBILE_USERNAME", "routemobile")
	if err != nil {
		return nil, err
	}
	password, err := required(cfg.RouteMobile.Password, "ROUTEMOBILE_PASSWORD", "routemobile")
	if err != nil {
		return nil, err
	}
	query := url.Values{
		"username":    {username},
		"password":    {password},
		"type":        {"0"},
		"source":      {out.sender},
		"destination": {strings.Join(out.numbers, ",")},
		"dlr":         {"0"},
		"message":     {out.text},
	}

	return call{
		gateway: "routemobile",
		method:  http.MethodGet,
		url:     endpoint,
		request: httpclient.Timeout(out.timeout).Query(query),
		to:      out.numbers,
		read:    readRouteMobile,
	}.once(ctx)
}

// routeMobileCodes says what each reply code means, from Route Mobile's HTTP
// API guide.
var routeMobileCodes = map[string]string{
	"1702": "Invalid URL or a missing parameter",
	"1703": "Invalid username or password",
	"1704": "Invalid message type",
	"1705": "Invalid message",
	"1706": "Invalid destination",
	"1707": "Invalid source (sender)",
	"1708": "Invalid dlr value",
	"1709": "User validation failed",
	"1710": "Internal error",
	"1715": "Response timeout",
	"1025": "Insufficient credit",
	"1032": "Destination is on the do-not-disturb list",
	"1028": "Rejected as spam",
}

// routeMobilePassing are the codes that sending again may fix.
var routeMobilePassing = map[string]bool{"1710": true, "1715": true}

// readRouteMobile reads a reply of code|number|id items, comma-separated, in
// which 1701 is success. A reply in another shape falls back to the status.
func readRouteMobile(status int, body string) verdict {
	items := strings.FieldsFunc(body, func(r rune) bool { return r == ',' })
	if len(items) == 0 || !isRouteMobileCode(strings.SplitN(strings.TrimSpace(items[0]), "|", 2)[0]) {
		return byStatus(status)
	}

	ids := make([]string, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item) == "" {
			continue
		}
		fields := strings.Split(strings.TrimSpace(item), "|")
		if code := fields[0]; code != "1701" {
			v := refused(code, firstOf(routeMobileCodes[code], "Route Mobile rejected the message with code "+code))
			v.retry = routeMobilePassing[code]

			return v
		}
		if len(fields) > 2 {
			ids = append(ids, fields[2])
		}
	}

	return sent(joinIDs(ids))
}

func isRouteMobileCode(code string) bool {
	if len(code) != 4 {
		return false
	}

	return strings.Trim(code, "0123456789") == ""
}
