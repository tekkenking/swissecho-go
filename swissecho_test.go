package swissecho_test

import (
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"

	swissecho "github.com/tekkenking/swissecho-go"
)

type user struct {
	Phone   string
	Country string
}

func (u *user) SwissechoRecipient() swissecho.Recipient {
	return swissecho.Recipient{Number: u.Phone, Place: u.Country}
}

func (u *user) WhatsAppRecipient() swissecho.Recipient {
	return swissecho.Recipient{Number: u.Phone, Place: u.Country}
}

type loginCode struct {
	Code string
}

func (n loginCode) Messages(*user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{
		swissecho.SMS{Text: "Your login code is " + n.Code},
	}}, nil
}

// newApp builds a test application with swissecho installed, and these
// variables over sending turned off.
func newApp(t *testing.T, env map[string]string, configure ...func(*swissecho.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{swissecho.New(configure...)},
	}, laraveltest.Env(env))
}

// live is env with sending turned on.
func live(env map[string]string) map[string]string {
	env = maps.Clone(env)
	env["SWISSECHO_ENABLED"] = "true"

	return env
}

var nigeriaBulkSMS = map[string]string{
	"NIGERIANBULKSMS_USERNAME": "shop",
	"NIGERIANBULKSMS_PASSWORD": "p@ss word",
}

func TestMessagesAreOnlyLoggedUntilSendingIsTurnedOn(t *testing.T) {
	client := newApp(t, nigeriaBulkSMS)
	http := httpclienttest.New(client).PreventStrayRequests()

	results, err := swissecho.SendSMS(client.Context(), swissecho.SMS{Text: "Hi", Place: "nga"}, "0803 123 4567")

	must(t, err)
	if len(results) != 1 || !results[0].Mocked || !results[0].Success || results[0].To[0] != "2348031234567" {
		t.Fatalf("results: %+v", results)
	}
	http.AssertNothingSent()
}

func TestTermiiGetsTheNumbersInInternationalForm(t *testing.T) {
	client := newApp(t, live(map[string]string{"TERMII_API_KEY": "test-key", "SWISSECHO_SENDER": "MyShop"}))
	http := httpclienttest.New(client).
		Respond("api.ng.termii.com/*", httpclienttest.JSON(map[string]string{"message_id_str": "301"})).
		PreventStrayRequests()

	results, err := swissecho.SendSMS(client.Context(), swissecho.SMS{Text: "Hi", Place: "nga", Gateway: "termii"}, "0803 123 4567", "+234 809 765 4321")

	must(t, err)
	if results[0].MessageID != "301" || results[0].Mocked {
		t.Fatalf("results: %+v", results)
	}
	http.AssertSent(func(req *httpclienttest.Request) bool {
		data := req.Data()
		return fmt.Sprint(data["to"]) == "[2348031234567 2348097654321]" && data["from"] == "MyShop" && data["api_key"] == "test-key"
	})
}

func TestEachPlaceSendsThroughItsGateway(t *testing.T) {
	env := live(nigeriaBulkSMS)
	env["SMSBRC_DOTCOM_DOT_AU_USERNAME"] = "shop"
	env["SMSBRC_DOTCOM_DOT_AU_PASSWORD"] = "secret"
	env["SWISSECHO_SENDER"] = "MyShop"
	client := newApp(t, env)
	http := httpclienttest.New(client).
		Respond("portal.nigeriabulksms.com/*", httpclienttest.JSON(map[string]any{"status": "OK"})).
		Respond("api.smsbroadcast.com.au/*", httpclienttest.Text("OK: 61412345678: 2942263")).
		PreventStrayRequests()

	_, err := swissecho.SendSMS(client.Context(), swissecho.SMS{Text: "Hi", Place: "nga"}, "08031234567")
	must(t, err)
	_, err = swissecho.SendSMS(client.Context(), swissecho.SMS{Text: "G'day", Place: "aus"}, "0412 345 678")
	must(t, err)

	http.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "nigeriabulksms") && strings.Contains(req.URL, "mobiles=2348031234567")
	})
	http.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "smsbroadcast") && req.Data()["to"] == "61412345678" && req.Data()["message"] == "G'day"
	})
}

