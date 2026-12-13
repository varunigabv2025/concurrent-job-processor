package main

import (
	"context"
	"embed"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/varunigabv2025/concurrent-job-processor/api"
	"github.com/varunigabv2025/concurrent-job-processor/worker"
)

//go:embed web/*
var dashboard embed.FS

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := flag.String("addr", "0.0.0.0:"+port, "listen address")
	n := flag.Int("workers", 3, "workers (1-128)")
	q := flag.Int("queue", 64, "queue capacity (1-10000)")
	retries := flag.Int("retries", 2, "extra attempts (0-10)")
	delay := flag.Duration("delay", 350*time.Millisecond, "demo latency per attempt (0-1m)")
	grace := flag.Duration("grace", 15*time.Second, "shutdown budget")
	flag.Parse()
	if *grace <= 0 {
		log.Fatal("grace must be positive")
	}
	p, err := worker.New(*n, *q, *retries, *delay)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/", api.New(p))
	mux.Handle("GET /web/", http.FileServer(http.FS(dashboard)))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, dashboard, "web/index.html")
	})
	srv := &http.Server{
		Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second,
		IdleTimeout: 60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener := make(chan error, 1)
	go func() { listener <- srv.ListenAndServe() }()
	log.Printf("GoTask listening on %s with %d workers", *addr, *n)
	select {
	case err = <-listener:
	case <-ctx.Done():
		stop()
	}
	deadline, cancel := context.WithTimeout(context.Background(), *grace)
	defer cancel()
	if e := srv.Shutdown(deadline); e != nil {
		log.Print(e)
		srv.Close()
	}
	if e := p.Shutdown(deadline); e != nil {
		log.Print(e)
	}
	if err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
