package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/WhiteElephant-abc/2048-mcp/internal/replay"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))

	format := flag.String("format", "web", "output format: web or video")
	listen := flag.String("listen", "127.0.0.1:8081", "web listen address")
	outPath := flag.String("out", "", "video output path (default replay.mp4)")
	themeName := flag.String("theme", "adwaita", "theme: adwaita, tango, or classic")
	holdMs := flag.Int("hold-ms", 300, "pause after each step in milliseconds")
	gameID := flag.Uint64("game", 0, "only replay this game id (0 replays all)")
	width := flag.Int("width", 1280, "video width")
	height := flag.Int("height", 720, "video height")
	fps := flag.Int("fps", 30, "video frames per second")
	flag.Parse()

	if flag.NArg() != 1 {
		fail(fmt.Errorf("usage: 2048-replay [flags] events.jsonl"))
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

	input, err := os.Open(flag.Arg(0))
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
