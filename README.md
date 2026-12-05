# Swissecho for Laravel Go

SMS and WhatsApp notifications for [Laravel Go](https://github.com/laravel/go), routed per country.

Each message has a **place**, such as `nga` or `aus`. The place picks the gateway and the dialling code. That lets one app send Nigerian numbers through Nigeria Bulk SMS, Australian numbers through SMS Broadcast, and US numbers through Twilio, all from the same notification.

This is a port of the [Swissecho Laravel package](https://github.com/tekkenking/swissecho), and a sibling of [swissecho for Laravel Rust](https://github.com/tekkenking/swissecho-rust). It reads the same environment variables, so an existing `.env` carries over.

## Gateways

| Gateway | Name | Countries it suits | Request |
| --- | --- | --- | --- |
| [Termii](https://developers.termii.com/messaging-api) | `termii` | Nigeria and Africa | JSON |
| [Twilio](https://www.twilio.com/docs/messaging/api/message-resource) | `twilio` | Worldwide | Form, one request per number |
| [Vonage](https://developer.vonage.com/en/api/sms) | `vonage` | Worldwide | Form, one request per number |
| [Nigeria Bulk SMS](https://nigeriabulksms.com/sms-gateway-api-in-nigeria/) | `nigerianbulksms` | Nigeria | GET |
| [Route Mobile](https://www.routemobile.com/) | `routemobile` | Worldwide | GET |
| [SMS Broadcast](https://www.smsbroadcast.com.au/) | `smsbroadcast` | Australia | Form |
| [TNZ](https://www.tnz.co.nz/Docs/RESTAPI/) | `tnz` | New Zealand | JSON, v3 API |
| [Montnets](https://www.montnets.com/) | `montnets` | China and Asia | JSON |
| [Wirepick](https://www.wirepick.com/) | `wirepick` | Ghana, Kenya | GET |

WhatsApp goes through Meta's own [Cloud API](https://developers.facebook.com/docs/whatsapp/cloud-api/), not a reseller.

## Installation

Swissecho needs Go 1.27 and Laravel Go (`go.laravel.com`) 0.2 or later.

```shell
go get github.com/tekkenking/swissecho-go
```

Add the package to `Packages` in `bootstrap/app.go`:

```go
import swissecho "github.com/tekkenking/swissecho-go"

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{swissecho.New()},
		// ...
	}
}
```

Then turn it on and choose a default place in `.env`:

```ini
SWISSECHO_ENABLED=true
SWISSECHO_DEFAULT_PLACE=nga
SWISSECHO_SENDER=MyShop
```

Until `SWISSECHO_ENABLED` is `true`, nothing is sent. Each message, text included, is written to the log at INFO instead and reported as sent, which is what you want on a development machine. Make sure it is `true` in production, or one-time codes end up in your logs instead of on phones.

Set `SWISSECHO_DEFAULT_PLACE` only when every user without a place of their own is in that one country. A number with no place is sent with the default place's dialling code and gateway.

## Sending a notification

Add a `swissecho.SMS` to the notification's `Channels`:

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
	}}, nil
}
```

The model says where it receives SMS with a `SwissechoRecipient` method. A recipient with no number skips the channel for that user, without an error:

```go
func (u User) SwissechoRecipient() swissecho.Recipient {
	if u.Phone == nil {
		return swissecho.Recipient{}
	}

	return swissecho.Recipient{Number: *u.Phone, Place: u.Country}
}
```

`Place` must be a configured place code, such as `nga`. If you store countries another way, such as ISO codes (`NG`), map them here, and return the empty `swissecho.Recipient{}` for a country you don't send to.

Then send or queue it as you would any notification:

```go
err := notification.Queue(r, notifications.LoginCode{Code: "4821"}, &user)
```

Numbers can be written the way users type them: `0803 123 4567`, `(0803) 123-4567` or `+234 803 123 4567`. Swissecho formats each one with the place's dialling code, using libphonenumber's rules for each country. A number written with `+` keeps its own country code. You don't need to store numbers in E.164 form, as Laravel Go's built-in SMS asks.

If the gateway rejects the message, the send fails with the gateway's reason, for example `the tnz gateway rejected the message: Invalid token`. The error is a `*swissecho.RejectedError`, whose `Result` holds the details.

## WhatsApp

Add a `swissecho.WhatsApp` message, and give the model a `WhatsAppRecipient` method that works like `SwissechoRecipient`. The place still supplies the dialling code:

```go
swissecho.WhatsApp{Text: "Your login code is " + n.Code}
```

```ini
WHATSAPP_ACCESS_TOKEN=
WHATSAPP_PHONE_NUMBER_ID=
```

WhatsApp only delivers free text to someone who has messaged you in the last 24 hours. To reach anyone else, set an approved template. Every message then goes out as that template, with the text as its one body parameter:

```ini
WHATSAPP_TEMPLATE_NAME=login_code
WHATSAPP_TEMPLATE_LANGUAGE=en_US
```

## Places

A place has a dialling code and, optionally, its own gateway. These come built in, the same as the PHP package:

| Place | Dialling code | Gateway |
| --- | --- | --- |
| `nga` | 234 | `nigerianbulksms` |
| `gha` | 233 | `wirepick` |
| `ken` | 254 | `wirepick` |
| `aus` | 61 | `smsbroadcast` |
| `nzl` | 64 | `tnz` |

Add, change or remove places by passing a function to `swissecho.New`:

```go
swissecho.New(func(cfg *swissecho.Config) {
	cfg.Places["usa"] = swissecho.Place{PhoneCode: "1", Gateway: "twilio"}
	cfg.Places["nga"] = swissecho.Place{PhoneCode: "234", Gateway: "termii"}
	delete(cfg.Places, "ken")
})
```

The same function can change any other setting in `swissecho.Config`. A place with no gateway uses `SWISSECHO_SMS_GATEWAY`, which defaults to `termii`.

Each choice is made from the most specific setting down:

| | First | Then | Then | Last |
| --- | --- | --- | --- | --- |
| Place | the message's `Place` | the recipient's `Place` | `SWISSECHO_DEFAULT_PLACE` | an error that lists the places |
| Gateway | the message's `Gateway` | the place's gateway | `SWISSECHO_SMS_GATEWAY` | |
| Sender | the message's `Sender` | the recipient's `Sender` | the gateway's own sender, such as `TERMII_SENDER_ID` | `SWISSECHO_SENDER` |

The app refuses to start if `SWISSECHO_SMS_GATEWAY`, a place's gateway, or `SWISSECHO_DEFAULT_PLACE` names something that doesn't exist. That way a typo shows up when you deploy, not on the first message.

## Sending without a notification

`swissecho.SendSMS` and `swissecho.SendWhatsApp` send straight away, to one or more numbers, and give you each gateway request's result:

```go
results, err := swissecho.SendSMS(r, swissecho.SMS{Text: "Your order has shipped", Place: "aus"}, "0412 345 678")
if err != nil {
	return web.Fail(err)
}

for _, result := range results {
	if !result.Success {
		slog.WarnContext(r, "SMS rejected", "gateway", result.Gateway, "reason", result.ErrorMessage)
	}
}
```

`swissecho.Result` has the same fields for every gateway:

| Field | Holds |
| --- | --- |
| `Success` | Whether the gateway accepted the message |
| `MessageID` | The gateway's ID for it, comma-separated when it gave one per number |
| `ErrorCode`, `ErrorMessage` | The gateway's own code and reason, or the HTTP status |
| `Retryable` | Whether sending again may succeed, as after a server error, a timeout or a rate limit |
| `Status` | The HTTP status, or `0` while not live |
| `Response` | The gateway's reply as it came |
| `To` | The numbers, as the gateway received them |
| `Gateway` | The gateway's name |
| `Mocked` | `true` when `SWISSECHO_ENABLED` is off and the message was only logged |

A rejection is a result with `Success` set to `false`, not an error. These functions return an error only when nothing could be tried: no place, an unknown gateway, a missing setting, or a gateway that couldn't be reached.

Gateways that take several numbers in one request (all except Twilio, Vonage and WhatsApp) give one result for the whole request. The others give one result per number.

## Gateway replies

Each gateway answers in its own way. This is how swissecho reads each one, and where each request carries the number and the text, which you need when you fake a gateway in tests:

| Gateway | Number and text go in | Accepted | Rejected |
| --- | --- | --- | --- |
| `termii` | JSON `to` (a list) and `sms` | 2xx, ID in `message_id_str` | 4xx or 5xx, reason in `message` |
| `twilio` | Form `To` and `Body` | 2xx, ID in `sid` | 4xx or 5xx, with `code` and `message` |
| `vonage` | Form `to` and `text` | Every `messages[].status` is `"0"` | Any other status, reason in `error-text` |
| `nigerianbulksms` | Query string `mobiles` and `message` | `{"status":"OK",...}` | `{"error":"Login denied.","errno":"103"}`, even with a 200 |
| `routemobile` | Query string `destination` and `message` | `1701\|number\|id` for each number | Any other four-digit code, such as `1032` |
| `smsbroadcast` | Form `to` and `message` | `OK: number: id` lines | `BAD:number:reason` or `ERROR: reason` |
| `tnz` | JSON `Destinations[].ToNumber` and `Message` | 2xx, ID in `MessageID` | `"Result":"Failed"` or `"Unauthorized"`, reason in `ErrorMessage` |
| `montnets` | JSON `mobile` and `content` | `"result":0`, ID in `msgid` | Any other `result`, reason in `desc` |
| `wirepick` | Query string `phone` and `text` | 2xx | 4xx or 5xx |
| `whatsapp` | JSON `to`, and `text.body` or the template's parameter | 2xx, ID in `messages[0].id` | An `error` object |

Any other 2xx reply counts as accepted, as in the PHP package. In tests, fake a rejection with the gateway's own error shape, not an empty body.

Nigeria Bulk SMS, Route Mobile and Wirepick take the username and password in the query string, because their APIs are built that way. Keep that in mind if a proxy in front of your app logs full request URLs.

## Queued notifications and retries

Queued notifications work as they do for Laravel Go's own channels. When a gateway rejects a message, the worker decides whether to try again:

- **Retried:** a server error (5xx), a timeout (408), a conflict (409), a rate limit (429), a gateway that couldn't be reached, and Route Mobile's own "internal error" and "response timeout" codes.
- **Not retried:** every other rejection, including the ones a gateway sends back as `200` with an error in the body, such as Nigeria Bulk SMS's `Login denied.`. The job fails straight away and shows in `queue:failed`, so you can fix the cause and run `queue:retry`.
- **Not retried:** a setup mistake, such as a missing credential or a place that isn't configured.

## Testing

In tests, `notificationtest.New` records swissecho messages like any other channel:

```go
client := tests.New(t)
sent := notificationtest.New(client)

err := notification.Send(client.Context(), notifications.LoginCode{Code: "4821"}, &user)

sent.AssertSentTo(&user, func(n notificationtest.Sent[notifications.LoginCode]) bool {
	sms, ok := n.Message[swissecho.SMS]()
	return ok && sms.Text == "Your login code is 4821"
})
```

To test the request a gateway gets, turn sending on in the test app with fake credentials, and fake the HTTP client:

```go
client := tests.New(t, laraveltest.Env(map[string]string{
	"SWISSECHO_ENABLED": "true",
	"TERMII_API_KEY":    "test-key",
	"SWISSECHO_SENDER":  "MyShop",
}))
http := httpclienttest.New(client).
	Respond("api.ng.termii.com/*", httpclienttest.JSON(map[string]string{"message_id_str": "301"})).
	PreventStrayRequests()

_, err := swissecho.SendSMS(client.Context(), swissecho.SMS{Text: "Hi", Place: "nga", Gateway: "termii"}, "08031234567")

http.AssertSent(func(req *httpclienttest.Request) bool {
	return fmt.Sprint(req.Data()["to"]) == "[2348031234567]"
})
```

`PreventStrayRequests` makes any request you didn't fake fail, so a test can never reach a real gateway. For the gateways that use GET, the number is in the URL, so check `req.URL` rather than `req.Data()`:

```go
http.AssertSent(func(req *httpclienttest.Request) bool {
	return strings.Contains(req.URL, "mobiles=2348031234567")
})
```

Tests read your `.env` too, so add `"SWISSECHO_ENABLED": "false"` to the shared settings in `tests/tests.go`. A test that turns sending on with its own `laraveltest.Env` still wins over it.

## Coding agents

New Laravel Go apps give coding agents skills in `.agents/skills/`. Swissecho ships one too. It teaches an agent:

- to use swissecho instead of the built-in `sms` package;
- to set up places and `.env`;
- to write tests that can't send a real message;
- not to promise features swissecho doesn't have yet.

Copy it from the version you installed, from the app's root:

```shell
cp -R "$(go list -m -f '{{.Dir}}' github.com/tekkenking/swissecho-go)/skills/sending-sms-with-swissecho" .agents/skills/ && chmod -R u+w .agents/skills/sending-sms-with-swissecho
```

Copy it again after you upgrade swissecho, so the skill matches the new version.

## Configuration reference

| Variable | Default | Means |
| --- | --- | --- |
| `SWISSECHO_ENABLED` | `false` | Send for real; off, log instead |
| `SWISSECHO_SENDER` | | The sender when nothing else names one |
| `SWISSECHO_SMS_GATEWAY` | `termii` | The gateway for a place that names none |
| `SWISSECHO_DEFAULT_PLACE` | | The place when the message and recipient name none |
| `SWISSECHO_TIMEOUT` | `30` | Seconds to wait for a gateway |
| `TERMII_API_KEY`, `TERMII_SENDER_ID` | | |
| `TERMII_URL` | `https://api.ng.termii.com/api/sms/send` | Termii gives each account a base URL; use yours |
| `TERMII_CHANNEL` | `dnd` | `dnd`, `generic` or `whatsapp` |
| `TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN` | | |
| `TWILIO_FROM` | | A Twilio number to send from |
| `TWILIO_MESSAGING_SERVICE_SID` | | Used instead of `TWILIO_FROM`, unless the message or recipient names a sender |
| `VONAGE_API_KEY`, `VONAGE_API_SECRET`, `VONAGE_FROM` | | `VONAGE_FROM` or a sender is required |
| `NIGERIANBULKSMS_USERNAME`, `NIGERIANBULKSMS_PASSWORD` | | |
| `NIGERIANBULKSMS_URL` | `https://portal.nigeriabulksms.com/api/` | |
| `ROUTEMOBILE_URL`, `ROUTEMOBILE_USERNAME`, `ROUTEMOBILE_PASSWORD`, `ROUTEMOBILE_SENDER_ID` | | Route Mobile gives each account its own URL |
| `SMSBRC_DOTCOM_DOT_AU_USERNAME`, `SMSBRC_DOTCOM_DOT_AU_PASSWORD` | | |
| `SMSBRC_DOTCOM_DOT_AU_URL` | `https://api.smsbroadcast.com.au/api-adv.php` | |
| `TNZ_AUTH_TOKEN` (or `TNZ_API_KEY`) | | The v3 JWT token from the TNZ dashboard |
| `TNZ_URL` | `https://api.tnz.co.nz/api/v3.00/sms` | |
| `MONTNETS_SMS_URL`, `MONTNETS_SMS_USERNAME`, `MONTNETS_SMS_PASSWORD` | | |
| `WIREPICK_SMS_URL`, `WIREPICK_SMS_CLIENT`, `WIREPICK_SMS_PASSWORD`, `WIREPICK_SMS_AFFILIATE` | | |
| `WHATSAPP_ACCESS_TOKEN`, `WHATSAPP_PHONE_NUMBER_ID` | | |
| `WHATSAPP_CLOUD_HOST` | `https://graph.facebook.com` | |
| `WHATSAPP_CLOUD_API_VERSION` | `v21.0` | |
| `WHATSAPP_CLOUD_URL` | | A full URL, to pin a proxy |
| `WHATSAPP_PREVIEW_URL` | `false` | Show a preview card for a link |
| `WHATSAPP_TEMPLATE_NAME`, `WHATSAPP_TEMPLATE_LANGUAGE` | `en_US` for the language | See [WhatsApp](#whatsapp) |

Termii, SMS Broadcast, Route Mobile and Vonage reject a message with no sender. For these, swissecho stops before sending and says which variable to set, even while `SWISSECHO_ENABLED` is off. Only Termii, Twilio, Vonage and Route Mobile have a sender variable of their own; every other gateway uses `SWISSECHO_SENDER` or the message's `Sender`.

## Limits

These are the gaps in 0.1. They are listed so you can plan around them:

- **No voice calls, delivery-report webhooks, or after-send event yet.** The PHP package has all three.
- **One number per user in a notification.** `Recipient` holds one number. To send one message to several numbers at once, use `swissecho.SendSMS`.
- **Swissecho is a channel beside Laravel Go's built-in `sms` package, not a sender inside it.** Laravel Go registers only its own SMS senders, so `sms.To(..)` doesn't reach these gateways; use `swissecho.SendSMS` instead.
- **Tested against each provider's documented request and reply formats.** Every gateway is tested that way, and the package has been run in a Laravel Go app with a real database queue and worker. No live provider account has been used yet, so please open an issue if a provider replies differently.

## License

MIT
