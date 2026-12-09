// Пакет userid хранит id пользователя в context HTTP-запроса.
// Туда его кладёт проверка JWT, а gRPC-клиент Ledger читает и передаёт в метаданных.
package userid

import "context"

type key struct{}

// With кладёт id в context.
func With(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, key{}, id)
}

// From читает id. Второй результат false, если id нет или он неположительный.
func From(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(key{}).(int64)
	if !ok || id <= 0 {
		return 0, false
	}
	return id, true
}
