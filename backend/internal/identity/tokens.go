package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const accessTTL = 15 * time.Minute
const refreshTTL = 30 * 24 * time.Hour
const issuer = "frotacerta-api"
const audience = "frotacerta-clients"

type claims struct {
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}
type Tokens struct {
	key []byte
	now func() time.Time
}

func NewTokens(key string) (*Tokens, error) {
	if len(key) < 32 {
		return nil, ErrValidation
	}
	return &Tokens{key: []byte(key), now: time.Now}, nil
}
func (t *Tokens) access(uid, sid uuid.UUID) (string, error) {
	now := t.now()
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims{SessionID: sid.String(), RegisteredClaims: jwt.RegisteredClaims{Subject: uid.String(), Issuer: issuer, Audience: jwt.ClaimStrings{audience}, ID: uuid.NewString(), IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(accessTTL))}}).SignedString(t.key)
}
func (t *Tokens) parse(raw string) (uuid.UUID, uuid.UUID, error) {
	c := new(claims)
	token, err := jwt.ParseWithClaims(raw, c, func(*jwt.Token) (any, error) { return t.key, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithAudience(audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(t.now))
	if err != nil || token == nil || !token.Valid {
		return uuid.Nil, uuid.Nil, ErrCredentials
	}
	uid, e1 := uuid.Parse(c.Subject)
	sid, e2 := uuid.Parse(c.SessionID)
	if e1 != nil || e2 != nil || uid == uuid.Nil || sid == uuid.Nil {
		return uuid.Nil, uuid.Nil, ErrCredentials
	}
	return uid, sid, nil
}
func newRefresh(sid uuid.UUID) (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	raw := sid.String() + "." + base64.RawURLEncoding.EncodeToString(b)
	return raw, digest(raw), nil
}
func digest(s string) []byte { sum := sha256.Sum256([]byte(s)); return sum[:] }
func refreshID(raw string) (uuid.UUID, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 2 || len(parts[1]) != 43 {
		return uuid.Nil, ErrCredentials
	}
	id, err := uuid.Parse(parts[0])
	if err != nil || id == uuid.Nil {
		return uuid.Nil, ErrCredentials
	}
	return id, nil
}
