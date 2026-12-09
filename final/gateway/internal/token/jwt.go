// Пакет token проверяет JWT, который выпустил сервис Auth.
// Claim sub — это id пользователя. Секрет тот же, что JWT_SECRET у Auth.
package token

import (
	"errors"
	"strconv"

	"github.com/golang-jwt/jwt/v5"
)

type claims struct {
	jwt.RegisteredClaims
}

// Parse проверяет подпись HMAC-SHA256 и срок действия, затем возвращает id из sub.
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
