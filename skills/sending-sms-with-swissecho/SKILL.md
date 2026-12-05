---
name: sending-sms-with-swissecho
description: Sends SMS and WhatsApp messages from a Laravel for Go application with the swissecho package (github.com/tekkenking/swissecho-go), which routes each message by country ("place") across Termii, Twilio, Vonage, Nigeria Bulk SMS, Route Mobile, SMS Broadcast, TNZ, Montnets, Wirepick, and Meta's WhatsApp Cloud API. Use when adding or changing SMS or WhatsApp notifications, login or one-time codes by text, per-country gateway routing, swissecho configuration or `.env` values, or tests that involve any of these.
---

# Sending SMS and WhatsApp with Swissecho

## 1. Read the Installed README First

This skill covers the patterns and the traps. The swissecho README is the full reference for the exact version this application depends on: every gateway, every environment variable, and the current limits. Find it with:

```sh
sh .agents/skills/sending-sms-with-swissecho/scripts/readme-path.sh
```

Never guess swissecho APIs from the PHP package or the Rust crate of the same name. The Go package is a different API.

## 2. Swissecho or the Built-in `sms` Package?

| Need | Use |
| --- | --- |
| Telnyx only | Laravel's built-in `go.laravel.com/sms` and `sms.Text` |
| Any swissecho gateway, per-country routing, or WhatsApp | `swissecho.SMS` / `swissecho.WhatsApp` in a notification, or `swissecho.SendSMS` / `swissecho.SendWhatsApp` |

If the application already depends on swissecho, use it for every SMS unless the user asks otherwise. `sms.To(..)`, `sms.Text`, `SMS_SENDER`, and `smstest.New` never reach swissecho's gateways, because swissecho is a separate notification channel, not a sender inside the `sms` package.

## 3. Setup

1. `go get github.com/tekkenking/swissecho-go`.
2. Install the package in `bootstrap/app.go`. Import it with the `swissecho` name, because the module path ends in `swissecho-go`:

   ```go
   import swissecho "github.com/tekkenking/swissecho-go"

   return laravel.Options{
   	Packages: []laravel.Package{swissecho.New()},
   	// ...the rest of the existing options
   }
   ```

3. Add the settings to `.env` and `.env.example`. Leave secret values empty in `.env.example`:

   ```ini
   SWISSECHO_ENABLED=false
   SWISSECHO_DEFAULT_PLACE=
   SWISSECHO_SENDER=MyShop
   NIGERIANBULKSMS_USERNAME=
   NIGERIANBULKSMS_PASSWORD=
   ```

   - While `SWISSECHO_ENABLED` is not `true`, nothing is sent. Each message, text included, is written to the log at INFO and reported as sent (`Mocked: true`). Tell the user it must be `true` in production. Otherwise the feature looks finished, nobody receives a text, and one-time codes end up in the logs.
   - Set `SWISSECHO_DEFAULT_PLACE` only when every user without a place of their own is in that one country. A recipient with no place is sent with the default place's dialling code and gateway, so a default of `nga` sends a foreign number written without `+` to Nigeria.
   - Termii, SMS Broadcast, Route Mobile, and Vonage need a sender ID. Without one, swissecho returns an error before it checks `SWISSECHO_ENABLED`, so set the sender on development machines too. Only Termii (`TERMII_SENDER_ID`), Twilio (`TWILIO_FROM`), Vonage (`VONAGE_FROM`), and Route Mobile (`ROUTEMOBILE_SENDER_ID`) have a sender variable of their own; every other gateway uses `SWISSECHO_SENDER` or the message's `Sender`.
   - Each gateway needs its own credentials. Get the variable names from the README's configuration reference; don't invent them.
4. In `tests/tests.go`, add `"SWISSECHO_ENABLED": "false"` to the shared `laraveltest.Env` map. Tests also read `.env`, so without it a developer's `.env` with sending on and real credentials would make tests send real texts. Turn sending on only in the one test that checks a gateway's request, as in section 7; a later `laraveltest.Env` overrides the shared one.

## 4. Notifications (the Usual Path)

