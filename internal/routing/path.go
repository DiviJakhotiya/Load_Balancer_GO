package routing

import (
	"fmt"
	"strings"
)

type PathMatcher struct {
	prefix string
}

func NewPathMatcher(prefix string) (*PathMatcher, error) {
	prefix = strings.TrimSpace(prefix)
	if !validRoutingPath(prefix) {
		return nil, fmt.Errorf("invalid path prefix: %q", prefix)
	}
	if strings.ContainsAny(prefix, "?#") {
		return nil, fmt.Errorf("path prefix cannot contain a query or fragment: %q", prefix)
	}
	if prefix != "/" {
		prefix = strings.TrimSuffix(prefix, "/")
	}
	return &PathMatcher{prefix: prefix}, nil
}

func validRoutingPath(path string) bool {
	if path == "" || path[0] != '/' {
		return false
	}
	if strings.Contains(path, "//") || strings.Contains(path, "\\") {
		return false
	}
	for _, ch := range path {
		if ch < 32 || ch == 127 {
			return false
		}
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func (m *PathMatcher) Match(path string) bool {
	if !validRoutingPath(path) {
		return false
	}
	if m.prefix == "/" {
		return true
	}
	if path == m.prefix {
		return true
	}
	if !strings.HasPrefix(path, m.prefix) {
		return false
	}
	return path[len(m.prefix)] == '/'
}

func (m *PathMatcher) Specificity() int {
	return len(m.prefix)
}
func (m *PathMatcher) Prefix() string {
	return m.prefix
}
