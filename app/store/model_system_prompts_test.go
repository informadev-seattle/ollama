//go:build windows || darwin || linux

package store

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeModelName(t *testing.T) {
	for in, want := range map[string]string{
		"llama3.2":                            "llama3.2:latest",
		"llama3.2:latest":                     "llama3.2:latest",
		"  Llama3.2:Latest ":                  "llama3.2:latest",
		"registry.ollama.ai/library/llama3.2": "llama3.2:latest",
		"llama3.2:3b":                         "llama3.2:3b",
		"someone/model":                       "someone/model:latest",
		"hf.co/user/repo:Q4_K_M":              "hf.co/user/repo:q4_k_m",
		"":                                    "",
		"   ":                                 "",
		"qwen3-coder:480b-cloud":              "qwen3-coder:480b-cloud",
	} {
		if got := NormalizeModelName(in); got != want {
			t.Errorf("NormalizeModelName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestModelSystemPrompts(t *testing.T) {
	s, cleanup := setupTestStore(t)
	defer cleanup()

	if got, err := s.ModelSystemPrompts(); err != nil || len(got) != 0 {
		t.Fatalf("empty list = %v, %v", got, err)
	}
	if got, err := s.ModelSystemPrompt("llama3.2"); err != nil || got != "" {
		t.Fatalf("unset prompt = %q, %v", got, err)
	}

	// set + get, trimmed, found under either spelling
	saved, err := s.SetModelSystemPrompt("llama3.2", "  Be terse.\n ")
	if err != nil {
		t.Fatal(err)
	}
	if saved == nil || saved.Prompt != "Be terse." || saved.Model != "llama3.2:latest" {
		t.Fatalf("saved = %+v", saved)
	}
	for _, name := range []string{"llama3.2", "llama3.2:latest", "LLAMA3.2:Latest", "registry.ollama.ai/library/llama3.2:latest"} {
		if got, _ := s.ModelSystemPrompt(name); got != "Be terse." {
			t.Errorf("get(%q) = %q", name, got)
		}
	}
	if got, _ := s.ModelSystemPrompt("llama3.2:3b"); got != "" {
		t.Errorf("different tag must not match, got %q", got)
	}

	// overwrite through the other spelling keeps a single row
	if _, err := s.SetModelSystemPrompt("llama3.2:latest", "Be verbose."); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetModelSystemPrompt("qwen3:8b", "Answer in French."); err != nil {
		t.Fatal(err)
	}
	list, err := s.ModelSystemPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Model != "llama3.2:latest" || list[0].Prompt != "Be verbose." || list[1].Model != "qwen3:8b" {
		t.Fatalf("list = %+v", list)
	}

	// multi-line content is preserved exactly (inner whitespace untouched)
	multi := "line one\n\n  indented line\nline three"
	if _, err := s.SetModelSystemPrompt("qwen3:8b", multi); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ModelSystemPrompt("qwen3:8b"); got != multi {
		t.Errorf("multi-line = %q", got)
	}

	// empty / whitespace-only removes the entry
	if out, err := s.SetModelSystemPrompt("llama3.2", " \n\t "); err != nil || out != nil {
		t.Fatalf("empty set = %v, %v", out, err)
	}
	if got, _ := s.ModelSystemPrompt("llama3.2:latest"); got != "" {
		t.Errorf("prompt should be gone, got %q", got)
	}

	// delete is idempotent
	if err := s.DeleteModelSystemPrompt("qwen3:8b"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteModelSystemPrompt("qwen3:8b"); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ModelSystemPrompts(); len(list) != 0 {
		t.Fatalf("list after delete = %+v", list)
	}
}

func TestModelSystemPromptValidation(t *testing.T) {
	s, cleanup := setupTestStore(t)
	defer cleanup()

	if _, err := s.SetModelSystemPrompt("  ", "x"); !errors.Is(err, ErrModelSystemPromptModel) {
		t.Errorf("empty model err = %v", err)
	}
	if err := s.DeleteModelSystemPrompt(""); !errors.Is(err, ErrModelSystemPromptModel) {
		t.Errorf("empty model delete err = %v", err)
	}

	ok := strings.Repeat("é", MaxModelSystemPromptLength) // limit counts characters, not bytes
	if _, err := s.SetModelSystemPrompt("m", ok); err != nil {
		t.Errorf("prompt at the limit rejected: %v", err)
	}
	if _, err := s.SetModelSystemPrompt("m", ok+"x"); !errors.Is(err, ErrModelSystemPromptTooLong) {
		t.Errorf("over-limit err = %v", err)
	}
	// whitespace is trimmed before the limit is applied
	if _, err := s.SetModelSystemPrompt("m", "  "+ok+"  "); err != nil {
		t.Errorf("trimmed prompt at the limit rejected: %v", err)
	}
	if got, _ := s.ModelSystemPrompt("m"); got != ok {
		t.Error("stored prompt changed by a rejected write")
	}
}

func TestModelSystemPromptsPersistAndCoexistWithSchema(t *testing.T) {
	dir := t.TempDir()
	old := legacyConfigPath
	legacyConfigPath = filepath.Join(dir, "config.json")
	defer func() { legacyConfigPath = old }()
	dbPath := filepath.Join(dir, "db.sqlite")

	s := &Store{DBPath: dbPath}
	if _, err := s.SetModelSystemPrompt("llama3.2", "Persist me."); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHasCompletedFirstRun(true); err != nil {
		t.Fatal(err)
	}
	// The versioned schema must be untouched by the prompts table.
	v, err := s.db.getSchemaVersion()
	if err != nil || v != currentSchemaVersion {
		t.Fatalf("schema version = %d, %v; want %d", v, err, currentSchemaVersion)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// Reopen: prompts are still there and the normal schema/settings still work.
	s2 := &Store{DBPath: dbPath}
	defer s2.Close()
	if got, err := s2.ModelSystemPrompt("llama3.2:latest"); err != nil || got != "Persist me." {
		t.Fatalf("after reopen = %q, %v", got, err)
	}
	if done, err := s2.HasCompletedFirstRun(); err != nil || !done {
		t.Fatalf("settings after reopen = %v, %v", done, err)
	}
	if v, _ := s2.db.getSchemaVersion(); v != currentSchemaVersion {
		t.Fatalf("schema version after reopen = %d", v)
	}

	// A database that existed before the table did (no table yet) opens fine
	// and the table is created on first use.
	if _, err := s2.db.conn.Exec(`DROP TABLE user_model_system_prompts`); err != nil {
		t.Fatal(err)
	}
	if list, err := s2.ModelSystemPrompts(); err != nil || len(list) != 0 {
		t.Fatalf("list after table dropped = %v, %v", list, err)
	}
}
