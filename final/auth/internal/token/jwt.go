// Пакет token выпускает и проверяет JWT.
// Gateway проверяет подпись тем же секретом и читает пользователя из claim sub.
package token

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Issuer подписывает токены HMAC-SHA256.
type Issuer struct {
	secret []byte
	ttl    time.Duration
}

type claims struct {
	jwt.RegisteredClaims
	Email string `json:"email"`
}

// New готовит выпуск токенов. secret не должен быть пустым, ttl — положительным.
func New(secret []byte, ttl time.Duration) Issuer {
	return Issuer{secret: secret, ttl: ttl}
}

// Issue кладёт id пользователя в sub и ограничивает время жизни.
func (i Issuer) Issue(userID int64, email string) (string, error) {
	now := time.Now()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(i.ttl)),
		},
		Email: email,
	})
	return token.SignedString(i.secret)
}

// Parse проверяет подпись и срок, затем возвращает id из sub.
func Parse(raw string, secret []byte) (int64, error) {
	parsed, err := jwt.ParseWithClaims(raw, &claims{}, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("неожиданный способ подписи")
		}
		return secret, nil
	})
	if err != nil || !parsed.Valid {
		return 0, errors.New("токен недействителен")
	}
	body, ok := parsed.Claims.(*claims)
	if !ok {
		return 0, errors.New("токен недействителен")
	}
	id, err := strconv.ParseInt(body.Subject, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("токен недействителен")
	}
	return id, nil
}
