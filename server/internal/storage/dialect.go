package storage

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

type dialect interface {
	name() string
	open(ctx context.Context, dsn string) (*sql.DB, error)
	rebind(query string) string
	isUniqueViolation(err error) bool
	isForeignKeyViolation(err error) bool
}

// rebindDollar rewrites '?' bind placeholders outside single-quoted string literals to '$1', '$2', ...
func rebindDollar(query string) string {
	var b strings.Builder
	b.Grow(len(query) + 16)

	inSingleQuote := false
	paramIdx := 1
	for i := 0; i < len(query); i++ {
		ch := query[i]
		if ch == '\'' {
			b.WriteByte(ch)
			if inSingleQuote && i+1 < len(query) && query[i+1] == '\'' {
				b.WriteByte(query[i+1])
				i++
				continue
			}
			inSingleQuote = !inSingleQuote
			continue
		}
		if ch == '?' && !inSingleQuote {
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(paramIdx))
			paramIdx++
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}
