//go:build windows || darwin || linux

package ui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/ollama/ollama/api"
	"github.com/ollama/ollama/app/ui/responses"
)

func TestProcessorSplit(t *testing.T) {
	tests := []struct {
		name       string
		size, vram int64
		gpu, cpu   int
		ok         bool
	}{
		{"full gpu", 1000, 1000, 100, 0, true},
		{"full cpu", 1000, 0, 0, 100, true},
		{"split 78/22", 1000, 780, 78, 22, true},
		{"rounds like CLI", 3, 2, 67, 33, true}, // cpu 1/3 -> 33
		{"rounds half up", 8, 7, 87, 13, true},  // cpu 12.5 -> 13
		{"size zero, vram zero is CPU like CLI", 0, 0, 0, 100, true},
		{"size zero, vram set unknown", 0, 5, 0, 0, false},
		{"vram larger than size unknown", 10, 20, 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gpu, cpu, ok := processorSplit(tt.size, tt.vram)
			if gpu != tt.gpu || cpu != tt.cpu || ok != tt.ok {
				t.Fatalf("got %d/%d/%v, want %d/%d/%v", gpu, cpu, ok, tt.gpu, tt.cpu, tt.ok)
			}
		})
	}
}

func TestGetModelUsage(t *testing.T) {
	var mu sync.Mutex
	var running []api.ProcessModelResponse
	fail := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/ps" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if fail {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(api.ProcessResponse{Models: running})
	}))
	defer ts.Close()
	t.Setenv("OLLAMA_HOST", ts.URL)

	s := &Server{}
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
	set := func(m []api.ProcessModelResponse, f bool) {
		mu.Lock()
		running, fail = m, f
		mu.Unlock()
	}

	// Empty state: nothing ever ran.
	resp := get()
	if resp.Live || resp.CapturedAt != nil || resp.Models == nil || len(resp.Models) != 0 {
		t.Fatalf("empty state wrong: %+v", resp)
	}

	// Live state.
	set([]api.ProcessModelResponse{
		{Name: "a", Size: 1000, SizeVRAM: 780, ContextLength: 16384},
		{Name: "b", Size: 500, SizeVRAM: 500, ContextLength: 4096},
		{Name: "c", Size: 500, SizeVRAM: 0},
	}, false)
	resp = get()
	if !resp.Live || resp.CapturedAt == nil || len(resp.Models) != 3 {
		t.Fatalf("live state wrong: %+v", resp)
	}
	want := []struct{ gpu, cpu int }{{78, 22}, {100, 0}, {0, 100}}
	for i, w := range want {
		m := resp.Models[i]
		if m.GPUPercent != w.gpu || m.CPUPercent != w.cpu || !m.ProcessorKnown {
			t.Errorf("model %d: %+v, want %v", i, m, w)
		}
	}
	if resp.Models[0].ContextLength != 16384 || resp.Models[0].Size != 1000 || resp.Models[0].SizeVRAM != 780 {
		t.Errorf("model 0 fields: %+v", resp.Models[0])
	}
	captured := *resp.CapturedAt

	// Remembered state: nothing loaded now.
	set(nil, false)
	resp = get()
	if resp.Live || len(resp.Models) != 3 || resp.CapturedAt == nil || !resp.CapturedAt.Equal(captured) {
		t.Fatalf("remembered state wrong: %+v", resp)
	}

	// Server errors fall back to the remembered snapshot too.
	set(nil, true)
	resp = get()
	if resp.Live || len(resp.Models) != 3 {
		t.Fatalf("error fallback wrong: %+v", resp)
	}

	// A newer live snapshot replaces the remembered one.
	set([]api.ProcessModelResponse{{Name: "d", Size: 10, SizeVRAM: 5}}, false)
	resp = get()
	set(nil, false)
	resp2 := get()
	if !resp.Live || resp2.Live || len(resp2.Models) != 1 || resp2.Models[0].Name != "d" {
		t.Fatalf("replace wrong: %+v / %+v", resp, resp2)
	}
}
