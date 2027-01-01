package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

type registry struct{ gateway, host, token string }

var client = &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (g registry) call(ctx context.Context, method, path string) int {
	var data []byte
	if method == "POST" {
		data, _ = json.Marshal(map[string]any{"host": g.host, "port": 8080, "name": "isotopo", "formats": []string{"svg"}, "version": version})
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(g.gateway, "/")+path, bytes.NewReader(data))
	if err != nil {
		return 0
	}
	req.Header.Set("Authorization", "Bearer "+g.token)
	if method == "POST" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode
}
func (g registry) refresh(ctx context.Context, registered bool) (bool, int) {
	if registered {
		status := g.call(ctx, "PUT", "/services/isotopo/heartbeat")
		if status != 404 {
			return true, status
		}
	}
	code := g.call(ctx, "POST", "/services")
	return code == 201, code
}
func (g registry) run(ctx context.Context) {
	registered := false
	last := -1
	for ctx.Err() == nil {
		var code int
		registered, code = g.refresh(ctx, registered)
		if code != last {
			log.Printf("gateway status %d, registered=%t", code, registered)
			last = code
		}
		wait := 20 * time.Second
		if !registered || code < 200 || code >= 300 {
			wait = 3 * time.Second
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
	if registered {
		g.call(context.Background(), "DELETE", "/services/isotopo")
	}
}
