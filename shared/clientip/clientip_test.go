package clientip_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/recess/shared/clientip"
)

func TestFromRequest(t *testing.T) {
	trusted, err := clientip.ParseTrustedProxies(clientip.DefaultTrustedProxies)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		cf   string
		xff  []string
		want string
	}{
		{"no header uses the peer", "", nil, "10.0.0.5"},
		{"Cf-Connecting-Ip wins", "203.0.113.4", []string{"198.51.100.9"}, "203.0.113.4"},
		{"an invalid Cf-Connecting-Ip is ignored", "nope", []string{"198.51.100.9"}, "198.51.100.9"},
		{"the entry Traefik appended", "", []string{"198.51.100.9"}, "198.51.100.9"},
		{"forged entries left of the client are ignored", "", []string{"1.1.1.1, 198.51.100.9"}, "198.51.100.9"},
		{"trusted proxies on the right are skipped", "", []string{"1.1.1.1, 198.51.100.9, 172.18.0.3, 10.1.2.3"}, "198.51.100.9"},
		{"entries split across header lines", "", []string{"1.1.1.1", "198.51.100.9"}, "198.51.100.9"},
		{"all entries trusted use the rightmost", "", []string{"192.168.1.20, 172.18.0.1"}, "172.18.0.1"},
		{"an entry that is not an address is skipped", "", []string{"unknown"}, "10.0.0.5"},
		{"IPv6 entries", "", []string{"2001:db8::1"}, "2001:db8::1"},
		{"IPv4-mapped IPv6 entries", "", []string{"::ffff:198.51.100.9"}, "198.51.100.9"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = "10.0.0.5:4242"
			if tc.cf != "" {
				req.Header.Set("Cf-Connecting-Ip", tc.cf)
			}
			for _, v := range tc.xff {
				req.Header.Add("X-Forwarded-For", v)
			}
			if got := clientip.FromRequest(req, trusted); got != tc.want {
				t.Fatalf("FromRequest = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFromRequest_PeerWithoutPort(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.5"
	if got := clientip.FromRequest(req, nil); got != "10.0.0.5" {
		t.Fatalf("FromRequest = %q", got)
	}
}

func TestParseTrustedProxies(t *testing.T) {
	got, err := clientip.ParseTrustedProxies(" 10.0.0.0/8, ,fc00::/7")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := clientip.ParseTrustedProxies("10.0.0.0"); err == nil {
		t.Fatal("a prefix without a length must fail")
	}
}
