package main

import (
	"strings"
	"testing"

	"github.com/chromedp/cdproto/network"
)

func TestParseHostHeaders(t *testing.T) {
	hs, err := parseHostHeaders(strings.NewReader(`
# comment
*.Example.com CF-Access-Client-Id: id.access
example.com CF-Access-Client-Secret:  s3cr:et
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []hostHeader{{"example.com", "CF-Access-Client-Id", "id.access"}, {"example.com", "CF-Access-Client-Secret", "s3cr:et"}}
	if len(hs) != len(want) {
		t.Fatalf("got %v", hs)
	}
	for i := range want {
		if hs[i] != want[i] {
			t.Errorf("line %d: got %v, want %v", i, hs[i], want[i])
		}
	}
	for _, bad := range []string{"example.com", "example.com nocolon", "https://example.com X: y", "example.com Bad Name: y"} {
		_, err := parseHostHeaders(strings.NewReader(bad))
		if err == nil {
			t.Errorf("%q: no error", bad)
		} else if strings.Contains(err.Error(), "y") && strings.Contains(bad, ": y") {
			t.Errorf("%q: error echoes the value: %v", bad, err)
		}
	}
}

func TestHeadersFor(t *testing.T) {
	hs := []hostHeader{{"example.com", "X-Token", "tok"}}
	have := network.Headers{"Accept": "text/html", "x-token": "old"}
	for _, u := range []string{"https://example.com/", "https://a.b.example.com/x?y=1"} {
		got := headersFor(hs, u, have)
		m := map[string]string{}
		for _, h := range got {
			m[h.Name] = h.Value
		}
		if m["X-Token"] != "tok" || m["Accept"] != "text/html" || m["x-token"] != "" || len(m) != 2 {
			t.Errorf("%s: got %v", u, m)
		}
	}
	for _, u := range []string{
		"http://example.com/",               // not https
		"https://notexample.com/",           // suffix but not a subdomain
		"https://evil.com/a.example.com/",   // in the path
		"https://example.com.evil.com/",     // prefix
		"https://evil.com/?h=.example.com/", // in the query
		"::bad",
	} {
		if got := headersFor(hs, u, have); got != nil {
			t.Errorf("%s: got headers %v", u, got)
		}
	}
}

func TestHostHeaderPatterns(t *testing.T) {
	ps := hostHeaderPatterns([]hostHeader{{"example.com", "A", "1"}, {"example.com", "B", "2"}})
	var got []string
	for _, p := range ps {
		got = append(got, p.URLPattern)
	}
	if strings.Join(got, " ") != "https://example.com/* https://*.example.com/*" {
		t.Errorf("got %v", got)
	}
}