func TestApplicationsCanAddPlacesInCode(t *testing.T) {
	env := live(map[string]string{"TWILIO_ACCOUNT_SID": "AC123", "TWILIO_AUTH_TOKEN": "token", "TWILIO_FROM": "+15005550006"})
	client := newApp(t, env, func(cfg *swissecho.Config) {
		cfg.Places["USA"] = swissecho.Place{PhoneCode: "1", Gateway: "twilio"}
	})
	http := httpclienttest.New(client).
		Respond("api.twilio.com/*", httpclienttest.JSON(map[string]string{"sid": "SM1"}).WithStatus(201)).
		PreventStrayRequests()

	results, err := swissecho.SendSMS(client.Context(), swissecho.SMS{Text: "Hi", Place: "usa"}, "(212) 555-0123")

	must(t, err)
	if results[0].MessageID != "SM1" {
		t.Fatalf("results: %+v", results)
	}
	http.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "/Accounts/AC123/Messages.json") &&
			req.Data()["To"] == "+12125550123" && req.Data()["From"] == "+15005550006" &&
			strings.HasPrefix(req.Header.Get("Authorization"), "Basic ")
	})
}

func TestAGatewayThatNeedsASenderSaysSoBeforeAnythingElse(t *testing.T) {
	client := newApp(t, map[string]string{"SWISSECHO_DEFAULT_PLACE": "nga"})

	_, err := swissecho.SendSMS(client.Context(), swissecho.SMS{Text: "Hi", Gateway: "termii"}, "08031234567")

	if err == nil || !strings.Contains(err.Error(), "needs a sender ID") {
		t.Fatalf("got %v, want an error about the sender ID", err)
	}
}

func TestAMessageNeedsAPlace(t *testing.T) {
	client := newApp(t, nil)

	_, err := swissecho.SendSMS(client.Context(), swissecho.SMS{Text: "Hi"}, "08031234567")

	if err == nil || !strings.Contains(err.Error(), "set SWISSECHO_DEFAULT_PLACE") {
		t.Fatalf("got %v, want an error asking for a place", err)
	}
}

func TestAnUnreachableGatewayIsAnError(t *testing.T) {
	client := newApp(t, live(nigeriaBulkSMS))
	httpclienttest.New(client).Respond("portal.nigeriabulksms.com/*", httpclienttest.FailedConnection())

	_, err := swissecho.SendSMS(client.Context(), swissecho.SMS{Text: "Hi", Place: "nga"}, "08031234567")

	if err == nil || !strings.Contains(err.Error(), "couldn't reach the nigerianbulksms gateway") {
		t.Fatalf("got %v, want a connection error", err)
	}
}

func TestBadSettingsStopTheApplication(t *testing.T) {
	cases := map[string]map[string]string{
		"SWISSECHO_SMS_GATEWAY names the gateway \"nope\"": {"SWISSECHO_SMS_GATEWAY": "nope"},
		"SWISSECHO_DEFAULT_PLACE is \"atlantis\"":          {"SWISSECHO_DEFAULT_PLACE": "atlantis"},
		"SWISSECHO_TIMEOUT":                                {"SWISSECHO_TIMEOUT": "soon"},
	}
	for want, env := range cases {
		_, err := laravel.New(laravel.Options{
			Config:   laraveltest.Config(),
			Env:      config.NewEnv(env),
			Packages: []laravel.Package{swissecho.New()},
		})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("with %v: got %v, want an error containing %q", env, err, want)
		}
	}
}

func TestNotificationsGoThroughThePlacesGateway(t *testing.T) {
	client := newApp(t, live(nigeriaBulkSMS))
	http := httpclienttest.New(client).
		Respond("portal.nigeriabulksms.com/*", httpclienttest.JSON(map[string]any{"status": "OK"})).
		PreventStrayRequests()

	err := notification.Send(client.Context(), loginCode{Code: "4821"}, &user{Phone: "0803 123 4567", Country: "nga"})

	must(t, err)
	http.AssertSent(func(req *httpclienttest.Request) bool {
		return strings.Contains(req.URL, "mobiles=2348031234567") && strings.Contains(req.URL, "Your+login+code+is+4821")
	})
}

func TestARefusalIsAnErrorTheQueueWontRetry(t *testing.T) {
	client := newApp(t, live(nigeriaBulkSMS))
	httpclienttest.New(client).
		Respond("portal.nigeriabulksms.com/*", httpclienttest.JSON(map[string]string{"error": "Login denied.", "errno": "103"}))

	err := notification.Send(client.Context(), loginCode{Code: "4821"}, &user{Phone: "08031234567", Country: "nga"})

	var rejected *swissecho.RejectedError
	if !errors.As(err, &rejected) || !rejected.Permanent() || rejected.Result.ErrorCode != "103" {
		t.Fatalf("got %v, want a permanent rejection with code 103", err)
	}
	if !strings.Contains(err.Error(), "the nigerianbulksms gateway rejected the message: Login denied.") {
		t.Fatalf("got %q", err)
	}
	if code, summary := rejected.TraceSummary(); code != "103" || strings.Contains(summary, "Login") {
		t.Fatalf("the trace summary should leave out the gateway's message: %q %q", code, summary)
	}
}

