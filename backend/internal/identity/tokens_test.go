package identity

import (
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func TestTokenValidation(t *testing.T) {
	key := strings.Repeat("k", 32)
	tokens, e := NewTokens(key)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC().Truncate(time.Second)
	tokens.now = func() time.Time { return now }
	uid, sid := uuid.New(), uuid.New()
	raw, e := tokens.access(uid, sid)
	if e != nil {
		t.Fatal(e)
	}
	parsedUID, parsedSID, e := tokens.parse(raw)
	if e != nil || parsedUID != uid || parsedSID != sid {
		t.Fatal("valid token rejected", e)
	}
	t.Run("expired", func(t *testing.T) {
		other := *tokens
		other.now = func() time.Time { return now.Add(accessTTL + time.Second) }
		if _, _, e := other.parse(raw); e == nil {
			t.Fatal("expired token accepted")
		}
	})
	base := claims{SessionID: sid.String(), RegisteredClaims: jwt.RegisteredClaims{Subject: uid.String(), Issuer: issuer, Audience: jwt.ClaimStrings{audience}, ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)), IssuedAt: jwt.NewNumericDate(now)}}
	for _, tt := range []struct {
		name   string
		modify func(*claims)
		method jwt.SigningMethod
		key    string
	}{
		{"wrong_signature", func(*claims) {}, jwt.SigningMethodHS256, strings.Repeat("z", 32)},
		{"wrong_algorithm", func(*claims) {}, jwt.SigningMethodHS384, key},
		{"wrong_issuer", func(c *claims) { c.Issuer = "outsider" }, jwt.SigningMethodHS256, key},
		{"wrong_audience", func(c *claims) { c.Audience = jwt.ClaimStrings{"outsider"} }, jwt.SigningMethodHS256, key},
		{"missing_expiry", func(c *claims) { c.ExpiresAt = nil }, jwt.SigningMethodHS256, key},
		{"invalid_subject", func(c *claims) { c.Subject = "invalid" }, jwt.SigningMethodHS256, key},
		{"invalid_session", func(c *claims) { c.SessionID = "invalid" }, jwt.SigningMethodHS256, key},
		{"future_issued", func(c *claims) { c.IssuedAt = jwt.NewNumericDate(now.Add(time.Hour)) }, jwt.SigningMethodHS256, key},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := base
			tt.modify(&c)
			raw, e := jwt.NewWithClaims(tt.method, c).SignedString([]byte(tt.key))
			if e != nil {
				t.Fatal(e)
			}
			if _, _, e = tokens.parse(raw); e == nil {
				t.Fatal("invalid token accepted")
			}
		})
	}
	if _, e := NewTokens("short"); e == nil {
		t.Fatal("short key accepted")
	}
}
func TestRefreshAndPasswordRules(t *testing.T) {
	sid := uuid.New()
	raw, hash, e := newRefresh(sid)
	if e != nil || len(hash) != 32 {
		t.Fatal(e)
	}
	id, e := refreshID(raw)
	if e != nil || id != sid {
		t.Fatal("bad refresh")
	}
	for _, bad := range []string{"", sid.String(), sid.String() + ".short", uuid.Nil.String() + "." + strings.Repeat("x", 43)} {
		if _, e := refreshID(bad); e == nil {
			t.Fatal("invalid refresh accepted")
		}
	}
	for _, tt := range []struct {
		password string
		valid    bool
	}{{"short", false}, {strings.Repeat("a", 12), true}, {strings.Repeat("a", 72), true}, {strings.Repeat("a", 73), false}} {
		if validPassword(tt.password) != tt.valid {
			t.Fatal("password length rule")
		}
	}
}
func TestProfilesAndLimiter(t *testing.T) {
	for _, role := range []string{"DIRETORIA", "FINANCEIRO", "GESTOR_FROTA", "MANUTENCAO", "OFICINA", "MOTORISTA", "UNKNOWN"} {
		u := User{Role: role, Active: true}
		if allowed(u, "users.manage") != (role == "DIRETORIA") {
			t.Fatal("unexpected administration permission", role)
		}
	}
	h := &Handler{attempts: map[string]window{}}
	now := time.Now()
	for i := 0; i < 20; i++ {
		if !h.allowAttempt("client", now) {
			t.Fatal("throttled too early")
		}
	}
	if h.allowAttempt("client", now) {
		t.Fatal("limit bypassed")
	}
	if !h.allowAttempt("other", now) {
		t.Fatal("clients not isolated")
	}
	if !h.allowAttempt("client", now.Add(time.Minute)) {
		t.Fatal("limit did not expire")
	}
}
