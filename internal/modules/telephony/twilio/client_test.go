package twilio

import (
	"net/url"
	"strings"
	"testing"
)

// Example from Twilio's webhook security documentation.
func TestValidSignature(t *testing.T) {
	authToken := "12345"
	u := "https://mycompany.com/myapp.php?foo=1&bar=2"
	form := url.Values{
		"CallSid": {"CA1234567890ABCDE"},
		"Caller":  {"+12349013030"},
		"Digits":  {"1234"},
		"From":    {"+12349013030"},
		"To":      {"+18005551212"},
	}
	if !ValidSignature(authToken, u, form, "0/KCTR6DLpKmkAf8muzZqo1nDgQ=") {
		t.Fatal("expected valid signature")
	}
	if ValidSignature(authToken, u, form, "bogus") {
		t.Fatal("expected invalid signature")
	}
}

func TestSIPDialTwiMLEscapes(t *testing.T) {
	x := SIPDialTwiML("sip:proj_1@h;transport=tls?X-A=1&X-B=2")
	if !strings.Contains(x, "X-A=1&amp;X-B=2") {
		t.Fatalf("not escaped: %s", x)
	}
}
