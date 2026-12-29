package routing

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

type RouteConfig struct {
	Host    string
	Path    string
	Handler http.Handler
}

type Route struct {
	hostMatcher *HostMatcher
	pathMatcher *PathMatcher
	handler     http.Handler
}

type Router struct {
	routes []Route
}

var _ http.Handler = (*Router)(nil)

type routeKey struct {
	host string
	path string
}

func NewRouter(configs []RouteConfig) (*Router, error) {
	if len(configs) == 0 {
		return nil, fmt.Errorf("router requires at least one route")
	}

	routes := make([]Route, 0, len(configs))
	registered := make(map[routeKey]struct{}, len(configs))

	for _, config := range configs {
		if config.Handler == nil {
			return nil, fmt.Errorf("route handler cannot be nil")
		}

		hostMatcher, err := NewHostMatcher(config.Host)
		if err != nil {
			return nil, fmt.Errorf("invalid route host %q: %w", config.Host, err)
		}

		pathMatcher, err := NewPathMatcher(config.Path)
		if err != nil {
			return nil, fmt.Errorf("invalid route path %q: %w", config.Path, err)
		}
		key := routeKey{
			host: hostMatcher.Pattern(),
			path: pathMatcher.Prefix(),
		}
		if _, exists := registered[key]; exists {
			return nil, fmt.Errorf("duplicate route: host=%q path=%q", key.host, key.path)
		}
		registered[key] = struct{}{}
		routes = append(routes, Route{
			hostMatcher: hostMatcher,
			pathMatcher: pathMatcher,
			handler:     config.Handler,
		})
	}

	sort.SliceStable(routes, func(i, j int) bool {
		first := routes[i]
		second := routes[j]

		firstHostPriority := first.hostMatcher.Specificity()
		secondHostPriority := second.hostMatcher.Specificity()

		if firstHostPriority != secondHostPriority {
			return firstHostPriority > secondHostPriority
		}

		return first.pathMatcher.Specificity() > second.pathMatcher.Specificity()
	})

	return &Router{
		routes: routes,
	}, nil
}

func validRequestPath(r *http.Request) bool {
	if r.URL == nil {
		return false
	}

	if !validRoutingPath(r.URL.Path) {
		return false
	}

	escapedPath := strings.ToLower(r.URL.EscapedPath())
	if strings.Contains(escapedPath, "%2f") || strings.Contains(escapedPath, "%5c") {
		return false
	}

	return true
}

func (r *Router) Match(host string, path string) (*Route, bool) {
	for i := range r.routes {
		route := &r.routes[i]

		if !route.hostMatcher.Match(host) {
			continue
		}

		if !route.pathMatcher.Match(path) {
			continue
		}

		return route, true
	}

	return nil, false
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if !validHostname(normalizeHost(req.Host)) {
		http.Error(w, "Invalid request host", http.StatusBadRequest)
		return
	}

	if !validRequestPath(req) {
		http.Error(w, "Invalid request path", http.StatusBadRequest)
		return
	}

	route, found := r.Match(req.Host, req.URL.Path)
	if !found {
		http.Error(w, "No matching route", http.StatusNotFound)
		return
	}

	route.handler.ServeHTTP(w, req)
}
func (r *Router) Len() int {
	return len(r.routes)
}
