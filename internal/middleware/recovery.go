package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
)

func Recovery(logger *slog.Logger) Middleware {

	if logger == nil {
		logger = slog.Default()
	}

	return func(next http.Handler) http.Handler {

		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {

				response := trackResponse(w)

				defer func() {

					recovered := recover()

					if recovered == nil {
						return
					}

					if recovered == http.ErrAbortHandler {

						if response.hijacked &&
							response.conn != nil {

							_ = response.conn.Close()
						}

						panic(http.ErrAbortHandler)
					}

					logger.ErrorContext(
						r.Context(),
						"panic during request processing",

						slog.String(
							"panic_type",
							fmt.Sprintf("%T", recovered),
						),

						slog.String(
							"stack",
							string(debug.Stack()),
						),

						slog.String(
							"method",
							r.Method,
						),

						slog.Bool(
							"response_committed",
							response.committed,
						),

						slog.Bool(
							"connection_hijacked",
							response.hijacked,
						),
					)

					if response.hijacked {

						if response.conn != nil {
							_ = response.conn.Close()
						}

						panic(http.ErrAbortHandler)
					}

					if response.committed {

						panic(http.ErrAbortHandler)
					}

					for key := range response.Header() {

						response.Header().Del(key)
					}

					http.Error(
						response,
						"Internal Server Error",
						http.StatusInternalServerError,
					)
				}()

				next.ServeHTTP(response, r)
			},
		)
	}
}
