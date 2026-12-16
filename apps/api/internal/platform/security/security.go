// Package security holds the concrete crypto behind the service layer's
// PasswordHasher and TokenIssuer ports.
package security

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// BcryptHasher hashes passwords with bcrypt at a fixed cost.
type BcryptHasher struct{ Cost int }

func (h BcryptHasher) Hash(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), h.Cost)
	return string(b), err
}

func (h BcryptHasher) Compare(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// JWT issues and verifies HS256 session tokens whose subject is the user id.
type JWT struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

func NewJWT(secret string, ttl time.Duration) *JWT {
	return &JWT{secret: []byte(secret), ttl: ttl, now: time.Now}
}

const issuer = "habit-shaper"

// claims adds the session version to the registered claims. A token is only
// honoured while its version matches the user's current token_version.
type claims struct {
	jwt.RegisteredClaims
	Version int `json:"ver"`
}

// Session is what a valid token proves: who is calling, and which
// generation of their sessions the token belongs to.
type Session struct {
	UserID  int64
	Version int
}

func (j *JWT) Issue(userID int64, version int) (string, time.Time, error) {
	now := j.now()
	exp := now.Add(j.ttl)
	c := claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			Issuer:    issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
		Version: version,
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(j.secret)
	return token, exp, err
}

var ErrInvalidToken = errors.New("invalid token")

// Verify returns the session carried by a valid, unexpired token. Only HS256
// is accepted, so a token claiming "alg: none" or an asymmetric algorithm is
// rejected before its signature is looked at.
func (j *JWT) Verify(raw string) (Session, error) {
	c := &claims{}
	_, err := jwt.ParseWithClaims(raw, c, func(*jwt.Token) (any, error) { return j.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(j.now),
	)
	if err != nil {
		return Session{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	id, err := strconv.ParseInt(c.Subject, 10, 64)
	if err != nil || id <= 0 {
		return Session{}, ErrInvalidToken
	}
	return Session{UserID: id, Version: c.Version}, nil
}
