package middleware

import (
	"bufio"
	"errors"
	"net"
	"net/http"
)

type Middleware func(http.Handler) http.Handler

// Logging is executed first on the incoming request and last when the handler returns. This allows it to observe the complete request lifecycle, including errors handled by downstream middleware.
func Chain(middlewares ...Middleware) Middleware {

	chain := append(
		[]Middleware(nil),
		middlewares...,
	)

	for _, middleware := range chain {

		if middleware == nil {
			panic("middleware chain contains nil middleware")
		}
	}

	return func(next http.Handler) http.Handler {

		if next == nil {
			panic("middleware chain requires a handler")
		}

		for i := len(chain) - 1; i >= 0; i-- {

			next = chain[i](next)
		}

		return next
	}
}

type responseState struct {
	http.ResponseWriter

	status    int
	bytes     int64
	committed bool
	hijacked  bool

	conn net.Conn
}

func trackResponse(
	w http.ResponseWriter,
) *responseState {

	if existing, ok := w.(*responseState); ok {
		return existing
	}

	return &responseState{
		ResponseWriter: w,
	}
}

func (w *responseState) WriteHeader(status int) {

	if w.hijacked || w.committed {
		return
	}

	if status >= 100 &&
		status < 200 &&
		status != http.StatusSwitchingProtocols {

		w.ResponseWriter.WriteHeader(status)
		return
	}

	w.ResponseWriter.WriteHeader(status)

	w.status = status
	w.committed = true
}

func (w *responseState) Write(
	data []byte,
) (int, error) {

	if !w.committed && !w.hijacked {

		w.status = http.StatusOK
		w.committed = true
	}

	n, err := w.ResponseWriter.Write(data)

	w.bytes += int64(n)

	return n, err
}

func (w *responseState) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *responseState) FlushError() error {

	controller := http.NewResponseController(
		w.ResponseWriter,
	)

	err := controller.Flush()

	if !errors.Is(err, http.ErrNotSupported) &&
		!w.committed &&
		!w.hijacked {

		w.status = http.StatusOK
		w.committed = true
	}

	return err
}

func (w *responseState) Flush() {

	_ = w.FlushError()
}

func (w *responseState) Hijack() (
	net.Conn,
	*bufio.ReadWriter,
	error,
) {

	controller := http.NewResponseController(
		w.ResponseWriter,
	)

	conn, rw, err := controller.Hijack()

	if err != nil {
		return nil, nil, err
	}

	w.hijacked = true
	w.conn = conn

	return conn, rw, nil
}

var (
	_ http.ResponseWriter = (*responseState)(nil)
	_ http.Flusher        = (*responseState)(nil)
	_ http.Hijacker       = (*responseState)(nil)
)
