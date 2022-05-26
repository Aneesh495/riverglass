package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"riverglass/internal/artifact"
	"riverglass/internal/workbench"
	"riverglass/poker"
)

func serve(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:7310", "listen address")
	web := fs.String("web", "web/dist", "compiled frontend directory")
	modelPath := fs.String("model", "build/model.json", "learned model file; empty selects baseline")
	roomPath := fs.String("rooms", "build/rooms", "room snapshots directory; empty keeps tables in memory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(*web, "index.html")); err != nil {
		return fmt.Errorf("frontend missing; run make web: %w", err)
	}
	var model *poker.Model
	if *modelPath != "" {
		model = &poker.Model{}
		if err := artifact.ReadJSON(*modelPath, model); err != nil {
			return err
		}
	}
	store, err := workbench.NewTableStore(model, *roomPath)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           workbench.Handler(store, http.FileServer(http.Dir(*web))),
		ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	fmt.Printf("Riverglass listening at http://%s\n", listener.Addr())
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
