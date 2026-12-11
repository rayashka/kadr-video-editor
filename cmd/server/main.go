package main

import (
	"context"
	"errors"
	"kadr-video-editor/internal/api"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// resolveRoot определяет корневой каталог приложения независимо от того,
// откуда запущен бинарник:
//  1. переменная окружения KADR_ROOT (используется в Docker);
//  2. текущая рабочая директория, если в ней есть каталог web/;
//  3. каталог исполняемого файла, если рядом лежит web/;
//  4. иначе — текущая рабочая директория (прежнее поведение).
func resolveRoot() string {
	if v := strings.TrimSpace(os.Getenv("KADR_ROOT")); v != "" {
		return v
	}
	if wd, err := os.Getwd(); err == nil {
		if info, err := os.Stat(filepath.Join(wd, "web")); err == nil && info.IsDir() {
			return wd
		}
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if info, err := os.Stat(filepath.Join(dir, "web")); err == nil && info.IsDir() {
			return dir
		}
	}
	wd, _ := os.Getwd()
	return wd
}

func main() {
	root := resolveRoot()
	for _, d := range []string{"uploads", "outputs"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			log.Fatal(err)
		}
	}
	addr := os.Getenv("KADR_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	srv := &http.Server{
		Addr:    addr,
		Handler: api.New(root),
		// Загрузка файлов и рендер могут идти долго, поэтому полный
		// ReadTimeout/WriteTimeout не задаём; защищаем только медленные
		// заголовки и «зависшие» idle-соединения.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		log.Printf("Mini Video Editor: http://localhost%s (корень: %s)", addr, root)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	case <-ctx.Done():
		log.Println("Получен сигнал остановки, завершаем работу…")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("Принудительная остановка: %v", err)
		}
	}
}
