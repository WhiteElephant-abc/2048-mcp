package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/WhiteElephant-abc/2048-mcp/internal/replay"
	"github.com/spf13/pflag"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	pfs := pflag.NewFlagSet("2048-replay", pflag.ExitOnError)
	pfs.SetOutput(os.Stderr)
	format := pfs.StringP("format", "f", "web", "output format: web or video")
	listen := pfs.StringP("listen", "l", "127.0.0.1:8081", "web listen address")
	outPath := pfs.StringP("out", "o", "", "video output path (default replay.mp4)")
	themeName := pfs.StringP("theme", "t", "adwaita", "theme: adwaita, tango, or classic")
	holdMs := pfs.IntP("hold-ms", "d", 300, "pause after each step in milliseconds")
	gameID := pfs.Uint64P("game", "g", 0, "only replay this game id (0 replays all)")
	width := pfs.IntP("width", "w", 1920, "video width")
	height := pfs.IntP("height", "H", 1080, "video height")
	fps := pfs.IntP("fps", "r", 60, "video frames per second")
	help := pfs.BoolP("help", "h", false, "show help")
	pfs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: 2048-replay [options] events.jsonl")
		fmt.Fprintln(os.Stderr)
		pfs.PrintDefaults()
	}
	_ = pfs.Parse(os.Args[1:])
	if *help {
		pfs.Usage()
		return
	}

	if pfs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "replay: exactly one events.jsonl file is required")
		pfs.Usage()
		os.Exit(2)
	}
	if *holdMs < 0 {
		fail(fmt.Errorf("hold-ms must not be negative"))
	}
	theme, ok := replay.ThemeByName(*themeName)
	if !ok {
		fail(fmt.Errorf("unknown theme %q", *themeName))
	}
	if *format != "web" && *format != "video" {
		fail(fmt.Errorf("unknown format %q", *format))
	}

	input, err := os.Open(pfs.Arg(0))
	if err != nil {
		fail(err)
	}
	defer input.Close()

	builder := replay.NewBuilder(*holdMs, *gameID)

	if *format == "web" {
		var steps []replay.Step
		err := replay.Scan(input, func(ev replay.Event) error {
			step, err := builder.Add(ev)
			if err != nil {
				return err
			}
			if step != nil {
				steps = append(steps, *step)
			}
			return nil
		})
		if err != nil {
			fail(err)
		}
		handler, err := replay.NewWebHandler(steps, theme)
		if err != nil {
			fail(err)
		}
		runWebServer(*listen, handler, steps, builder.ElapsedMs())
		return
	}

	out := *outPath
	if out == "" {
		out = "replay.mp4"
	}
	video, err := replay.NewVideo(out, *width, *height, *fps, theme)
	if err != nil {
		fail(err)
	}
	count := 0
	err = replay.Scan(input, func(ev replay.Event) error {
		step, err := builder.Add(ev)
		if err != nil {
			return err
		}
		if step == nil {
			return nil
		}
		count++
		return video.AddStep(step)
	})
	if err != nil {
		video.Abort()
		fail(err)
	}
	if count == 0 {
		video.Abort()
		fail(fmt.Errorf("no replayable events"))
	}
	if err := video.Close(); err != nil {
		fail(err)
	}
	fmt.Fprintf(os.Stderr, "wrote %s: %d steps, %d frames, %s\n", out, count, video.Frames(), time.Duration(builder.ElapsedMs())*time.Millisecond)
}

func runWebServer(listen string, handler http.Handler, steps []replay.Step, elapsedMs int) {
	srv := &http.Server{
		Addr:              listen,
		Handler:           handler,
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
	slog.Info("replay web server listening",
		"url", "http://"+listen+"/",
		"steps", len(steps),
		"duration", time.Duration(elapsedMs)*time.Millisecond,
	)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "replay:", err)
	os.Exit(1)
}
