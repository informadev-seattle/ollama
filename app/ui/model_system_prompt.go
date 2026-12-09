//go:build windows || darwin || linux

package ui

// Per-model custom system prompts: HTTP handlers and the logic that merges
// the user's addition into the messages sent to the Ollama server.
//
// How the Ollama server treats system messages (server/routes.go,
// chatMessagesForRequest): the model's own system prompt (Modelfile SYSTEM)
// is prepended ONLY when the first message of the request is not a system
// message. A system message in the request therefore REPLACES the model's
// own system prompt rather than adding to it. To get "model's own prompt +
// the user's addition" the app has to send the combined text itself, taking
// the model's own prompt from /api/show.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/ollama/ollama/api"
	"github.com/ollama/ollama/app/store"
	"github.com/ollama/ollama/app/ui/responses"
)

// systemPromptSeparator joins the model's own prompt (or an app-provided
// system message) with the user's addition.
const systemPromptSeparator = "\n\n"

// isCloudModelName reports whether name refers to a cloud (remote) model.
// This matches the ":cloud" / "-cloud" naming the rest of the app uses.
func isCloudModelName(name string) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(name)), "cloud")
}

// applyModelSystemPrompt returns the messages to send to the server with the
// user's addition merged in. builtin is the model's own system prompt (may be
// empty). With an empty addition the input is returned untouched. The input
// slice is never modified.
//
//   - first message is a system message (the server would not add the model's
//     own prompt in that case): the addition is appended to that message
//   - otherwise: a system message "<builtin>\n\n<addition>" (or just the
//     addition when the model has no system prompt) is placed first
func applyModelSystemPrompt(msgs []api.Message, builtin, addition string) []api.Message {
	if addition == "" || len(msgs) == 0 {
		return msgs
	}
	if msgs[0].Role == "system" {
		out := make([]api.Message, len(msgs))
		copy(out, msgs)
		if strings.TrimSpace(msgs[0].Content) == "" {
			out[0].Content = addition
		} else {
			out[0].Content = msgs[0].Content + systemPromptSeparator + addition
		}
		return out
	}
	content := addition
	if builtin != "" {
		content = builtin + systemPromptSeparator + addition
	}
	out := make([]api.Message, 0, len(msgs)+1)
	out = append(out, api.Message{Role: "system", Content: content})
	return append(out, msgs...)
}

// customSystemPromptFor returns the user's addition for a model, or "" when
// none is set, the model is a cloud/remote model (unsupported), or the store
// cannot be read (a settings problem must never block chatting).
func (s *Server) customSystemPromptFor(modelName string, details *api.ShowResponse) string {
	if s.Store == nil || isCloudModelName(modelName) {
		return ""
	}
	if details != nil && details.RemoteHost != "" {
		return ""
	}
	prompt, err := s.Store.ModelSystemPrompt(modelName)
	if err != nil {
		s.log().Warn("failed to load custom system prompt", "error", err, "model", modelName)
		return ""
	}
	return prompt
}

func writeModelSystemPrompts(s *Server, w http.ResponseWriter) error {
	prompts, err := s.Store.ModelSystemPrompts()
	if err != nil {
		return fmt.Errorf("failed to load system prompts: %w", err)
	}
	out := make([]responses.ModelSystemPrompt, 0, len(prompts))
	for _, p := range prompts {
		out = append(out, responses.ModelSystemPrompt{Model: p.Model, Prompt: p.Prompt, UpdatedAt: p.UpdatedAt})
	}
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(responses.ModelSystemPromptsResponse{
		Prompts:   out,
		MaxLength: store.MaxModelSystemPromptLength,
	})
}

func writeBadRequest(w http.ResponseWriter, msg string) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	return json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (s *Server) getModelSystemPrompts(w http.ResponseWriter, r *http.Request) error {
	return writeModelSystemPrompts(s, w)
}

// setModelSystemPrompt stores (or, when the prompt is empty, removes) the
// custom prompt for a model and returns the full list.
func (s *Server) setModelSystemPrompt(w http.ResponseWriter, r *http.Request) error {
	var req responses.SetModelSystemPromptRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		return writeBadRequest(w, "invalid request body")
	}
	if strings.TrimSpace(req.Model) == "" {
		return writeBadRequest(w, "model is required")
	}
	if isCloudModelName(req.Model) && strings.TrimSpace(req.Prompt) != "" {
		return writeBadRequest(w, "custom system prompts are not supported for cloud models")
	}
	if _, err := s.Store.SetModelSystemPrompt(req.Model, req.Prompt); err != nil {
		if err == store.ErrModelSystemPromptTooLong || err == store.ErrModelSystemPromptModel {
			return writeBadRequest(w, err.Error())
		}
		return fmt.Errorf("failed to save system prompt: %w", err)
	}
	return writeModelSystemPrompts(s, w)
}

// deleteModelSystemPrompt removes the custom prompt for the model in the
// "model" query parameter and returns the full list.
func (s *Server) deleteModelSystemPrompt(w http.ResponseWriter, r *http.Request) error {
	name := r.URL.Query().Get("model")
	if strings.TrimSpace(name) == "" {
		return writeBadRequest(w, "model is required")
	}
	if err := s.Store.DeleteModelSystemPrompt(name); err != nil {
		return fmt.Errorf("failed to delete system prompt: %w", err)
	}
	return writeModelSystemPrompts(s, w)
}