Put the notification in the `notifications` package, one file for each. Add the message to `Channels`:

```go
package notifications

import (
	"go.laravel.com/notification"

	swissecho "github.com/tekkenking/swissecho-go"

	"app/models"
)

type LoginCode struct {
	Code string
}

func (n LoginCode) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{Channels: []any{
		swissecho.SMS{Text: "Your login code is " + n.Code},
		swissecho.WhatsApp{Text: "Your login code is " + n.Code},
	}}, nil
}
```

The model says where it receives messages. Give it a `SwissechoRecipient` method for SMS and a `WhatsAppRecipient` method for WhatsApp, next to the model in `models/`. `Place` must be a configured place code such as `nga`, so map however the app stores countries (here, ISO codes in a `Country string` column). Return the empty `swissecho.Recipient{}` to skip the channel for a user with no number or a country you don't send to; never send it with an empty place, which falls back to `SWISSECHO_DEFAULT_PLACE`:

```go
// smsPlaces maps the ISO country codes users are stored with to swissecho places.
var smsPlaces = map[string]string{"NG": "nga", "AU": "aus"}

func (u User) SwissechoRecipient() swissecho.Recipient {
	place, ok := smsPlaces[strings.ToUpper(u.Country)]
	if u.Phone == nil || !ok {
		return swissecho.Recipient{}
	}

	return swissecho.Recipient{Number: *u.Phone, Place: place}
}
```

When users get WhatsApp on the same number, have `WhatsAppRecipient` return `u.SwissechoRecipient()`, so both channels share the one mapping. A notifiable needs a method for every channel its notifications build; a missing one panics and names the interface (`swissecho.Notifiable` or `swissecho.WhatsAppNotifiable`).

Choose between sending and queueing:

- `notification.Queue(r, ...)` keeps the response fast, but the caller never learns about a rejection: it fails on the worker and shows in `queue:failed`. Use it for receipts, alerts, and reminders.
- `notification.Send(r, ...)` waits for the gateway (up to `SWISSECHO_TIMEOUT`, 30 seconds by default) and returns its rejection. Use it when the user is waiting for the text, such as a login code, and show them an error they can act on.

Things to get right:

- A user who is skipped gets nothing, and `Send` still returns nil. When the caller must know that a message went out, such as for a login code, check the user can receive it first and return an error the caller can show.
- A text that costs money per request, such as a login code, needs a rate limit on its route, or it invites SMS-pumping fraud.
- Pass numbers exactly as users typed them (`0803 123 4567`, `+234 803 123 4567`). Swissecho formats each one for its place. Don't strip or prefix numbers yourself, and don't require E.164 as the built-in `sms` package does.
- A gateway's rejection makes `Send` return a `*swissecho.RejectedError` with the gateway's reason, such as `the tnz gateway rejected the message: Invalid token`. Its `Result` field holds the details.
- Add `swissecho.WhatsApp` to a notification only when the app has WhatsApp set up. Once sending is on, a missing `WHATSAPP_ACCESS_TOKEN` makes the whole send return an error, possibly after the SMS already went. The same holds for each SMS gateway's credentials.
- WhatsApp only delivers free text to people who messaged the business in the last 24 hours. For anyone else, set `WHATSAPP_TEMPLATE_NAME` to an approved template, and the text becomes its one body parameter.

## 5. Places and Routing

A place is a short code, such as `nga`, `gha`, `ken`, `aus`, or `nzl` (built in), that carries a dialling code and, optionally, its own gateway. `swissecho.Place` has only those two fields, `PhoneCode` and `Gateway`. Add or change places with a function passed to `swissecho.New`:

```go
swissecho.New(func(cfg *swissecho.Config) {
	cfg.Places["usa"] = swissecho.Place{PhoneCode: "1", Gateway: "twilio"}
	cfg.Places["nga"] = swissecho.Place{PhoneCode: "234", Gateway: "termii"}
})
```

Each choice goes from the most specific setting to the least:

