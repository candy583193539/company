package main

import (
	"bufio"
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"njhuanwu-web/internal/auth"
	"njhuanwu-web/internal/db"
	"njhuanwu-web/internal/handlers"
)

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.Index(line, "=")
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.Trim(strings.TrimSpace(line[idx+1:]), `"'`)
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func main() {
	loadDotEnv(".env")

	port := envOr("PORT", "8081")
	dbPath := envOr("DB_PATH", "data/site.db")
	templatesDir := envOr("TEMPLATES_DIR", "web/templates")
	staticDir := envOr("STATIC_DIR", "web/static")
	uploadsDir := envOr("UPLOADS_DIR", "uploads")
	checkDir := envOr("CHECK_DIR", "check")
	adminPath := envOr("ADMIN_PATH", "/admin")
	baseURL := envOr("SITE_URL", "")
	secureCookie := envOr("SECURE_COOKIE", "false") == "true"

	store, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("failed to open sqlite db (%s): %v", dbPath, err)
	}
	defer store.Close()

	secretFile := filepath.Join(filepath.Dir(dbPath), ".session_secret")
	authMgr, err := auth.NewManager(secretFile, os.Getenv("SESSION_SECRET"), secureCookie)
	if err != nil {
		log.Fatalf("failed to init auth manager: %v", err)
	}

	srv := handlers.NewServer(store, authMgr, handlers.Config{
		SiteKey:      "njhuanwu",
		TemplatesDir: templatesDir,
		StaticDir:    staticDir,
		UploadsDir:   uploadsDir,
		CheckDir:     checkDir,
		AdminPath:    adminPath,
		BaseURL:      baseURL,
	})

	httpServer := &http.Server{
		Addr:              net.JoinHostPort(os.Getenv("LISTEN_HOST"), port),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("[njhuanwu] server listening on %s (admin: %s)", httpServer.Addr, adminPath)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Println("[njhuanwu] shutting down gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