func TestAServerErrorIsLeftForTheQueueToRetry(t *testing.T) {
	client := newApp(t, live(nigeriaBulkSMS))
	httpclienttest.New(client).Respond("portal.nigeriabulksms.com/*", httpclienttest.Status(503))

	err := notification.Send(client.Context(), loginCode{Code: "4821"}, &user{Phone: "08031234567", Country: "nga"})

	var rejected *swissecho.RejectedError
	if !errors.As(err, &rejected) || rejected.Permanent() || !rejected.Result.Retryable {
		t.Fatalf("got %v, want a rejection the queue retries", err)
	}
}

func TestSetupMistakesAreNotRetried(t *testing.T) {
	client := newApp(t, live(map[string]string{"SWISSECHO_SENDER": "MyShop"}))

	err := notification.Send(client.Context(), loginCode{Code: "4821"}, &user{Phone: "08031234567", Country: "nga"})

	var permanent interface{ Permanent() bool }
	if !errors.As(err, &permanent) || !permanent.Permanent() || !strings.Contains(err.Error(), "set NIGERIANBULKSMS_USERNAME") {
		t.Fatalf("got %v, want a permanent error naming the missing setting", err)
	}
}

func TestAUserWithNoNumberIsSkipped(t *testing.T) {
	client := newApp(t, live(nigeriaBulkSMS))
	http := httpclienttest.New(client).PreventStrayRequests()

	err := notification.Send(client.Context(), loginCode{Code: "4821"}, &user{Country: "nga"})

	must(t, err)
	http.AssertNothingSent()
}

func TestQueuedNotificationsAreSent(t *testing.T) {
	client := newApp(t, live(nigeriaBulkSMS))
	http := httpclienttest.New(client).
		Respond("portal.nigeriabulksms.com/*", httpclienttest.JSON(map[string]any{"status": "OK"})).
		PreventStrayRequests()

	err := notification.Queue(client.Context(), loginCode{Code: "4821"}, &user{Phone: "08031234567", Country: "nga"})

	must(t, err)
	http.AssertSentCount(1)
}

func TestTheNotificationFakeRecordsTheSMS(t *testing.T) {
	client := newApp(t, nil)
	sent := notificationtest.New(client)
	ada := &user{Phone: "08031234567", Country: "nga"}

	must(t, notification.Send(client.Context(), loginCode{Code: "4821"}, ada))

	sent.AssertSentTo(ada, func(n notificationtest.Sent[loginCode]) bool {
		sms, ok := n.Message[swissecho.SMS]()
		return ok && sms.Text == "Your login code is 4821"
	})
}

func TestAnEmptyMessageFailsWhereItIsSent(t *testing.T) {
	client := newApp(t, nil)

	err := notification.Send(client.Context(), loginCode{}, &user{Phone: "08031234567", Country: "nga"})
	if err != nil {
		t.Fatalf("a code is part of the text, so the text isn't empty: %v", err)
	}

	err = notification.Send(client.Context(), emptyText{}, &user{Phone: "08031234567", Country: "nga"})
	if err == nil || !strings.Contains(err.Error(), "the message has no text") {
		t.Fatalf("got %v, want an error about the empty text", err)
	}
}

type emptyText struct{}

func (emptyText) Messages(*user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{swissecho.SMS{Text: "  "}}}, nil
}

func TestWhatsAppSendsTheTemplateWhenOneIsSet(t *testing.T) {
	client := newApp(t, live(map[string]string{
		"WHATSAPP_ACCESS_TOKEN":    "token",
		"WHATSAPP_PHONE_NUMBER_ID": "1055",
		"WHATSAPP_TEMPLATE_NAME":   "login_code",
	}))
	http := httpclienttest.New(client).
		Respond("graph.facebook.com/*", httpclienttest.JSON(map[string]any{"messages": []map[string]string{{"id": "wamid.1"}}})).
		PreventStrayRequests()

	results, err := swissecho.SendWhatsApp(client.Context(), swissecho.WhatsApp{Text: "4821", Place: "nga"}, "08031234567")

	must(t, err)
	if results[0].MessageID != "wamid.1" {
		t.Fatalf("results: %+v", results)
	}
	http.AssertSent(func(req *httpclienttest.Request) bool {
		body := req.Data()
		template, _ := body["template"].(map[string]any)
		return req.URL == "https://graph.facebook.com/v21.0/1055/messages" &&
			req.HasHeader("Authorization", "Bearer token") &&
			body["to"] == "2348031234567" && body["type"] == "template" && template["name"] == "login_code" &&
			strings.Contains(string(req.Body), `"text":"4821"`)
	})
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
