package swissecho

import (
	"errors"
	"strings"
)

// SMS is a text message for the SMS channel. Add it to a notification's
// Channels, or send it directly with [SendSMS]. Text is required; the other
// fields override the recipient's and the configuration's choices:
//
//	swissecho.SMS{Text: "Your code is 4821", Sender: "MyShop", Place: "gha"}
type SMS struct {
	// Text is the message to send.
	Text string `json:"text"`
	// Sender is the sender ID or number, over the recipient's, the
	// gateway's, and SWISSECHO_SENDER.
	Sender string `json:"sender,omitzero"`
	// Place, such as nga, picks the gateway and the dialling code, over the
	// recipient's place and SWISSECHO_DEFAULT_PLACE.
	Place string `json:"place,omitzero"`
	// Gateway sends through this gateway, such as termii, whatever the
	// place names.
	Gateway string `json:"gateway,omitzero"`
}

// Validate reports a message with no text, so the notification fails where
// it is sent rather than on a queue worker.
func (m SMS) Validate() error {
	return requireText(m.Text)
}

// WhatsApp is a message for the WhatsApp channel, sent through Meta's Cloud
// API. Add it to a notification's Channels, or send it directly with
// [SendWhatsApp].
type WhatsApp struct {
	// Text is the message, or the template's one body parameter when
	// WHATSAPP_TEMPLATE_NAME is set.
	Text string `json:"text"`
	// Place supplies the dialling code, over the recipient's place and
	// SWISSECHO_DEFAULT_PLACE.
	Place string `json:"place,omitzero"`
}

// Validate reports a message with no text.
func (m WhatsApp) Validate() error {
	return requireText(m.Text)
}

// Recipient is where a notifiable receives swissecho messages: a number as
// the user typed it, and optionally the place it is in and the sender it
// should see. A recipient with no number skips the channel for that
// notifiable.
type Recipient struct {
	// Number is the phone number in any common format, such as
	// 0803 123 4567 or +234 803 123 4567.
	Number string `json:"number"`
	// Place, such as nga, gives the number's dialling code and gateway,
	// over SWISSECHO_DEFAULT_PLACE.
	Place string `json:"place,omitzero"`
	// Sender is the sender this recipient should see, over the gateway's
	// and SWISSECHO_SENDER.
	Sender string `json:"sender,omitzero"`
}

var errNoText = errors.New("swissecho: the message has no text")

func requireText(text string) error {
	if strings.TrimSpace(text) == "" {
		return errNoText
	}

	return nil
}
