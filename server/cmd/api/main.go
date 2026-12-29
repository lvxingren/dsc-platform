// API 服务入口。无状态，可多副本。
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"dsc-platform/server/internal/api"
	"dsc-platform/server/internal/secret"
	"dsc-platform/server/internal/store"
)

func main() {
	dsn := os.Getenv("DSC_DATABASE_URL")
	if dsn == "" {
		log.Fatal("缺少 DSC_DATABASE_URL")
	}
	jwtSecret := os.Getenv("DSC_JWT_SECRET")
	if len(jwtSecret) < 32 {
		log.Fatal("DSC_JWT_SECRET 至少 32 字符")
	}
	box, err := secret.NewBox(os.Getenv("DSC_MASTER_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	s, err := store.Open(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()

	reportDir := os.Getenv("DSC_REPORT_DIR")
	if reportDir == "" {
		reportDir = "./reports"
	}
	origins := map[string]bool{}
	for _, o := range strings.Split(os.Getenv("DSC_ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			origins[o] = true
		}
	}
	if len(origins) == 0 {
		origins["http://localhost:3000"] = true
	}
	srv := &api.Server{
		Store: s, Box: box, JWTSecret: []byte(jwtSecret),
		ReportDir: reportDir, AllowedOrigins: origins,
	}
	srv.SeedAdmin(ctx, os.Getenv("DSC_ADMIN_PASSWORD"))

	addr := os.Getenv("DSC_API_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	httpSrv := &http.Server{
		Addr: addr, Handler: srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()
	log.Printf("API 监听 %s", addr)
	if err := httpSrv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
