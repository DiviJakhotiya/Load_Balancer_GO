package middleware

import (
	"log/slog"
	"net/http"
	"time"
)

// for anybody reading this:mostly nobody, writing this made me remember, to work on my keylogger
// And the way I want to make it a real keylogger is to make it so people can provide the keylogger with theit Github Token which it can use to commit key strokes to the Users Repository, the issue being encrypting the Github token so that if the keylogger
// is discovered the User's Github Token is not revealed with it, or I could make it so the program deletes itself if opened second time(that is by the victim user)
func Logging(logger *slog.Logger) Middleware {

	if logger == nil {
		logger = slog.Default()
	}

	return func(next http.Handler) http.Handler {

		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {

				start := time.Now()

				response := trackResponse(w)

				completed := false

				defer func() {

					duration := time.Since(start)

					status := response.status

					if status == 0 &&
						completed &&
						!response.hijacked {

						status = http.StatusOK
					}

					level := slog.LevelInfo

					switch {

					case !completed:
						level = slog.LevelWarn

					case status >= 500:
						level = slog.LevelError

					case status >= 400:
						level = slog.LevelWarn
					}

					path := ""

					if r.URL != nil {
						path = r.URL.Path
					}

					logger.Log(
						r.Context(),
						level,
						"http request processed",

						slog.String(
							"method",
							r.Method,
						),

						slog.String(
							"host",
							r.Host,
						),

						slog.String(
							"path",
							path,
						),

						slog.String(
							"protocol",
							r.Proto,
						),

						slog.Int(
							"status",
							status,
						),

						slog.Int64(
							"response_bytes",
							response.bytes,
						),

						slog.Duration(
							"duration",
							duration,
						),

						slog.Bool(
							"completed",
							completed,
						),

						slog.Bool(
							"hijacked",
							response.hijacked,
						),
					)
				}()

				next.ServeHTTP(response, r)

				completed = true
			},
		)
	}
}
