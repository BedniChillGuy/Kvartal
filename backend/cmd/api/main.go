// Точка входа сервера: читает настройки из переменных окружения,
// подключается к базе, применяет миграции и запускает HTTP-сервер.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"rental/internal/app"
	"rental/internal/db"
	"rental/internal/demo"
	"rental/internal/storage"
	"rental/migrations"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("сервер остановлен с ошибкой", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dbURL := env("DATABASE_URL", "postgres://rental:rental@localhost:5432/rental?sslmode=disable")
	secret := env("JWT_SECRET", "")
	if secret == "" {
		secret = "dev-secret-change-me"
		slog.Warn("JWT_SECRET не задан — используется секрет для разработки")
	}

	pool, err := db.Connect(ctx, dbURL, 60*time.Second)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool, migrations.FS); err != nil {
		return err
	}

	uploadDir := env("UPLOAD_DIR", "./data/uploads")
	if os.Getenv("DEMO_DATA") == "true" {
		if err := demo.SeedIfEmpty(ctx, pool, storage.NewDisk(uploadDir)); err != nil {
			return err
		}
	}

	srv := &http.Server{
		Addr: ":" + env("PORT", "8080"),
		Handler: app.NewRouter(pool, app.Config{
			JWTSecret: secret,
			TokenTTL:  24 * time.Hour,
			UploadDir: uploadDir,
			StaticDir: os.Getenv("STATIC_DIR"),
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
	}

	// Корректное завершение: по Ctrl+C или сигналу Docker сервер дорабатывает текущие запросы.
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	slog.Info("сервер запущен", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
