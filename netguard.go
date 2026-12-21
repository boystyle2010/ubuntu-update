package main

import (
	"context"
	"net"
	"net/url"
	"strings"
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
