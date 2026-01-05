package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"assignment2/internal/server"
	"assignment2/internal/store"
	"assignment2/internal/worker"
)

func main() {
	start := time.Now()

	st := store.NewStore[string, string]()

	rc := server.NewRequestCounter()

	mux := server.NewMux(st, rc, start)

	srv := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	stopWorker := make(chan struct{})

	go worker.Start(func() (int64, int) {
		return rc.Get(), st.SnapshotCount()
	}, 5*time.Second, stopWorker)

	go func() {
		log.Printf("server starting on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("ListenAndServe: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit
	log.Println("shutdown signal received")

	close(stopWorker)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server Shutdown Failed:%+v", err)
	}
	log.Println("server exited properly")
}
