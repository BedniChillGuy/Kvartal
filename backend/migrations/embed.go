// Package migrations встраивает SQL-файлы миграций в исполняемый файл сервера.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
