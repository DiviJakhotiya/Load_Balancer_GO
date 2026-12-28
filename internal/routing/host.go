package routing

import (
	"fmt"
	"net"
	"strings"
)

type HostMatchType uint8

const (
	HostMatchAny HostMatchType = iota
	HostMatchWildcard
	HostMatchExact
)

type HostMatcher struct {
	pattern   string
	matchType HostMatchType
}

func NewHostMatcher(pattern string) (*HostMatcher, error) {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	pattern = strings.TrimSuffix(pattern, ".")

	if pattern == "*" {
		return &HostMatcher{
			pattern:   pattern,
			matchType: HostMatchAny,
		}, nil
	}

	if strings.HasPrefix(pattern, "*.") {
		suffix := strings.TrimPrefix(pattern, "*.")

		if !validHostname(suffix) {
			return nil, fmt.Errorf(
				"invalid wildcard host pattern: %q",
				pattern,
			)
		}

		return &HostMatcher{
			pattern:   suffix,
			matchType: HostMatchWildcard,
		}, nil
	}

	if !validHostname(pattern) {
		return nil, fmt.Errorf(
			"invalid host pattern: %q",
			pattern,
		)
	}

	return &HostMatcher{
		pattern:   pattern,
		matchType: HostMatchExact,
	}, nil
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(host)

	if hostname, _, err := net.SplitHostPort(host); err == nil {
		host = hostname
	}

	host = strings.ToLower(host)
	host = strings.TrimSuffix(host, ".")

	return host
}

func validHostname(host string) bool {
	if len(host) == 0 || len(host) > 253 {
		return false
	}

	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 {
			return false
		}

		if label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}

		for _, ch := range label {
			if (ch >= 'a' && ch <= 'z') ||
				(ch >= '0' && ch <= '9') ||
				ch == '-' {
				continue
			}

			return false
		}
	}

	return true
}

func (m *HostMatcher) Match(host string) bool {
	host = normalizeHost(host)

	if !validHostname(host) {
		return false
	}

	switch m.matchType {

	case HostMatchAny:
		return true

	case HostMatchExact:
		return host == m.pattern

	case HostMatchWildcard:
		suffix := "." + m.pattern

		if !strings.HasSuffix(host, suffix) {
			return false
		}

		prefix := strings.TrimSuffix(host, suffix)

		return prefix != "" &&
			!strings.Contains(prefix, ".")

	default:
		return false
	}
}

func (m *HostMatcher) Specificity() int {
	return int(m.matchType)
}

func (m *HostMatcher) Pattern() string {
	if m.matchType == HostMatchWildcard {
		return "*." + m.pattern
	}

	return m.pattern
}
