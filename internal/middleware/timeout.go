package middleware

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

func Timeout(
	duration time.Duration,
) (Middleware, error) {

	if duration <= 0 {

		return nil, fmt.Errorf(
			"request timeout must be positive",
		)
	}

	return func(next http.Handler) http.Handler {

		return http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {

				response := trackResponse(w)

				ctx, cancel := context.WithTimeout(
					r.Context(),
					duration,
				)

				defer cancel()

				if err := ctx.Err(); err != nil {

					if errors.Is(
						err,
						context.DeadlineExceeded,
					) &&
						!response.committed &&
						!response.hijacked {

						http.Error(
							response,
							"Gateway Timeout",
							http.StatusGatewayTimeout,
						)
					}

					return
				}

				request := r.WithContext(ctx)

				next.ServeHTTP(
					response,
					request,
				)

				if errors.Is(
					ctx.Err(),
					context.DeadlineExceeded,
				) {

					if !response.committed &&
						!response.hijacked {

						for key := range response.Header() {

							response.Header().Del(key)
						}

						http.Error(
							response,
							"Gateway Timeout",
							http.StatusGatewayTimeout,
						)
					}
				}
			},
		)
	}, nil
}
