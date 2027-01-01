// A Kroki companion for static, self-contained iso-topology scenes.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

const version = "0.36.0" // renderer version advertised to Kroki
const maxSource = 256 << 10
const renderLimit = 12 * time.Second

type renderer func(context.Context, []byte, string) ([]byte, error)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "worker" {
		if err := restrictWorker(); err != nil {
			os.Exit(3)
		}
		if os.Args[2] == "--check" {
			return
		}
		src, err := io.ReadAll(io.LimitReader(os.Stdin, maxSource+1))
		if err != nil || len(src) > maxSource {
			os.Exit(1)
		}
		svg, err := draw(src, os.Args[2])
		if err != nil {
			os.Stdout.WriteString(err.Error())
			os.Exit(2)
		}
		os.Stdout.WriteString(svg)
		return
	}
	gateway := os.Getenv("KROKI_GATEWAY_URL")
	if gateway == "" {
		gateway = "http://kroki:8000"
	}
	u, err := url.Parse(gateway)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		log.Fatal("invalid KROKI_GATEWAY_URL")
	}
	host := os.Getenv("KROKI_ADVERTISED_HOST")
	if host == "" {
		host = "isotopo"
	}
	token := os.Getenv("KROKI_COMPANION_REGISTRATION_TOKEN")
	if token == "" {
		log.Fatal("Set KROKI_COMPANION_REGISTRATION_TOKEN on both containers")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Never advertise an unusable renderer or fall back to unrestricted execution.
	check, cancelCheck := context.WithTimeout(ctx, renderLimit)
	_, err = worker(check, nil, "--check")
	cancelCheck()
	if err != nil {
		log.Fatal("worker startup failed. Check Linux seccomp and thread synchronization support: ", err)
	}
	srv := &http.Server{Addr: ":8080", Handler: handler(worker), ReadTimeout: 8 * time.Second, WriteTimeout: 22 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 32 << 10}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	registry{gateway, host, token}.run(ctx)
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	srv.Shutdown(shutdown)
}

// Render each request in a disposable process. Never pass the gateway token,
// a source path, or operator-supplied environment variables to the child.
func worker(ctx context.Context, src []byte, projection string) ([]byte, error) {
	return runWorker(ctx, bytes.NewReader(src), projection)
}

func runWorker(ctx context.Context, input io.Reader, projection string) ([]byte, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, exe, "worker", projection)
	cmd.Env = []string{"GOMEMLIMIT=192MiB", "GOMAXPROCS=2"}
	cmd.Stdin = input
	var out bytes.Buffer
	cmd.Stdout = &out
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 2 && out.Len() > 0 && out.Len() < 180 {
		return nil, badSource(out.String())
	}
	return out.Bytes(), err
}

type badSource string

func (b badSource) Error() string { return string(b) }

func handler(render renderer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"status": "pass", "version": map[string]string{"isotopo": version}})
	})
	slots := make(chan struct{}, 2)
	mux.HandleFunc("POST /isotopo/svg", func(w http.ResponseWriter, r *http.Request) {
		fail := func(status int, msg string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]string{"error": msg})
		}
		p := r.URL.Query().Get("projection")
		if p != "" && p != "iso" && p != "top" {
			fail(400, "Use projection=top or projection=iso")
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSource))
		if err != nil {
			fail(413, "Send at most 256 KiB of scene YAML")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), renderLimit)
		defer cancel()
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		case <-ctx.Done():
			fail(503, "Renderer busy")
			return
		}
		svg, err := render(ctx, b, p)
		var invalid badSource
		switch {
		case errors.As(err, &invalid):
			fail(400, invalid.Error())
		case errors.Is(err, context.DeadlineExceeded):
			fail(504, "Render timed out")
		case err != nil:
			fail(503, "Rendering unavailable")
		default:
			w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; font-src data:")
			w.Write(svg)
		}
	})
	return mux
}
