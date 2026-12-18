package main

import (
	"bufio"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
)

// Host headers: extra request headers Chrome sends to some hosts only,
// e.g. a Cloudflare Access service token, so a fresh browser gets past
// Access without anyone logging in. They come from the file named by
// $SHOULDER_HOST_HEADERS_FILE (never the command line, where ps shows
// them), one per line:
//
//	example.com CF-Access-Client-Id: abc.access
//
// A host matches itself and its subdomains, over https only. Each shared
// tab intercepts just those hosts' requests (Fetch.enable with patterns)
// and adds the headers; nothing else sees them. Blank lines and # comments
// are skipped.

type hostHeader struct {
	host, name, value string
}

func loadHostHeaders() ([]hostHeader, error) {
	path := os.Getenv("SHOULDER_HOST_HEADERS_FILE")
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("$SHOULDER_HOST_HEADERS_FILE: %w", err)
	}
	defer f.Close()
	return parseHostHeaders(f)
}

func parseHostHeaders(f io.Reader) ([]hostHeader, error) {
	var hs []hostHeader
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		host, rest, ok := strings.Cut(line, " ")
		name, value, ok2 := strings.Cut(strings.TrimSpace(rest), ":")
		host = strings.ToLower(strings.TrimPrefix(host, "*."))
		name, value = strings.TrimSpace(name), strings.TrimSpace(value)
		if !ok || !ok2 || host == "" || name == "" || strings.ContainsAny(host, "/*?:") || strings.ContainsAny(name, " \t") {
			// Don't echo the line: it may hold a secret.
			return nil, fmt.Errorf("$SHOULDER_HOST_HEADERS_FILE line %d: want \"host Name: value\"", n)
		}
		hs = append(hs, hostHeader{host, name, value})
	}
	return hs, sc.Err()
}

// hostHeaderPatterns are the Fetch.enable patterns for the hosts: a
// superset (the wildcard can match more than a host), so headersFor
// checks each request's host exactly.
func hostHeaderPatterns(hs []hostHeader) []*fetch.RequestPattern {
	var ps []*fetch.RequestPattern
	seen := map[string]bool{}
	for _, h := range hs {
		for _, p := range []string{"https://" + h.host + "/*", "https://*." + h.host + "/*"} {
			if !seen[p] {
				seen[p] = true
				ps = append(ps, &fetch.RequestPattern{URLPattern: p})
			}
		}
	}
	return ps
}

// headersFor returns a request's headers with the host headers that
// apply to rawURL added, or nil when none apply.
func headersFor(hs []hostHeader, rawURL string, have network.Headers) []*fetch.HeaderEntry {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	var add []hostHeader
	for _, h := range hs {
		if host == h.host || strings.HasSuffix(host, "."+h.host) {
			add = append(add, h)
		}
	}
	if len(add) == 0 {
		return nil
	}
	var out []*fetch.HeaderEntry
	for k, v := range have {
		replaced := false
		for _, h := range add {
			if strings.EqualFold(k, h.name) {
				replaced = true
			}
		}
		if !replaced {
			out = append(out, &fetch.HeaderEntry{Name: k, Value: fmt.Sprint(v)})
		}
	}
	for _, h := range add {
		out = append(out, &fetch.HeaderEntry{Name: h.name, Value: h.value})
	}
	return out
}
