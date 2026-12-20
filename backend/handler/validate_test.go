package handler

import "testing"

func TestValidateLongURL(t *testing.T) {
	long := "https://example.com/" + string(make([]byte, maxURLLen))
	cases := []struct {
		in string
		ok bool
	}{
		{"https://example.com", true},
		{"http://example.com/a?b=c#d", true},
		{"https://EXAMPLE.com:8443/x", true},
		{"", false},
		{"example.com", false},
		{"javascript:alert(1)", false},
		{"data:text/html,<script>alert(1)</script>", false},
		{"ftp://example.com/file", false},
		{"https://", false},
		{"http://%zz", false},
		{"http://sho.rt/abc", false},      // own host
		{"https://SHO.RT:443/abc", false}, // own host, other case/port
		{long, false},
	}
	for _, c := range cases {
		err := validateLongURL(c.in, "sho.rt")
		if (err == nil) != c.ok {
			t.Errorf("validateLongURL(%.40q) err=%v, want ok=%v", c.in, err, c.ok)
		}
	}
}

func TestValidCode(t *testing.T) {
	for code, want := range map[string]bool{
		"aZ09xY1": true, "fDJznYe9": true, "": false, "abc-def": false,
		"../etc": false, "aaaaaaaaaaaaaaaaa": false,
	} {
		if got := validCode(code); got != want {
			t.Errorf("validCode(%q) = %v, want %v", code, got, want)
		}
	}
}
