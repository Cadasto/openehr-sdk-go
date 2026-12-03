package transport

import (
	"net/url"
	"testing"
)

// TestServerPortDefaultsToTheScheme pins REQ-090's server.port row: the
// port the URL names, or the scheme's default when it names none.
func TestServerPortDefaultsToTheScheme(t *testing.T) {
	cases := []struct {
		raw    string
		want   int
		wantOK bool
	}{
		{"https://cdr.example/openehr/v1", 443, true},
		{"http://cdr.example/openehr/v1", 80, true},
		{"https://cdr.example:8443/openehr/v1", 8443, true},
		{"ftp://cdr.example/", 0, false},
	}
	for _, tc := range cases {
		u, err := url.Parse(tc.raw)
		if err != nil {
			t.Fatalf("url.Parse(%q): %v", tc.raw, err)
		}
		if got, ok := serverPort(u); got != tc.want || ok != tc.wantOK {
			t.Errorf("serverPort(%q) = %d, %v, want %d, %v", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}
}

// TestRequestMethodKnownSet pins that the methods the conventions know,
// QUERY among them, are recorded as themselves, and any other as _OTHER.
func TestRequestMethodKnownSet(t *testing.T) {
	for _, m := range []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "CONNECT", "TRACE", "QUERY"} {
		if kv, known := requestMethodAttribute(m); !known || kv.Value.AsString() != m {
			t.Errorf("requestMethodAttribute(%q) = %s, %v, want %q, true", m, kv.Value.AsString(), known, m)
		}
		if got := clientSpanName(m, "/ehr/{ehr_id}"); got != m+" /ehr/{ehr_id}" {
			t.Errorf("clientSpanName(%q) = %q, want %q", m, got, m+" /ehr/{ehr_id}")
		}
	}
	if kv, known := requestMethodAttribute("PROPFIND"); known || kv.Value.AsString() != "_OTHER" {
		t.Errorf("requestMethodAttribute(PROPFIND) = %s, %v, want _OTHER, false", kv.Value.AsString(), known)
	}
}
