//go:build windows || darwin || linux

package ui

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/ollama/ollama/api"
	"github.com/ollama/ollama/app/store"
	"github.com/ollama/ollama/app/ui/responses"
)

func msgs(pairs ...string) []api.Message {
	var out []api.Message
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, api.Message{Role: pairs[i], Content: pairs[i+1]})
	}
	return out
}

func TestApplyModelSystemPrompt(t *testing.T) {
	user := msgs("user", "hi")
	withSystem := msgs("system", "APP", "user", "hi")

	tests := []struct {
		name     string
		in       []api.Message
		builtin  string
		addition string
		want     []api.Message
	}{
		{"no builtin, no addition", user, "", "", user},
		{"builtin, no addition: untouched (server adds builtin itself)", user, "BUILTIN", "", user},
		{"no builtin, addition", user, "", "ADD", msgs("system", "ADD", "user", "hi")},
		{"builtin, addition", user, "BUILTIN", "ADD", msgs("system", "BUILTIN\n\nADD", "user", "hi")},
		{"app system, no addition: untouched", withSystem, "BUILTIN", "", withSystem},
		{"app system, addition, no builtin", withSystem, "", "ADD", msgs("system", "APP\n\nADD", "user", "hi")},
		// A leading system message already replaces the model's own prompt on
		// the server today, so the builtin is not re-added.
		{"app system, addition, builtin", withSystem, "BUILTIN", "ADD", msgs("system", "APP\n\nADD", "user", "hi")},
		{"empty app system", msgs("system", "  ", "user", "hi"), "BUILTIN", "ADD", msgs("system", "ADD", "user", "hi")},
		{"no messages", nil, "BUILTIN", "ADD", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orig := append([]api.Message(nil), tt.in...)
			got := applyModelSystemPrompt(tt.in, tt.builtin, tt.addition)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
			if !reflect.DeepEqual(tt.in, orig) {
				t.Fatalf("input modified: %+v", tt.in)
			}
		})
	}
}

func TestIsCloudModelName(t *testing.T) {
	for name, want := range map[string]bool{
		"gpt-oss:120b-cloud": true, "qwen3-coder:480b-cloud": true, "kimi-k2:cloud": true,
		"llama3.2": false, "llama3.2:3b": false, "": false,
	} {
		if got := isCloudModelName(name); got != want {
			t.Errorf("isCloudModelName(%q) = %v, want %v", name, got, want)
		}
	}
}

// fakeOllama records the body of every /api/chat request and serves /api/show
// with per-model system prompts.
type fakeOllama struct {
	*httptest.Server
	mu      sync.Mutex
	chats   []api.ChatRequest
	system  map[string]string // model -> built-in system prompt
	remote  map[string]string // model -> remote host
	rawBody [][]byte
}

func newFakeOllama(t *testing.T) *fakeOllama {
	t.Helper()
	f := &fakeOllama{system: map[string]string{}, remote: map[string]string{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/show":
			var req api.ShowRequest
			json.NewDecoder(r.Body).Decode(&req)
			json.NewEncoder(w).Encode(api.ShowResponse{System: f.system[req.Model], RemoteHost: f.remote[req.Model]})
		case "/api/chat":
			body, _ := io.ReadAll(r.Body)
			var req api.ChatRequest
			json.Unmarshal(body, &req)
			f.mu.Lock()
			f.chats = append(f.chats, req)
			f.rawBody = append(f.rawBody, body)
			f.mu.Unlock()
			w.Header().Set("Content-Type", "application/x-ndjson")
			json.NewEncoder(w).Encode(api.ChatResponse{Model: req.Model, Message: api.Message{Role: "assistant", Content: "ok"}})
			json.NewEncoder(w).Encode(api.ChatResponse{Model: req.Model, Message: api.Message{Role: "assistant"}, Done: true})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.Close)
	t.Setenv("OLLAMA_HOST", f.URL)
	return f
}

func (f *fakeOllama) last(t *testing.T) api.ChatRequest {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.chats) == 0 {
		t.Fatal("no chat request recorded")
	}
	return f.chats[len(f.chats)-1]
}

func newPromptTestServer(t *testing.T) *Server {
	t.Helper()
	st := &store.Store{DBPath: filepath.Join(t.TempDir(), "db.sqlite")}
	t.Cleanup(func() { st.Close() })
	return &Server{Store: st}
}

