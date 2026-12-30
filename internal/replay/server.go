package replay

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/WhiteElephant-abc/2048-mcp/web"
)

func NewWebHandler(steps []Step, theme Theme) (http.Handler, error) {
	if len(steps) == 0 {
		return nil, errors.New("no replayable events")
	}
	indexHTML, err := fs.ReadFile(web.Files, "index.html")
	if err != nil {
		return nil, err
	}
	needle := `<script src="/app.js" type="module"></script>`
	html := string(indexHTML)
	if !strings.Contains(html, needle) {
		return nil, errors.New("app.js script tag not found in index.html")
	}
	html = strings.Replace(html, needle, `<script src="/replay-init.js"></script>`+"\n  "+needle, 1)
	indexBytes := []byte(html)

	initJS, err := json.Marshal(theme.Key)
	if err != nil {
		return nil, err
	}
	initScript := []byte("window.__REPLAY_THEME__ = " + string(initJS) + ";\n")

	files := http.FileServerFS(web.Files)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /events", replayEvents(steps))
	mux.HandleFunc("GET /replay-init.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(initScript)
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(indexBytes)
			return
		}
		files.ServeHTTP(w, r)
	})
	return mux, nil
}

func replayEvents(steps []Step) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming not supported", http.StatusInternalServerError)
			return
		}
		slog.Info("replay client connected", "remote", r.RemoteAddr, "steps", len(steps))
		defer slog.Info("replay client disconnected", "remote", r.RemoteAddr)

		h := w.Header()
		h.Set("Content-Type", "text/event-stream; charset=utf-8")
		h.Set("Cache-Control", "no-cache, no-transform")
		h.Set("Connection", "keep-alive")
		h.Set("X-Accel-Buffering", "no")

		started := time.Now()
		for _, step := range steps {
			wait := time.Until(started.Add(time.Duration(step.StartMs) * time.Millisecond))
			if wait > 0 {
				timer := time.NewTimer(wait)
				select {
				case <-r.Context().Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			} else if r.Context().Err() != nil {
				return
			}

			event := step.Type
			var payload any = step
			if step.Type == "restore" {
				event = "state"
				payload = struct {
					State State `json:"state"`
				}{State: step.State}
			}
			if err := writeReplaySSE(w, event, payload); err != nil {
				return
			}
			flusher.Flush()
		}

		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ticker.C:
				if _, err := io.WriteString(w, ": keep-alive\n\n"); err != nil {
					return
				}
				flusher.Flush()
			}
		}
	}
}

func writeReplaySSE(w io.Writer, event string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload)
	return err
}
