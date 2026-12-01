// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

package chix_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/lrstanley/chix/v2"
)

// recordFunc is a [slog.Handler] that passes each record to fn.
type recordFunc struct{ fn func(slog.Record) }

func (h *recordFunc) Enabled(context.Context, slog.Level) bool { return true }
func (h *recordFunc) Handle(_ context.Context, r slog.Record) error {
	h.fn(r)
	return nil
}
func (h *recordFunc) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *recordFunc) WithGroup(string) slog.Handler      { return h }

// here returns the file and line of its caller, offset by delta lines.
func here(delta int) (file string, line int) {
	_, file, line, _ = runtime.Caller(1)
	return file, line + delta
}

func assertSource(t *testing.T, src *slog.Source, file string, line int) {
	t.Helper()
	if src == nil {
		t.Fatalf("source = nil, want %s:%d", filepath.Base(file), line)
	}
	if src.File != file || src.Line != line {
		t.Fatalf("source = %s:%d (%s), want %s:%d", filepath.Base(src.File), src.Line, src.Function, filepath.Base(file), line)
	}
}

func TestLog_source(t *testing.T) {
	t.Parallel()

	var src *slog.Source
	cfg := chix.NewConfig().SetLogger(slog.New(&recordFunc{fn: func(r slog.Record) {
		if r.Message == "from handler" {
			src = r.Source()
		}
	}}))

	var wantFile string
	var wantLine int

	r := chi.NewRouter()
	r.Use(cfg.Use())
	r.Use(chix.UseStructuredLogger(chix.DefaultLogConfig()))
	r.Get("/", func(_ http.ResponseWriter, r *http.Request) {
		wantFile, wantLine = here(1)
		chix.LogInfo(r.Context(), "from handler")
	})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", http.NoBody))

	assertSource(t, src, wantFile, wantLine)
}

func TestUseStructuredLogger_noSource(t *testing.T) {
	t.Parallel()

	var got []slog.Record
	cfg := chix.NewConfig().SetLogger(slog.New(&recordFunc{fn: func(r slog.Record) { got = append(got, r) }}))

	r := chi.NewRouter()
	r.Use(cfg.Use())
	r.Use(chix.UseStructuredLogger(chix.DefaultLogConfig()))
	r.Get("/", func(http.ResponseWriter, *http.Request) {})

	req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	req.Header.Set("Accept", "text/event-stream") // Also log the "received" entry.
	r.ServeHTTP(httptest.NewRecorder(), req)

	if len(got) != 2 {
		t.Fatalf("got %d records, want 2", len(got))
	}
	for _, rec := range got {
		if rec.PC != 0 {
			t.Fatalf("record %q has source %+v, want none", rec.Message, rec.Source())
		}
	}
}

func TestUseStructuredLogger_nilDerefPanicSource(t *testing.T) {
	t.Parallel()

	var src *slog.Source
	cfg := chix.NewConfig().SetLogger(slog.New(&recordFunc{fn: func(r slog.Record) { src = r.Source() }}))

	var wantFile string
	var wantLine int

	r := chi.NewRouter()
	r.Use(cfg.Use())
	r.Use(chix.UseStructuredLogger(chix.DefaultLogConfig()))
	r.Get("/", func(_ http.ResponseWriter, _ *http.Request) {
		var m *struct{ v int }
		wantFile, wantLine = here(1)
		m.v = 1 //nolint:govet // Intentional nil dereference.
	})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", http.NoBody))

	assertSource(t, src, wantFile, wantLine)
}

func TestRun_source(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var mu sync.Mutex
	sources := map[string]*slog.Source{}
	logger := slog.New(&recordFunc{fn: func(r slog.Record) {
		mu.Lock()
		sources[r.Message] = r.Source()
		mu.Unlock()
		if r.Message == "starting http server" {
			cancel()
		}
	}})

	wantFile, wantLine := here(1)
	err := chix.Run(ctx, logger, &http.Server{Addr: "127.0.0.1:0", Handler: http.NotFoundHandler()}) //nolint:gosec
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	assertSource(t, sources["starting http server"], wantFile, wantLine)
	assertSource(t, sources["context cancelled, gracefully stopping http server"], wantFile, wantLine)
}