| Choice | Order |
| --- | --- |
| Place | `SMS.Place` → `Recipient.Place` → `SWISSECHO_DEFAULT_PLACE` |
| Gateway | `SMS.Gateway` → the place's gateway → `SWISSECHO_SMS_GATEWAY` (default `termii`) |
| Sender | `SMS.Sender` → `Recipient.Sender` → the gateway's own sender variable → `SWISSECHO_SENDER` |

If the model stores countries some other way (ISO alpha-2 codes, names, dialling codes), map them to the configured place codes in `SwissechoRecipient`. Don't add a place per spelling.

The app refuses to start if `SWISSECHO_SMS_GATEWAY`, a place's gateway, or `SWISSECHO_DEFAULT_PLACE` names something that doesn't exist. Fix the name; don't remove the check.

## 6. Sending Without a Notification

`swissecho.SendSMS(ctx, message, numbers...)` and `swissecho.SendWhatsApp(ctx, message, numbers...)` send immediately and return `[]swissecho.Result`, one per gateway request. A rejection is **not** an error here: it comes back as a result with `Success` false. Always check the results:

```go
results, err := swissecho.SendSMS(r, swissecho.SMS{Text: "Your order has shipped", Place: "aus"}, "0412 345 678")
if err != nil {
	return web.Fail(err)
}
for _, result := range results {
	if !result.Success {
		return web.Fail(fmt.Errorf("%s rejected the SMS: %s", result.Gateway, result.ErrorMessage))
	}
}
```

An error means nothing could be tried: no place, an unknown gateway, a missing credential, or a gateway that couldn't be reached.

## 7. Testing

- **Most tests:** check that the notification was sent, with `notificationtest.New`. The fake records the notification instead of sending it, so nothing reaches swissecho at all:

  ```go
  client := tests.New(t)
  sent := notificationtest.New(client)

  err := notification.Send(client.Context(), notifications.LoginCode{Code: "4821"}, &user)

  sent.AssertSentTo(&user, func(n notificationtest.Sent[notifications.LoginCode]) bool {
  	sms, ok := n.Message[swissecho.SMS]()
  	return ok && sms.Text == "Your login code is 4821"
  })
  ```

- **Checking the request a gateway gets:** turn sending on for that one test with fake credentials, fake the gateway, and call `PreventStrayRequests` so nothing else can reach the network:

  ```go
  client := tests.New(t, laraveltest.Env(map[string]string{
  	"SWISSECHO_ENABLED": "true",
  	"TERMII_API_KEY":    "test-key",
  	"SWISSECHO_SENDER":  "MyShop",
  }))
  http := httpclienttest.New(client).
  	Respond("api.ng.termii.com/*", httpclienttest.JSON(map[string]string{"message_id_str": "301"})).
  	PreventStrayRequests()

  results, err := swissecho.SendSMS(client.Context(), swissecho.SMS{Text: "Hi", Place: "nga", Gateway: "termii"}, "08031234567")
  if err != nil || !results[0].Success {
  	t.Fatalf("got %v %+v", err, results)
  }

  http.AssertSent(func(req *httpclienttest.Request) bool {
  	return fmt.Sprint(req.Data()["to"]) == "[2348031234567]"
  })
  ```

- Fake each gateway with the reply shapes in the README's "Gateway replies" table. That table also says where each gateway puts the number and text. For the GET gateways (Nigeria Bulk SMS, Route Mobile, Wirepick) they are in the URL's query string, so check `req.URL`, not `req.Data()`.
- Fake a rejection with the gateway's own error shape. A 2xx reply that isn't a known error counts as accepted, so an empty or wrong fake makes a test pass when it shouldn't.
- `smstest.New` doesn't see swissecho messages; use the notification or HTTP fakes above.
- Never put real credentials in tests or fixtures.

## 8. Limits to Tell the User About

- No voice calls, delivery-report webhooks, or after-send event yet.
- A notification goes to one number per user. To send one message to several numbers, use `swissecho.SendSMS`.
- Queued notifications retry server errors, timeouts, and rate limits, but not other rejections, including a gateway's `200` reply with an error in the body. Those fail at once and show in `queue:failed`.

Don't promise features beyond these. Check the README's Limits section for the installed version.
