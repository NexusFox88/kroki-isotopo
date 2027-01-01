package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func office(t *testing.T) []byte {
	t.Helper()
	b, e := os.ReadFile("examples/office.yaml")
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestGateway(t *testing.T) {
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" {
			t.Error("missing token")
		}
		switch r.Method + " " + r.URL.Path {
		case "POST /services":
			var req struct {
				Name, Host, Version string
				Formats             []string
				Port                int
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.Name != "isotopo" || req.Port != 8080 || req.Host != "service" || req.Version != version || strings.Join(req.Formats, ",") != "svg" {
				t.Error("invalid registration")
			}
			count++
			w.WriteHeader(201)
		case "PUT /services/isotopo/heartbeat":
			w.WriteHeader(404)
		default:
			t.Error("unexpected request")
		}
	}))
	defer srv.Close()
	g := registry{srv.URL, "service", "fixture"}
	ok, _ := g.refresh(t.Context(), false)
	ok, code := g.refresh(t.Context(), ok)
	if !ok || code != 201 || count != 2 {
		t.Fatal(ok, code, count)
	}
}
func TestScene(t *testing.T) {
	src := office(t)
	for _, p := range []string{"iso", "top"} {
		s, e := draw(src, p)
		if e != nil || !strings.Contains(s, "C17 · B08") || strings.Contains(s, `data-projection="top"`) != (p == "top") {
			t.Fatal(p, e)
		}
		for range 2 {
			s2, e := draw(src, p)
			if e != nil || s != s2 {
				t.Fatal("unstable render")
			}
		}
		changed := bytes.ReplaceAll(src, []byte("C17 · B08"), []byte("C17 · B09"))
		s2, e := draw(changed, p)
		if e != nil || !strings.Contains(s2, "C17 · B09") || strings.Contains(s2, "C17 · B08") || strings.Count(s2, "data-connector=") != strings.Count(s, "data-connector=") {
			t.Fatal("unexpected change")
		}
	}
}
func TestBadInput(t *testing.T) {
	for _, s := range []string{"---\n---\n", "foo: 1\n---\nx: true", "image: http://example.org", "label: ../file", "label: /etc/passwd", "label: <script>", "label: &a test\nother: *a"} {
		if _, err := draw(append([]byte(s+"\n"), office(t)...), ""); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	for _, s := range []string{`<script/>`, `<text onload="x"/>`, `<style>@import "remote"</style>`, `<path fill="url(https://example.org)"/>`, `<path fill="u\72l(test)"/>`, `<g xml:base="https://example.org"/>`, `<foreignObject/>`} {
		if safeSVG(`<svg xmlns="http://www.w3.org/2000/svg">` + s + "</svg>") {
			t.Error(s)
		}
	}
}
func TestResponses(t *testing.T) {
	h := handler(func(ctx context.Context, b []byte, p string) ([]byte, error) {
		if p == "top" {
			return nil, context.DeadlineExceeded
		}
		return nil, badSource("bad diagram")
	})
	for _, tc := range []struct {
		path      string
		n, status int
	}{{"", 1, 400}, {"?projection=unknown", 1, 400}, {"?projection=top", 1, 504}, {"", maxSource + 1, 413}} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/isotopo/svg"+tc.path, bytes.NewReader(make([]byte, tc.n))))
		if w.Code != tc.status || !json.Valid(w.Body.Bytes()) {
			t.Error(tc, w.Code)
		}
	}
}

// Launch the real worker entry point from the test executable.
func TestMain(m *testing.M) {
	if len(os.Args) == 3 && os.Args[1] == "worker" {
		if os.Getenv("KROKI_COMPANION_REGISTRATION_TOKEN") != "" {
			os.Exit(4)
		}
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestTimeoutReleasesWorker(t *testing.T) {
	t.Setenv("KROKI_COMPANION_REGISTRATION_TOKEN", "test-only")
	if _, err := worker(t.Context(), nil, "--check"); err != nil {
		t.Fatal(err)
	}
	// Hold stdin open without sending EOF. Both processes must be killed
	// and reaped before a new diagram can use their slots.
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	h := handler(func(ctx context.Context, b []byte, p string) ([]byte, error) {
		if p == "iso" {
			return runWorker(ctx, reader, p)
		}
		return worker(ctx, b, p)
	})
	for _, projection := range []string{"iso", "iso", "top"} {
		timeout := 500 * time.Millisecond
		if projection == "top" {
			timeout = renderLimit
		}
		ctx, cancel := context.WithTimeout(t.Context(), timeout)
		req := httptest.NewRequest("POST", "/isotopo/svg?projection="+projection, bytes.NewReader(office(t))).WithContext(ctx)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		cancel()
		if projection == "iso" && w.Code != 504 || projection == "top" && (w.Code != 200 || !strings.Contains(w.Body.String(), "C17 · B08")) {
			t.Fatalf("%s: got %d", projection, w.Code)
		}
	}
}
