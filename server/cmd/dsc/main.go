// dsc 一体化入口（EASM 式单包部署）：单二进制同端口提供
// 控制台 UI（embed 静态产物）+ /api + /open/v1 + /healthz，worker 并入同进程。
// 直接执行：二进制旁放置 dsc.env（自动加载，不覆盖已有环境变量）后 ./dsc 即可。
package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"dsc-platform/server/internal/api"
	"dsc-platform/server/internal/secret"
	"dsc-platform/server/internal/store"
	"dsc-platform/server/internal/webui"
	"dsc-platform/server/internal/worker"
)

// loadEnvFile 加载 dsc.env：先可执行文件同目录，再工作目录（release 符号链接布局），
// 不覆盖已有环境变量（KEY=VALUE，# 注释，忽略空行）。
func loadEnvFile() {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, wd)
	}
	var f *os.File
	var err error
	for _, d := range dirs {
		f, err = os.Open(filepath.Join(d, "dsc.env"))
		if err == nil {
			break
		}
	}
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
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.Trim(strings.TrimSpace(v), `"'`)
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
	log.Printf("已加载同目录 dsc.env")
}

func main() {
	loadEnvFile()

	dsn := os.Getenv("DSC_DATABASE_URL")
	if dsn == "" {
		log.Fatal("缺少 DSC_DATABASE_URL（环境变量或二进制旁 dsc.env）")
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

	st, err := store.Open(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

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
		Store: st, Box: box, JWTSecret: []byte(jwtSecret),
		ReportDir: reportDir, AllowedOrigins: origins,
	}
	srv.SeedAdmin(ctx, os.Getenv("DSC_ADMIN_PASSWORD"))

	// 进程内 worker：与独立 worker 同一队列竞争语义（SKIP LOCKED），默认 2 并发
	n := 2
	if v, err := strconv.Atoi(os.Getenv("DSC_WORKERS")); err == nil && v > 0 && v <= 16 {
		n = v
	}
	host, _ := os.Hostname()
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("%s-aio%d-%d", host, i, os.Getpid())
		go worker.New(id, st, box).Run(ctx)
	}

	// 单端口一体化：/api、/open、/healthz 优先，其余回退 embed 控制台 UI
	mux := srv.Router().(*chi.Mux)
	mux.Mount("/", webui.Handler())

	addr := os.Getenv("DSC_API_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	httpSrv := &http.Server{
		Addr: addr, Handler: mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()
	log.Printf("DSC 一体化服务监听 %s（UI + API + Open API + worker×%d）", addr, n)
	if err := httpSrv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
