package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestTrustedRealIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("127.0.0.0/8")}
	var got string
	h := TrustedRealIP(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = ClientIP(r) }))

	cases := []struct {
		name, remote, xff, want string
	}{
		{"direct client, header ignored", "203.0.113.7:1234", "1.2.3.4", "203.0.113.7"},
		{"via trusted proxy", "10.0.0.5:80", "198.51.100.9", "198.51.100.9"},
		{"chain of trusted proxies", "127.0.0.1:80", "198.51.100.9, 10.1.1.1", "198.51.100.9"},
		{"spoofed left-most entry is not used", "10.0.0.5:80", "6.6.6.6, 198.51.100.9", "198.51.100.9"},
		{"garbage header falls back to peer", "10.0.0.5:80", "not-an-ip", "10.0.0.5"},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = c.remote
		r.Header.Set("X-Forwarded-For", c.xff)
		h.ServeHTTP(httptest.NewRecorder(), r)
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
