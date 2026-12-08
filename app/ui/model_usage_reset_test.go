//go:build windows || darwin || linux

package ui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ollama/ollama/api"
	"github.com/ollama/ollama/app/store"
	"github.com/ollama/ollama/app/ui/responses"
)

func TestModelUsageResetOnRestart(t *testing.T) {
	var mu sync.Mutex
	loaded := []api.ProcessModelResponse{{Name: "a", Size: 1000, SizeVRAM: 500, ContextLength: 4096}}
	// hold, when set, blocks /api/ps responses after the data was read, so a
	// poll can be in flight across a restart.
	var hold chan struct{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		resp := api.ProcessResponse{Models: append([]api.ProcessModelResponse(nil), loaded...)}
		h := hold
		mu.Unlock()
		if h != nil {
			<-h
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer ts.Close()
	t.Setenv("OLLAMA_HOST", ts.URL)

	st := &store.Store{DBPath: filepath.Join(t.TempDir(), "db.sqlite")}
	defer st.Close()
	s := &Server{Store: st, Restart: func() {}}

	get := func() responses.ModelUsageResponse {
		t.Helper()
		rec := httptest.NewRecorder()
		if err := s.getModelUsage(rec, httptest.NewRequest(http.MethodGet, "/api/v1/model-usage", nil)); err != nil {
			t.Fatal(err)
		}
		var resp responses.ModelUsageResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp
	}
	setLoaded := func(m []api.ProcessModelResponse) {
		mu.Lock()
		loaded = m
		mu.Unlock()
	}
	modelsDir := t.TempDir()
	post := func(ctxLen int) {
		t.Helper()
		body, _ := json.Marshal(store.Settings{ContextLength: ctxLen, Models: modelsDir})
		req := httptest.NewRequest("POST", "/api/v1/settings", bytes.NewReader(body))
		if err := s.settings(httptest.NewRecorder(), req); err != nil {
			t.Fatal(err)
		}
	}
	model := []api.ProcessModelResponse{{Name: "a", Size: 1000, SizeVRAM: 500, ContextLength: 4096}}

	post(4096) // baseline value
	if resp := get(); !resp.Live || len(resp.Models) != 1 {
		t.Fatalf("expected live snapshot: %+v", resp)
	}
	setLoaded(nil)

	post(4096) // unchanged: snapshot kept
	if resp := get(); resp.Live || len(resp.Models) != 1 || resp.ResetReason != "" {
		t.Fatalf("unchanged context length must keep the snapshot: %+v", resp)
	}

	post(8192) // changed: snapshot cleared, reason reported
	if resp := get(); resp.Live || len(resp.Models) != 0 || resp.CapturedAt != nil || resp.ResetReason != "context_length" {
		t.Fatalf("changed context length must clear the snapshot: %+v", resp)
	}

	// A model loading again ends the reset state.
	setLoaded(model)
	if resp := get(); !resp.Live || resp.ResetReason != "" {
		t.Fatalf("expected live again with reset cleared: %+v", resp)
	}
	setLoaded(nil)

	// A poll that read the old server before the restart must not restore it.
	setLoaded([]api.ProcessModelResponse{{Name: "old", Size: 1000, SizeVRAM: 1000}})
	mu.Lock()
	hold = make(chan struct{})
	h := hold
	mu.Unlock()
	done := make(chan responses.ModelUsageResponse)
	go func() { done <- get() }()
	time.Sleep(150 * time.Millisecond) // poll is in flight, holding stale data
	post(16384)
	close(h)
	late := <-done
	if late.Live || len(late.Models) != 0 {
		t.Fatalf("stale in-flight response leaked: %+v", late)
	}
	mu.Lock()
	hold = nil
	loaded = nil
	mu.Unlock()
	if resp := get(); resp.Live || len(resp.Models) != 0 || resp.CapturedAt != nil || resp.ResetReason != "context_length" {
		t.Fatalf("stale response restored the snapshot: %+v", resp)
	}
}