func sendChat(t *testing.T, s *Server, chatID, model, prompt string) {
	t.Helper()
	body, _ := json.Marshal(responses.ChatRequest{Model: model, Prompt: prompt})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/"+chatID, bytes.NewReader(body))
	req.SetPathValue("id", chatID)
	rec := httptest.NewRecorder()
	if err := s.chat(rec, req); err != nil {
		t.Fatalf("chat: %v", err)
	}
}

func roles(m []api.Message) []string {
	var r []string
	for _, x := range m {
		r = append(r, x.Role)
	}
	return r
}

// TestChatCustomSystemPrompt exercises the real chat handler against a fake
// Ollama server and checks the message layout actually sent.
func TestChatCustomSystemPrompt(t *testing.T) {
	f := newFakeOllama(t)
	f.system["with-sys"] = "BUILTIN"
	s := newPromptTestServer(t)

	// No custom prompt: request is exactly the chat history, for models with
	// and without a built-in prompt.
	sendChat(t, s, "c-none-a", "with-sys", "hello")
	got := f.last(t)
	if !reflect.DeepEqual(got.Messages, msgs("user", "hello")) {
		t.Fatalf("with-sys, unset: %+v", got.Messages)
	}
	sendChat(t, s, "c-none-b", "no-sys", "hello")
	if got := f.last(t); !reflect.DeepEqual(got.Messages, msgs("user", "hello")) {
		t.Fatalf("no-sys, unset: %+v", got.Messages)
	}
	// byte-for-byte: compare with a store-less run of the same request
	before := string(f.rawBody[len(f.rawBody)-1])

	// Set prompts for both models (one through the :latest spelling).
	if _, err := s.Store.SetModelSystemPrompt("with-sys:latest", "ADD-A"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.SetModelSystemPrompt("no-sys", "ADD-B"); err != nil {
		t.Fatal(err)
	}

	sendChat(t, s, "c1", "with-sys", "hello")
	if got := f.last(t); !reflect.DeepEqual(got.Messages, msgs("system", "BUILTIN\n\nADD-A", "user", "hello")) {
		t.Fatalf("with-sys, set: %+v", got.Messages)
	}
	sendChat(t, s, "c2", "no-sys:latest", "hello")
	if got := f.last(t); !reflect.DeepEqual(got.Messages, msgs("system", "ADD-B", "user", "hello")) {
		t.Fatalf("no-sys, set: %+v", got.Messages)
	}

	// Second turn of the same chat: still exactly one system message, and the
	// history is untouched (assistant reply from turn one is present).
	sendChat(t, s, "c1", "with-sys", "again")
	got = f.last(t)
	if want := []string{"system", "user", "assistant", "user"}; !reflect.DeepEqual(roles(got.Messages), want) {
		t.Fatalf("turn 2 roles = %v, want %v", roles(got.Messages), want)
	}
	if n := strings.Count(string(f.rawBody[len(f.rawBody)-1]), "ADD-A"); n != 1 {
		t.Fatalf("addition appears %d times in turn 2 body", n)
	}

	// Nothing leaked into the stored history.
	chat, err := s.Store.Chat("c1")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range chat.Messages {
		if m.Role == "system" || strings.Contains(m.Content, "ADD-A") {
			t.Fatalf("system content stored in history: %+v", m)
		}
	}

	// A different model is unaffected by another model's prompt.
	sendChat(t, s, "c3", "other", "hello")
	if got := f.last(t); !reflect.DeepEqual(got.Messages, msgs("user", "hello")) {
		t.Fatalf("other model: %+v", got.Messages)
	}

	// Clearing restores the original request byte for byte.
	if err := s.Store.DeleteModelSystemPrompt("no-sys"); err != nil {
		t.Fatal(err)
	}
	sendChat(t, s, "c-none-b", "no-sys", "hello")
	if after := string(f.rawBody[len(f.rawBody)-1]); after == "" || !strings.Contains(after, `"messages"`) {
		t.Fatalf("unexpected body %q", after)
	}
	sendChat(t, s, "c-fresh", "no-sys", "hello")
	if after := string(f.rawBody[len(f.rawBody)-1]); after != before {
		t.Fatalf("request after clearing differs:\n before: %s\n after:  %s", before, after)
	}
}

// A stored chat that begins with a system message (e.g. app-provided) keeps
// replacing the model's own prompt, and gets the addition appended.
func TestChatCustomSystemPromptWithLeadingSystemMessage(t *testing.T) {
	f := newFakeOllama(t)
	f.system["m"] = "BUILTIN"
	s := newPromptTestServer(t)

	chat := store.NewChat("c")
	chat.Messages = append(chat.Messages, store.NewMessage("system", "APP", nil))
	if err := s.Store.SetChat(*chat); err != nil {
		t.Fatal(err)
	}

	sendChat(t, s, "c", "m", "hello")
	if got := f.last(t); !reflect.DeepEqual(got.Messages, msgs("system", "APP", "user", "hello")) {
		t.Fatalf("unset: %+v", got.Messages)
	}
	if _, err := s.Store.SetModelSystemPrompt("m", "ADD"); err != nil {
		t.Fatal(err)
	}
	sendChat(t, s, "c", "m", "more")
	got := f.last(t)
	if want := []string{"system", "user", "assistant", "user"}; !reflect.DeepEqual(roles(got.Messages), want) {
		t.Fatalf("roles = %v", roles(got.Messages))
	}
	if got.Messages[0].Content != "APP\n\nADD" {
		t.Fatalf("system content = %q", got.Messages[0].Content)
	}
}

func TestChatCustomSystemPromptSkippedForCloudModels(t *testing.T) {
	f := newFakeOllama(t)
	f.remote["remote-model"] = "https://ollama.com:443"
	s := newPromptTestServer(t)
	for _, name := range []string{"gpt-oss:120b-cloud", "remote-model"} {
		// Write straight to the store to simulate a stale entry.
		if _, err := s.Store.SetModelSystemPrompt(name, "ADD"); err != nil {
			t.Fatal(err)
		}
		sendChat(t, s, "c-"+name, name, "hello")
		if got := f.last(t); !reflect.DeepEqual(got.Messages, msgs("user", "hello")) {
			t.Fatalf("%s: %+v", name, got.Messages)
		}
	}
}

func TestModelSystemPromptHandlers(t *testing.T) {
	s := newPromptTestServer(t)

	do := func(method, target, body string) (*httptest.ResponseRecorder, responses.ModelSystemPromptsResponse) {
		t.Helper()
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		rec := httptest.NewRecorder()
		var err error
		switch method {
		case http.MethodGet:
			err = s.getModelSystemPrompts(rec, req)
		case http.MethodPut:
			err = s.setModelSystemPrompt(rec, req)
		case http.MethodDelete:
			err = s.deleteModelSystemPrompt(rec, req)
		}
		if err != nil {
			t.Fatal(err)
		}
		var resp responses.ModelSystemPromptsResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		return rec, resp
	}

	rec, resp := do(http.MethodGet, "/api/v1/model-system-prompts", "")
	if rec.Code != 200 || resp.Prompts == nil || len(resp.Prompts) != 0 || resp.MaxLength != store.MaxModelSystemPromptLength {
		t.Fatalf("empty list: %d %+v", rec.Code, resp)
	}

	rec, resp = do(http.MethodPut, "/api/v1/model-system-prompts", `{"model":"llama3.2","prompt":"  hi  "}`)
	if rec.Code != 200 || len(resp.Prompts) != 1 || resp.Prompts[0].Model != "llama3.2:latest" || resp.Prompts[0].Prompt != "hi" {
		t.Fatalf("set: %d %+v", rec.Code, resp)
	}

	for name, body := range map[string]string{
		"missing model": `{"prompt":"x"}`,
		"bad json":      `{`,
		"too long":      `{"model":"m","prompt":"` + strings.Repeat("a", store.MaxModelSystemPromptLength+1) + `"}`,
		"cloud model":   `{"model":"gpt-oss:120b-cloud","prompt":"x"}`,
	} {
		if rec, _ := do(http.MethodPut, "/api/v1/model-system-prompts", body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, rec.Code)
		}
	}

	// empty prompt removes
	if _, resp = do(http.MethodPut, "/api/v1/model-system-prompts", `{"model":"llama3.2:latest","prompt":"   "}`); len(resp.Prompts) != 0 {
		t.Fatalf("empty set should remove: %+v", resp)
	}

	do(http.MethodPut, "/api/v1/model-system-prompts", `{"model":"a","prompt":"x"}`)
	if rec, _ := do(http.MethodDelete, "/api/v1/model-system-prompts", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("delete without model: %d", rec.Code)
	}
	if _, resp = do(http.MethodDelete, "/api/v1/model-system-prompts?model=a%3Alatest", ""); len(resp.Prompts) != 0 {
		t.Fatalf("delete: %+v", resp)
	}
}
