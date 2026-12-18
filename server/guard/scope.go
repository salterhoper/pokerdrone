// Package guard enforces authorization: scope matching plus a destructive-action
// gate. Anything out of scope or destructive is routed to human approval rather
// than executed. This is the core safety control for authorized-testing use.
package guard

import (
	"net"
	"net/url"
	"strings"

	"pocketautopilot/model"
)

// ExtractHost pulls a comparable host out of an arbitrary target string: a URL,
// a host:port, or a bare host/IP. Returns a lowercased host with no port.
func ExtractHost(target string) string {
	t := strings.TrimSpace(strings.ToLower(target))
	if t == "" {
		return ""
	}
	// URL form.
	if strings.Contains(t, "://") {
		if u, err := url.Parse(t); err == nil && u.Host != "" {
			t = u.Host
		}
	}
	// Strip path if any slipped through.
	if i := strings.IndexByte(t, '/'); i >= 0 {
		t = t[:i]
	}
	// Strip port (but keep IPv6 brackets intact for parsing).
	if h, _, err := net.SplitHostPort(t); err == nil {
		t = h
	}
	return strings.Trim(t, "[]")
}

// FuzzyDomainMatch reports whether host matches pattern. Supported forms:
//   - CIDR ("10.0.0.0/8"): host (an IP) is inside the range
//   - wildcard ("*.example.com"): any subdomain of example.com, and the apex
//   - domain ("example.com"): the apex and any subdomain
//   - exact fallback: case-insensitive equality
func FuzzyDomainMatch(pattern, host string) bool {
	pattern = strings.TrimSpace(strings.ToLower(pattern))
	host = strings.TrimSpace(strings.ToLower(host))
	if pattern == "" || host == "" {
		return false
	}

	// CIDR range.
	if strings.Contains(pattern, "/") {
		if _, ipnet, err := net.ParseCIDR(pattern); err == nil {
			if ip := net.ParseIP(host); ip != nil {
				return ipnet.Contains(ip)
			}
			return false
		}
	}

	base := strings.TrimPrefix(pattern, "*.")
	if host == base {
		return true
	}
	if strings.HasSuffix(host, "."+base) {
		return true
	}
	return pattern == host
}

// InScope applies the task's scope rules to a target. Block rules override allow
// rules. With no allow rule present, nothing is in scope (scope is mandatory).
func InScope(rules []model.ScopeRule, target string) bool {
	host := ExtractHost(target)
	if host == "" {
		return false
	}
	hasAllow := false
	allowed := false
	for _, r := range rules {
		switch r.Kind {
		case model.ScopeBlock:
			if FuzzyDomainMatch(r.Pattern, host) {
				return false // block overrides everything
			}
		case model.ScopeAllow:
			hasAllow = true
			if FuzzyDomainMatch(r.Pattern, host) {
				allowed = true
			}
		}
	}
	if !hasAllow {
		return false
	}
	return allowed
}
