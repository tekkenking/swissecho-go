package swissecho

import (
	"strings"
	"testing"
)

func TestTermiiReplies(t *testing.T) {
	sent := readTermii(200, `{"message_id_str":"3017544054459","message_id":3017544054459,"message":"Successfully Sent","balance":9,"user":"Ada"}`)
	expect(t, sent.success && sent.messageID == "3017544054459", "sent: %+v", sent)

	refused := readTermii(400, `{"message":"ApplicationSenderId not found"}`)
	expect(t, !refused.success && refused.errorCode == "400" && refused.errorMessage == "ApplicationSenderId not found", "refused: %+v", refused)
}

func TestTwilioReplies(t *testing.T) {
	sent := readTwilio(201, `{"sid":"SM1f0e8ae6ade43cb3c0ce4525424e404f","status":"queued"}`)
	expect(t, sent.messageID == "SM1f0e8ae6ade43cb3c0ce4525424e404f", "sent: %+v", sent)

	refused := readTwilio(400, `{"code":21211,"message":"The 'To' number +1555 is not a valid phone number.","status":400}`)
	expect(t, refused.errorCode == "21211" && strings.Contains(refused.errorMessage, "not a valid phone number"), "refused: %+v", refused)
}

func TestVonageReplies(t *testing.T) {
	sent := readVonage(200, `{"message-count":"1","messages":[{"to":"447700900000","message-id":"0A0000000123ABCD1","status":"0"}]}`)
	expect(t, sent.success && sent.messageID == "0A0000000123ABCD1", "sent: %+v", sent)

	refused := readVonage(200, `{"message-count":"1","messages":[{"status":"4","error-text":"Bad Credentials"}]}`)
	expect(t, refused.errorCode == "4" && refused.errorMessage == "Bad Credentials", "refused: %+v", refused)
}

func TestNigerianBulkSMSReplies(t *testing.T) {
	expect(t, readNigerianBulkSMS(200, `{"status":"OK","count":1,"price":2}`).success, "an OK reply is sent")

	refused := readNigerianBulkSMS(200, `{"error":"Login denied.","errno":"103"}`)
	expect(t, !refused.success && refused.errorCode == "103" && refused.errorMessage == "Login denied.", "refused: %+v", refused)
	expect(t, !refused.retryable(200), "a refusal in a 200 reply is final")
}

func TestRouteMobileReplies(t *testing.T) {
	sent := readRouteMobile(200, "1701|2348031234567|a1b2,1701|2348097654321|c3d4")
	expect(t, sent.success && sent.messageID == "a1b2,c3d4", "sent: %+v", sent)

	refused := readRouteMobile(200, "1701|2348031234567|a1b2,1032|2348097654321")
	expect(t, refused.errorCode == "1032" && refused.errorMessage == "Destination is on the do-not-disturb list", "refused: %+v", refused)
	expect(t, !refused.retryable(200), "do-not-disturb is final")

	internal := readRouteMobile(200, "1710")
	expect(t, internal.retryable(200), "an internal error may pass: %+v", internal)

	expect(t, !readRouteMobile(500, "Server Error").success, "a 500 is a refusal")
}

func TestSMSBroadcastReplies(t *testing.T) {
	sent := readSMSBroadcast(200, "OK: 61400111222: 2942263\nOK: 61400111333: 2942264")
	expect(t, sent.success && sent.messageID == "2942263,2942264", "sent: %+v", sent)

	bad := readSMSBroadcast(200, "OK: 61400111222: 2942263\nBAD:0400abc:Invalid Number")
	expect(t, !bad.success && bad.errorMessage == "Invalid Number", "bad: %+v", bad)

	failed := readSMSBroadcast(200, "ERROR: Username or password is incorrect")
	expect(t, failed.errorMessage == "Username or password is incorrect", "error: %+v", failed)
}

func TestTNZReplies(t *testing.T) {
	sent := readTNZ(200, `{"Result":"Success","MessageID":"AAAAAAAA-BBBB-BBBB-CCCC-DDDDDDDDDDDD"}`)
	expect(t, sent.messageID == "AAAAAAAA-BBBB-BBBB-CCCC-DDDDDDDDDDDD", "sent: %+v", sent)

	failed := readTNZ(400, `{"Result":"Failed","ErrorMessage":["Missing Destinations","Missing Message"]}`)
	expect(t, failed.errorCode == "400" && failed.errorMessage == "Missing Destinations; Missing Message", "failed: %+v", failed)
}

func TestMontnetsSignsLikeThePHPPackage(t *testing.T) {
	// What PHP's md5(strtoupper("j10000") . "00000000" . "secret" . "0803192415") gives.
	got := montnetsPassword("j10000", "secret", "0803192415")
	expect(t, got == "9027a0bf5a563375065fac004dd33c56", "got %s", got)
}

func TestMontnetsReplies(t *testing.T) {
	sent := readMontnets(200, `{"result":0,"msgid":9223372036854775807,"custid":""}`)
	expect(t, sent.messageID == "9223372036854775807", "every digit of the ID is kept: %+v", sent)

	refused := readMontnets(200, `{"result":-100002,"desc":"user id or password error"}`)
	expect(t, refused.errorCode == "-100002" && refused.errorMessage == "user id or password error", "refused: %+v", refused)
}

func TestWhatsAppReplies(t *testing.T) {
	sent := readWhatsApp(200, `{"messaging_product":"whatsapp","contacts":[{"input":"2348031234567","wa_id":"2348031234567"}],"messages":[{"id":"wamid.HBgLMjM0ODAzMTIzNDU2NxUCABEYEjQ1"}]}`)
	expect(t, sent.messageID == "wamid.HBgLMjM0ODAzMTIzNDU2NxUCABEYEjQ1", "sent: %+v", sent)

	refused := readWhatsApp(400, `{"error":{"message":"(#131030) Recipient phone number not in allowed list","type":"OAuthException","code":131030,"error_data":{"messaging_product":"whatsapp","details":"Recipient phone number not in allowed list: Add recipient phone number to recipient list and try again."}}}`)
	expect(t, refused.errorCode == "131030" && strings.HasSuffix(refused.errorMessage, "and try again."), "refused: %+v", refused)
}

func TestRetriesFollowTheStatus(t *testing.T) {
	for status, retry := range map[int]bool{400: false, 401: false, 404: false, 408: true, 409: true, 429: true, 500: true, 503: true} {
		expect(t, byStatus(status).retryable(status) == retry, "HTTP %d: retry should be %v", status, retry)
	}
}

func TestLocalNumbersTakeThePlacesCode(t *testing.T) {
	cases := [][3]string{
		{"08031234567", "234", "2348031234567"},
		{"(0803) 123-4567", "+234", "2348031234567"},
		{"0412 345 678", "61", "61412345678"},
		{"+447911123456", "234", "447911123456"},
		{"2348031234567", "234", "2348031234567"},
		// Italy keeps its leading 0, which the simple rules would drop.
		{"06 6982 1234", "39", "390669821234"},
		// The United States has no trunk prefix.
		{"(212) 555-0123", "1", "12125550123"},
		// A range the rules don't know is still formatted and sent.
		{"0999", "234", "234999"},
		{"  ", "234", ""},
	}
	for _, c := range cases {
		got := Normalize(c[0], c[1])
		expect(t, got == c[2], "Normalize(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
	}
}

func expect(t *testing.T, ok bool, format string, args ...any) {
	t.Helper()
	if !ok {
		t.Errorf(format, args...)
	}
}
