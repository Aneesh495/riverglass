package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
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
	site, err := loadSite(*web)
	if err != nil {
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
		Handler:           workbench.Handler(store, site),
		ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	clockContext, stopClocks := context.WithCancel(ctx)
	defer stopClocks()
	go store.RunTurnClocks(clockContext, func(err error) { log.Print(err) })
	fmt.Printf("Riverglass listening at http://%s\n", listener.Addr())
	err = server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func loadSite(directory string) (http.Handler, error) {
	const fileLimit = 1 << 20
	assets := make(map[string][]byte)
	for _, name := range []string{"index.html", "app.js", "contracts.js", "style.css"} {
		p := filepath.Join(directory, name)
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		info, err := f.Stat()
		if err != nil {
			f.Close()
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() > fileLimit {
			f.Close()
			return nil, fmt.Errorf("unsupported asset %s", name)
		}
		content, err := io.ReadAll(io.LimitReader(f, fileLimit+1))
		f.Close()
		if err != nil {
			return nil, err
		}
		if len(content) > fileLimit {
			return nil, fmt.Errorf("asset %s exceeds the size limit", name)
		}
		assets["/"+name] = content
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/" {
			path = "/index.html"
		}
		data, ok := assets[path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, filepath.Base(path), time.Time{}, bytes.NewReader(data))
	}), nil
}
