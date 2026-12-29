package session //sticky connects basically

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	sessionIDSize = 16
	expirySize    = 8
	signatureSize = sha256.Size

	payloadSize = sessionIDSize + expirySize
	tokenSize   = payloadSize + signatureSize
)

type Config struct {
	CookieName string
	TTL        time.Duration
	Secret     []byte
	Secure     bool
}

func DefaultConfig(secret []byte) Config {
	return Config{
		CookieName: "__Host-lb_session",
		TTL:        24 * time.Hour,
		Secret:     secret,
		Secure:     true,
	}
}

type Affinity struct {
	cookieName string
	ttl        time.Duration
	secret     []byte
	secure     bool
}

type contextKey uint8

const affinityKey contextKey = iota

func NewAffinity(config Config) (*Affinity, error) {

	if config.CookieName == "" {
		return nil, fmt.Errorf(
			"session cookie name cannot be empty",
		)
	}

	cookie := &http.Cookie{
		Name:  config.CookieName,
		Value: "validation",
	}

	if err := cookie.Valid(); err != nil {
		return nil, fmt.Errorf(
			"invalid session cookie name: %w",
			err,
		)
	}

	if len(config.Secret) < 32 {
		return nil, fmt.Errorf(
			"session secret must contain at least 32 bytes",
		)
	}

	if config.TTL < time.Second ||
		config.TTL > 365*24*time.Hour ||
		config.TTL%time.Second != 0 {

		return nil, fmt.Errorf(
			"session TTL must be between one second and one year, in whole seconds",
		)
	}

	if !config.Secure &&
		(strings.HasPrefix(config.CookieName, "__Host-") ||
			strings.HasPrefix(config.CookieName, "__Secure-")) {

		return nil, fmt.Errorf(
			"secure cookie prefix requires HTTPS",
		)
	}

	secret := make([]byte, len(config.Secret))
	copy(secret, config.Secret)

	return &Affinity{
		cookieName: config.CookieName,
		ttl:        config.TTL,
		secret:     secret,
		secure:     config.Secure,
	}, nil
}

func (a *Affinity) sign(payload []byte) []byte {

	mac := hmac.New(sha256.New, a.secret)

	mac.Write([]byte("loadbalancer-affinity-v1"))
	mac.Write([]byte{0})
	mac.Write([]byte(a.cookieName))
	mac.Write([]byte{0})

	mac.Write(payload)

	return mac.Sum(nil)
}

func (a *Affinity) generate(
	now time.Time,
) (string, string, time.Time, error) {

	var token [tokenSize]byte

	if _, err := rand.Read(
		token[:sessionIDSize],
	); err != nil {

		return "", "", time.Time{}, fmt.Errorf(
			"failed to generate session identifier: %w",
			err,
		)
	}

	expiresAt := now.Add(a.ttl).Truncate(time.Second)

	binary.BigEndian.PutUint64(
		token[sessionIDSize:payloadSize],
		uint64(expiresAt.Unix()),
	)

	signature := a.sign(token[:payloadSize])

	copy(
		token[payloadSize:],
		signature,
	)

	cookieValue := base64.RawURLEncoding.EncodeToString(
		token[:],
	)

	sessionKey := base64.RawURLEncoding.EncodeToString(
		token[:sessionIDSize],
	)

	return sessionKey, cookieValue, expiresAt, nil
}

func (a *Affinity) validate(
	value string,
	now time.Time,
) (string, bool) {

	expectedLength := base64.RawURLEncoding.EncodedLen(
		tokenSize,
	)

	if len(value) != expectedLength {
		return "", false
	}

	token, err := base64.RawURLEncoding.DecodeString(
		value,
	)

	if err != nil || len(token) != tokenSize {
		return "", false
	}

	payload := token[:payloadSize]
	signature := token[payloadSize:]

	expectedSignature := a.sign(payload)

	if !hmac.Equal(signature, expectedSignature) {
		return "", false
	}

	expiration := int64(
		binary.BigEndian.Uint64(
			payload[sessionIDSize:],
		),
	)

	if now.Unix() >= expiration {
		return "", false
	}

	sessionKey := base64.RawURLEncoding.EncodeToString(
		payload[:sessionIDSize],
	)

	return sessionKey, true
}

func (a *Affinity) Resolve(
	w http.ResponseWriter,
	r *http.Request,
) (string, error) {

	now := time.Now()

	cookie, err := r.Cookie(a.cookieName)

	if err == nil {

		if key, valid := a.validate(
			cookie.Value,
			now,
		); valid {

			return key, nil
		}
	}

	key, value, expiresAt, err := a.generate(now)

	if err != nil {
		return "", err
	}

	http.SetCookie(w, &http.Cookie{
		Name:  a.cookieName,
		Value: value,

		Path: "/",

		Expires: expiresAt,
		MaxAge:  int(a.ttl / time.Second),

		HttpOnly: true,

		Secure: a.secure,

		SameSite: http.SameSiteLaxMode,
	})

	return key, nil
}

func KeyFromContext(
	ctx context.Context,
) (string, bool) {

	key, ok := ctx.Value(affinityKey).(string)

	return key, ok && key != ""
}

func (a *Affinity) Middleware(
	next http.Handler,
) http.Handler {

	return http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {

			key, err := a.Resolve(w, r)

			if err != nil {

				http.Error(
					w,
					"Failed to initialize session",
					http.StatusInternalServerError,
				)

				return
			}

			ctx := context.WithValue(
				r.Context(),
				affinityKey,
				key,
			)

			next.ServeHTTP(
				w,
				r.WithContext(ctx),
			)
		},
	)
}
