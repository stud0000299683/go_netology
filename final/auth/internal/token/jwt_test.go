package token

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestIssueAndParse(t *testing.T) {
	secret := []byte("test-secret")
	issuer := New(secret, time.Hour)
	raw, err := issuer.Issue(7, "demo@example.com")
	if err != nil {
		t.Fatalf("выпуск: %v", err)
	}
	id, err := Parse(raw, secret)
	if err != nil {
		t.Fatalf("разбор: %v", err)
	}
	if id != 7 {
		t.Fatalf("id = %d", id)
	}
}

func TestParseRejectsExpiredAndWrongSecret(t *testing.T) {
	secret := []byte("test-secret")
	issuer := New(secret, -time.Minute)
	raw, err := issuer.Issue(7, "demo@example.com")
	if err != nil {
		t.Fatalf("выпуск: %v", err)
	}
	if _, err := Parse(raw, secret); err == nil {
		t.Fatal("просроченный токен должен быть отклонён")
	}
	fresh, err := New(secret, time.Hour).Issue(7, "demo@example.com")
	if err != nil {
		t.Fatalf("выпуск: %v", err)
	}
	if _, err := Parse(fresh, []byte("other")); err == nil {
		t.Fatal("чужой секрет должен быть отклонён")
	}
	unsigned := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.RegisteredClaims{Subject: "7"})
	bad, err := unsigned.SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("подпись none: %v", err)
	}
	if _, err := Parse(bad, secret); err == nil {
		t.Fatal("alg none должен быть отклонён")
	}
}
