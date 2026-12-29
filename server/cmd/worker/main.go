// 扫描 worker 入口。无状态，可水平扩展（docker compose replicas / 多进程）。
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/google/uuid"

	"dsc-platform/server/internal/secret"
	"dsc-platform/server/internal/store"
	"dsc-platform/server/internal/worker"
)

func main() {
	dsn := os.Getenv("DSC_DATABASE_URL")
	if dsn == "" {
		log.Fatal("缺少 DSC_DATABASE_URL")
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

	id := os.Getenv("WORKER_ID")
	if id == "" {
		host, _ := os.Hostname()
		id = fmt.Sprintf("%s-%s", host, uuid.NewString()[:8])
	}
	worker.New(id, s, box).Run(ctx)
}
