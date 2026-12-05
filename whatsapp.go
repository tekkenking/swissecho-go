package swissecho

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/httpclient"
)

const whatsAppGateway = "whatsapp"

// sendWhatsAppCloud sends one request per number to the Cloud API's messages
// endpoint.
func sendWhatsAppCloud(ctx context.Context, cfg *Config, out outgoing) ([]Result, error) {
	token, err := required(cfg.WhatsApp.AccessToken, "WHATSAPP_ACCESS_TOKEN", whatsAppGateway)
	if err != nil {
		return nil, err
	}
	endpoint, err := whatsAppEndpoint(cfg.WhatsApp)
	if err != nil {
		return nil, err
	}

	results := make([]Result, 0, len(out.numbers))
	for _, number := range out.numbers {
		result, err := call{
			gateway: whatsAppGateway,
			method:  http.MethodPost,
			url:     endpoint,
			request: httpclient.Timeout(out.timeout).Token(token).JSON(whatsAppBody(cfg.WhatsApp, number, out.text)),
			to:      []string{number},
			read:    readWhatsApp,
		}.deliver(ctx)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}

	return results, nil
}

func whatsAppEndpoint(cfg WhatsAppConfig) (string, error) {
	if cfg.URL != "" {
		return cfg.URL, nil
	}
	id, err := required(cfg.PhoneNumberID, "WHATSAPP_PHONE_NUMBER_ID", whatsAppGateway)
	if err != nil {
		return "", err
	}

	return strings.TrimRight(cfg.Host, "/") + "/" + strings.Trim(cfg.Version, "/") + "/" + id + "/messages", nil
}

// whatsAppBody is free text, or the configured template with the text as its
// one body parameter.
func whatsAppBody(cfg WhatsAppConfig, number, message string) map[string]any {
	body := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                number,
	}
	if cfg.Template == "" {
		body["type"] = "text"
		body["text"] = map[string]any{"preview_url": cfg.PreviewURL, "body": message}

		return body
	}

	parameter := map[string]string{"type": "text", "text": message}
	body["type"] = "template"
	body["template"] = map[string]any{
		"name":       cfg.Template,
		"language":   map[string]string{"code": cfg.TemplateLanguage},
		"components": []any{map[string]any{"type": "body", "parameters": []any{parameter}}},
	}

	return body
}

// readWhatsApp treats an error object as a refusal, with its
// error_data.details added to the message. Otherwise the ID is
// messages[0].id.
func readWhatsApp(status int, body string) verdict {
	v := byStatus(status)
	data := decode(body)
	if data == nil {
		return v
	}
	failure, ok := dig(data, "error").(map[string]any)
	if !ok {
		return byStatusWithID(status, text(dig(data, "messages", 0, "id")))
	}

	message := firstOf(text(failure["message"]), "WhatsApp rejected the message")
	if details := text(dig(failure, "error_data", "details")); details != "" {
		message += " " + details
	}

	return refused(firstOf(text(failure["code"]), v.errorCode), strings.TrimSpace(message))
}
