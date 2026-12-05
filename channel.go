package swissecho

import (
	"context"
	"strings"

	"go.laravel.com/notification"
)

// Notifiable receives SMS notifications. Its SwissechoRecipient method gives
// the number, and optionally the place and sender; a recipient with no number
// skips the channel for that notifiable:
//
//	func (u User) SwissechoRecipient() swissecho.Recipient {
//		return swissecho.Recipient{Number: u.Phone, Place: u.Country}
//	}
type Notifiable interface {
	SwissechoRecipient() Recipient
}

// WhatsAppNotifiable receives WhatsApp notifications, as [Notifiable] receives
// SMS.
type WhatsAppNotifiable interface {
	WhatsAppRecipient() Recipient
}

// SMSChannel sends an [SMS] in a notification's Channels through the gateway
// its place names. [Swissecho.Register] adds it to the application.
var SMSChannel = notification.NewChannel("swissecho", smsRoute, sendSMSNotification)

// WhatsAppChannel sends a [WhatsApp] message in a notification's Channels
// through the WhatsApp Cloud API. [Swissecho.Register] adds it to the
// application.
var WhatsAppChannel = notification.NewChannel("swissecho-whatsapp", whatsAppRoute, sendWhatsAppNotification)

func smsRoute(n Notifiable) Recipient {
	return reachable(n.SwissechoRecipient())
}

func whatsAppRoute(n WhatsAppNotifiable) Recipient {
	return reachable(n.WhatsAppRecipient())
}

// reachable returns the zero Recipient, which skips the channel, for a
// recipient with no number.
func reachable(to Recipient) Recipient {
	if strings.TrimSpace(to.Number) == "" {
		return Recipient{}
	}

	return to
}

func sendSMSNotification(ctx context.Context, to Recipient, message SMS) error {
	results, err := From(ctx).sendSMS(ctx, to, message, []string{to.Number})
	if err != nil {
		return err
	}

	return rejection(results)
}

func sendWhatsAppNotification(ctx context.Context, to Recipient, message WhatsApp) error {
	results, err := From(ctx).sendWhatsApp(ctx, to, message, []string{to.Number})
	if err != nil {
		return err
	}

	return rejection(results)
}
