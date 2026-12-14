package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Distales/go-final-project/pkg/api"
	"github.com/Distales/go-final-project/pkg/db"
)

func run() error {
	port := os.Getenv("TODO_PORT")
	if port == "" {
		port = "7540"
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return errors.New("TODO_PORT должен быть числом от 1 до 65535")
	}
	path := os.Getenv("TODO_DBFILE")
	if path == "" {
		path = "scheduler.db"
	}
	store, err := db.Open(path)
	if err != nil {
		return err
	}
	defer store.Close()
	handler, err := api.New(store, os.Getenv("TODO_PASSWORD"), "web")
	if err != nil {
		return err
	}
	server := &http.Server{Addr: ":" + port, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	result := make(chan error, 1)
	go func() { result <- server.ListenAndServe() }()
	log.Printf("Планировщик доступен: http://localhost:%s/", port)
	select {
	case err := <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
