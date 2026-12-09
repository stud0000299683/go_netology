// Пакет password прячет bcrypt от сервиса регистрации.
package password

import "golang.org/x/crypto/bcrypt"

// Hash возвращает bcrypt-хеш. Стоимость — стандартная для библиотеки.
func Hash(raw string) (string, error) {
	sum, err := bcrypt.GenerateFromPassword([]byte(raw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(sum), nil
}

// Compare сверяет пароль с хешем.
func Compare(hash, raw string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(raw))
}
