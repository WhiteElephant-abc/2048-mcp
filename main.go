package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/WhiteElephant-abc/2048-mcp/internal/server"
	"github.com/WhiteElephant-abc/2048-mcp/web"
	"github.com/spf13/pflag"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	pfs := pflag.NewFlagSet("2048-mcp", pflag.ExitOnError)
	pfs.SetOutput(os.Stderr)
	listen := pfs.StringP("listen", "l", "127.0.0.1:8080", "address to listen on")
	help := pfs.BoolP("help", "h", false, "show help")
	pfs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: 2048-mcp [--listen address]")
		fmt.Fprintln(os.Stderr)
		pfs.PrintDefaults()
	}
	_ = pfs.Parse(os.Args[1:])
	if *help {
		pfs.Usage()
		return
	}
	if pfs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "2048-mcp: unexpected argument:", pfs.Arg(0))
		pfs.Usage()
		os.Exit(2)
	}

	statePath := defaultStatePath()
	slog.Info("server starting", "listen", *listen, "state", statePath)

	store := server.NewStore(statePath)
	svc := server.NewService(store, os.Stdout)
	srv := &http.Server{
		Addr:              *listen,
		Handler:           server.NewHandler(svc, web.Files),
		ReadHeaderTimeout: 10 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		sig := <-stop
		slog.Info("shutting down", "signal", sig.String())
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		_ = srv.Close()
	}()

	slog.Info("listening",
		"web", "http://"+*listen+"/",
		"mcp", "http://"+*listen+"/mcp",
		"events", "http://"+*listen+"/events",
	)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func defaultStatePath() string {
	if dir := os.Getenv("XDG_STATE_HOME"); dir != "" {
		return filepath.Join(dir, "2048-mcp", "state.json")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".local", "state", "2048-mcp", "state.json")
	}
	return filepath.Join(os.TempDir(), "2048-mcp", "state.json")
}
