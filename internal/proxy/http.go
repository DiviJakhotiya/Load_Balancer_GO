package proxy

import (
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
)

func NewHTTPProxy(target string) (*httputil.ReverseProxy, error) {

	backendURL, err := url.Parse(target)

	if err != nil {
		return nil, fmt.Errorf(
			"failed to parse backend URL: %w",
			err,
		)
	}

	if backendURL.Scheme != "http" &&
		backendURL.Scheme != "https" {

		return nil, fmt.Errorf(
			"unsupported backend scheme: %s",
			backendURL.Scheme,
		)
	}

	if backendURL.Hostname() == "" {
		return nil, fmt.Errorf("backend hostname is missing")
	}

	if backendURL.User != nil ||
		backendURL.Fragment != "" ||
		backendURL.RawQuery != "" ||
		(backendURL.Path != "" && backendURL.Path != "/") {

		return nil, fmt.Errorf(
			"backend URL must contain only scheme, host and port",
		)
	}

	reverseProxy := &httputil.ReverseProxy{

		Transport: sharedTransport,

		Rewrite: func(request *httputil.ProxyRequest) {

			request.SetURL(backendURL)

			request.SetXForwarded()
		},

		ErrorHandler: func(
			w http.ResponseWriter,
			r *http.Request,
			err error,
		) {

			log.Printf(
				"[Proxy Error] Backend=%s Method=%s Error=%v",
				backendURL.Host,
				r.Method,
				err,
			)

			http.Error(
				w,
				"Bad Gateway",
				http.StatusBadGateway,
			)
		},
	}

	return reverseProxy, nil
}
