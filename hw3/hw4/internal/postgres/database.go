package postgres

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	migrate "github.com/rubenv/sql-migrate"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

func OpenPostgres(databaseURL string) (*sql.DB, error) {
	if databaseURL == "" {
		return nil, errors.New("no name of database")
	}
	// Открываем подключение к базе.
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL: %w", err)
	}

	// Проверяем работу базы контекстом, пингуем.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("ping PostgreSQL: %w", err)
	}

	// Говорим системе, где взять файлы.
	source := &migrate.EmbedFileSystemMigrationSource{
		FileSystem: migrationFiles,
		Root:       "migrations",
	}
	// Говорим, что делать: подключаемся с таймаутом к базе, задаем диалект SQL, по сути поднимаем базу с помощью миграций.
	if _, err := migrate.ExecContext(ctx, db, "postgres", source, migrate.Up); err != nil {
		db.Close()
		return nil, fmt.Errorf("err with PostgreSQL migrations: %w", err)
	}

	return db, nil
}
