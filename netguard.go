package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// hostIsLinkLocal reports whether host (a hostname or IP, with or without a
// port) is a link-local address. That range includes the cloud metadata
// address 169.254.169.254. Hostnames are resolved; a lookup failure is not
// treated as link-local so an offline notification server still validates.
func hostIsLinkLocal(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return false
	}
	for _, ip := range ips {
		if ip.IP.IsLinkLocalUnicast() || ip.IP.IsLinkLocalMulticast() {
			return true
		}
	}
	return false
}

// urlIsLinkLocal is hostIsLinkLocal for an http(s) URL.
func urlIsLinkLocal(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	return hostIsLinkLocal(u.Host)
}

// notifyClient sends notifications. A redirect would carry the message and the
// key along (Go drops Authorization for another host, not X-Gotify-Key), so
// only one that stays on the same server and repeats the POST is followed.
// Any other is reported as an HTTP error.
func notifyClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	// Checked again on the address really dialled: a name can resolve to
	// something else than it did a moment ago.
	tr.DialContext = (&net.Dialer{Timeout: 10 * time.Second, Control: func(_, addr string, _ syscall.RawConn) error {
		if hostIsLinkLocal(addr) {
			return errors.New("blocked link-local address")
		}
		return nil
	}}).DialContext
	return &http.Client{Timeout: 12 * time.Second, Transport: tr, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 3 || req.Method != via[0].Method || !sameServer(via[0].URL, req.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
}

// sameServer: same scheme, host and port, or http moved to https on the
// default ports of one host.
func sameServer(from, to *url.URL) bool {
	if from.Scheme == "http" && to.Scheme == "https" {
		return strings.EqualFold(from.Hostname(), to.Hostname()) && (from.Port() == "" || from.Port() == "80") && (to.Port() == "" || to.Port() == "443")
	}
	return from.Scheme == to.Scheme && strings.EqualFold(from.Host, to.Host)
}

// httpError is a refusal by the service. It never holds a secret.
type httpError struct {
	msg  string
	code int
}

func (e httpError) Error() string { return e.msg }

func statusError(who string, code int) error {
	switch {
	case code < 300:
		return nil
	case code < 400:
		return httpError{fmt.Sprintf("%sHTTP %d: the address redirects elsewhere, enter the final one", who, code), code}
	}
	return httpError{fmt.Sprintf("%sHTTP %d", who, code), code}
}

// hideSecrets removes the address from a send error, except for the host: a
// Telegram token, a webhook key and a push subscription are part of the path.
func hideSecrets(err error, c NotifyChannel) error {
	var he httpError
	if err == nil || errors.As(err, &he) {
		return err
	}
	host, path := "", ""
	for ue := (*url.Error)(nil); errors.As(err, &ue); {
		if u, e := url.Parse(ue.URL); e == nil && u.Host != "" {
			host, path = u.Host+": ", u.RequestURI()
		}
		err = ue.Err
	}
	msg := host + err.Error()
	if len(path) > 1 {
		msg = strings.ReplaceAll(msg, path, "/…")
	}
	for k, v := range c.Fields {
		if secretFields[k] && v != "" {
			msg = strings.ReplaceAll(msg, v, "…")
		}
	}
	return errors.New(msg)
}

var leakedLineRe = regexp.MustCompile(`Notification via \w+ failed: .*https?://`)

// dropLeakedLines removes send errors of older versions from the saved log.
// They hold tokens, and a read-only API token can read the log.
func dropLeakedLines(log []string) []string {
	kept := []string{}
	for _, l := range log {
		if !leakedLineRe.MatchString(l) {
			kept = append(kept, l)
		}
	}
	return kept
}
