package swissecho

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/httpclient"
)

// Result is what one request to a gateway came back with, in the same fields
// for every provider. A gateway that takes several numbers in one request
// gives one result for all of them; one that takes a single number per
// request, such as Twilio, gives one result per number.
type Result struct {
	// Success reports whether the gateway accepted the message.
	Success bool
	// MessageID is the gateway's ID for the message, comma-separated when
	// it gave one per number.
	MessageID string
	// ErrorCode is the gateway's error code, or the HTTP status when it
	// gave none.
	ErrorCode string
	// ErrorMessage says why the gateway refused the message.
	ErrorMessage string
	// Retryable reports whether sending again may succeed, as after a
	// server error, a timeout, or a rate limit. A refusal that sending
	// again can't fix, such as bad credentials, is not retryable.
	Retryable bool
	// Status is the HTTP status, or 0 for a message that was only logged.
	Status int
	// Response is the gateway's reply as it came.
	Response string
	// To lists the numbers this request went to, as the gateway received
	// them.
	To []string
	// Gateway names the gateway, such as termii.
	Gateway string
	// Mocked reports that the message was only logged, because
	// SWISSECHO_ENABLED is off.
	Mocked bool
}

// RejectedError is the error a notification channel returns when a gateway
// rejects the message. A queued notification stops retrying it unless the
// rejection is retryable.
type RejectedError struct {
	Result Result
}

func (e *RejectedError) Error() string {
	return fmt.Sprintf("swissecho: the %s gateway rejected the message: %s",
		e.Result.Gateway, firstOf(e.Result.ErrorMessage, "no reason given"))
}

// Permanent reports whether a queued notification should stop retrying.
func (e *RejectedError) Permanent() bool {
	return !e.Result.Retryable
}

// TraceSummary describes the rejection by its gateway and code, never the
// gateway's message, which may repeat a phone number.
func (e *RejectedError) TraceSummary() (string, string) {
	return firstOf(e.Result.ErrorCode, "rejected"), fmt.Sprintf("the %s gateway rejected the message", e.Result.Gateway)
}

// verdict is a gateway's reading of its reply.
type verdict struct {
	success      bool
	messageID    string
	errorCode    string
	errorMessage string
	// retry marks a refusal in the body that the gateway says is passing,
	// such as an internal error.
	retry bool
}

func sent(messageID string) verdict {
	return verdict{success: true, messageID: messageID}
}

func refused(code, message string) verdict {
	return verdict{errorCode: code, errorMessage: message}
}

// byStatus reads a reply the gateway's own rules can't place: a 4xx or 5xx
// is a refusal.
func byStatus(status int) verdict {
	if status >= 400 {
		return refused(strconv.Itoa(status), fmt.Sprintf("Gateway rejected the message with HTTP %d", status))
	}

	return sent("")
}

// byStatusWithID is byStatus with the message ID added when it passed.
func byStatusWithID(status int, messageID string) verdict {
	if v := byStatus(status); !v.success {
		return v
	}

	return sent(messageID)
}

// retryable reports whether sending again may succeed: a status that
// [httpclient.PermanentStatus] doesn't rule out, or a refusal the gateway
// marked as passing. A 2xx reply with an error in its body is final.
func (v verdict) retryable(status int) bool {
	if v.success {
		return false
	}

	return v.retry || (status >= 400 && !httpclient.PermanentStatus(status))
}

// decode reads body as a JSON object or array, keeping numbers exact, or
// returns nil.
func decode(body string) any {
	decoder := json.NewDecoder(bytes.NewReader([]byte(body)))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return nil
	}
	switch value.(type) {
	case map[string]any, []any:
		return value
	}

	return nil
}

// dig follows path through decoded JSON: a string is an object key and an
// int is an array index. It returns nil when the path isn't there.
func dig(value any, path ...any) any {
	for _, step := range path {
		switch key := step.(type) {
		case string:
			object, _ := value.(map[string]any)
			value = object[key]
		case int:
			array, _ := value.([]any)
			if key >= len(array) {
				return nil
			}
			value = array[key]
		}
	}

	return value
}

// text returns a JSON string as it is and a number written out, or "".
func text(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	}

	return ""
}

// joinIDs joins the IDs that aren't empty with commas.
func joinIDs(ids []string) string {
	kept := ids[:0:0]
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			kept = append(kept, id)
		}
	}

	return strings.Join(kept, ",")
}

func firstOf(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}

	return ""
}
