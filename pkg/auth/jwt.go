// Package auth provides JWT generation and validation using only the Go
// standard library (crypto/hmac + crypto/sha256). No external JWT library required.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Sentinel errors returned by Validate.
var (
	ErrTokenExpired   = errors.New("token expired")
	ErrTokenInvalid   = errors.New("token invalid")
	ErrTokenMalformed = errors.New("token malformed")
)

// Claims represents the JWT payload fields this framework uses.
type Claims struct {
	// Subject is typically the user's ID or email.
	Subject   string `json:"sub"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
	// Extra holds any additional claims you need (roles, plan, etc.).
	Extra map[string]any `json:"extra,omitempty"`
}

// JWT manages token creation and validation using HMAC-SHA256.
type JWT struct {
	secret []byte
}

// New creates a JWT manager with the given secret key.
// In production, read the secret from an environment variable.
func New(secret string) *JWT {
	return &JWT{secret: []byte(secret)}
}

// pre-encoded static JWT header: {"alg":"HS256","typ":"JWT"}
var encodedHeader = base64.RawURLEncoding.EncodeToString(
	[]byte(`{"alg":"HS256","typ":"JWT"}`),
)

// Generate creates a signed JWT for the given subject valid for ttl duration.
// Extra claims are optional key-value pairs embedded in the payload.
func (j *JWT) Generate(subject string, ttl time.Duration, extra map[string]any) (string, error) {
	now := time.Now()
	claims := Claims{
		Subject:   subject,
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(ttl).Unix(),
		Extra:     extra,
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("jwt: marshal claims: %w", err)
	}
	encPayload := base64.RawURLEncoding.EncodeToString(payload)
	signingInput := encodedHeader + "." + encPayload
	sig := j.sign(signingInput)
	return signingInput + "." + sig, nil
}

// Validate parses and validates the token string.
// Returns the claims on success, or a sentinel error on failure.
func (j *JWT) Validate(token string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, ErrTokenMalformed
	}

	signingInput := parts[0] + "." + parts[1]
	expected := j.sign(signingInput)

	// Constant-time comparison to prevent timing attacks.
	if !hmac.Equal([]byte(parts[2]), []byte(expected)) {
		return nil, ErrTokenInvalid
	}

	rawPayload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrTokenMalformed
	}

	var claims Claims
	if err := json.Unmarshal(rawPayload, &claims); err != nil {
		return nil, ErrTokenMalformed
	}

	if time.Now().Unix() > claims.ExpiresAt {
		return nil, ErrTokenExpired
	}

	return &claims, nil
}

func (j *JWT) sign(input string) string {
	mac := hmac.New(sha256.New, j.secret)
	mac.Write([]byte(input))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
