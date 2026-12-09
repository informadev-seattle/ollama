//go:build windows || darwin || linux

package store

// Per-model custom system prompts ("additions") set from the Settings page.
//
// Storage note: the rows live in the app database but in a table that is
// created idempotently with CREATE TABLE IF NOT EXISTS, outside the numbered
// schema migrations in database.go. Upstream owns that migration chain and
// its schema_version, so this file deliberately never touches either: a
// future upstream migration can never collide with, or be skipped because of,
// anything defined here.

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ollama/ollama/types/model"
)

// MaxModelSystemPromptLength is the maximum length, in characters (runes), of
// one custom system prompt.
const MaxModelSystemPromptLength = 4000

// ErrModelSystemPromptTooLong is returned when a prompt exceeds
// MaxModelSystemPromptLength.
var ErrModelSystemPromptTooLong = fmt.Errorf("system prompt is too long (maximum %d characters)", MaxModelSystemPromptLength)

// ErrModelSystemPromptModel is returned for an empty or unusable model name.
var ErrModelSystemPromptModel = errors.New("invalid model name")

const modelSystemPromptsSchema = `
CREATE TABLE IF NOT EXISTS user_model_system_prompts (
	model TEXT PRIMARY KEY,
	prompt TEXT NOT NULL,
	updated_at TEXT NOT NULL
)`

// ModelSystemPrompt is a custom system prompt for one model.
type ModelSystemPrompt struct {
	// Model is the normalized model name (see NormalizeModelName).
	Model     string    `json:"model"`
	Prompt    string    `json:"prompt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// NormalizeModelName returns the canonical key for a model name so that
// "llama3.2", "llama3.2:latest" and "registry.ollama.ai/library/llama3.2:latest"
// all map to the same entry. Names are compared case-insensitively.
func NormalizeModelName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	n := model.ParseName(name)
	if !n.IsValid() {
		return strings.ToLower(name)
	}
	return strings.ToLower(n.DisplayShortest())
}

// ModelSystemPrompts returns every stored prompt, ordered by model name.
func (s *Store) ModelSystemPrompts() ([]ModelSystemPrompt, error) {
	if err := s.ensureModelSystemPrompts(); err != nil {
		return nil, err
	}
	rows, err := s.db.conn.Query(`SELECT model, prompt, updated_at FROM user_model_system_prompts ORDER BY model`)
	if err != nil {
		return nil, fmt.Errorf("list model system prompts: %w", err)
	}
	defer rows.Close()

	out := []ModelSystemPrompt{}
	for rows.Next() {
		var p ModelSystemPrompt
		var updated string
		if err := rows.Scan(&p.Model, &p.Prompt, &updated); err != nil {
			return nil, fmt.Errorf("scan model system prompt: %w", err)
		}
		p.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
		out = append(out, p)
	}
	return out, rows.Err()
}

// ModelSystemPrompt returns the custom prompt for a model, or "" if none is set.
func (s *Store) ModelSystemPrompt(modelName string) (string, error) {
	key := NormalizeModelName(modelName)
	if key == "" {
		return "", nil
	}
	if err := s.ensureModelSystemPrompts(); err != nil {
		return "", err
	}
	var prompt string
	err := s.db.conn.QueryRow(`SELECT prompt FROM user_model_system_prompts WHERE model = ?`, key).Scan(&prompt)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get model system prompt: %w", err)
	}
	return prompt, nil
}

// SetModelSystemPrompt stores the custom prompt for a model. The prompt is
// trimmed; an empty (or whitespace-only) prompt removes the entry. It returns
// the stored entry, or nil when the entry was removed.
func (s *Store) SetModelSystemPrompt(modelName, prompt string) (*ModelSystemPrompt, error) {
	key := NormalizeModelName(modelName)
	if key == "" {
		return nil, ErrModelSystemPromptModel
	}
	prompt = strings.TrimSpace(prompt)
	if utf8.RuneCountInString(prompt) > MaxModelSystemPromptLength {
		return nil, ErrModelSystemPromptTooLong
	}
	if prompt == "" {
		return nil, s.DeleteModelSystemPrompt(modelName)
	}
	if err := s.ensureModelSystemPrompts(); err != nil {
		return nil, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	_, err := s.db.conn.Exec(`INSERT INTO user_model_system_prompts (model, prompt, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(model) DO UPDATE SET prompt = excluded.prompt, updated_at = excluded.updated_at`,
		key, prompt, now.Format(time.RFC3339))
	if err != nil {
		return nil, fmt.Errorf("set model system prompt: %w", err)
	}
	return &ModelSystemPrompt{Model: key, Prompt: prompt, UpdatedAt: now}, nil
}

// DeleteModelSystemPrompt removes the custom prompt for a model. Removing a
// model without a prompt is not an error.
func (s *Store) DeleteModelSystemPrompt(modelName string) error {
	key := NormalizeModelName(modelName)
	if key == "" {
		return ErrModelSystemPromptModel
	}
	if err := s.ensureModelSystemPrompts(); err != nil {
		return err
	}
	if _, err := s.db.conn.Exec(`DELETE FROM user_model_system_prompts WHERE model = ?`, key); err != nil {
		return fmt.Errorf("delete model system prompt: %w", err)
	}
	return nil
}

// ensureModelSystemPrompts opens the database and makes sure the table exists.
// CREATE TABLE IF NOT EXISTS is a cheap no-op once the table is there.
func (s *Store) ensureModelSystemPrompts() error {
	if err := s.ensureDB(); err != nil {
		return err
	}
	if _, err := s.db.conn.Exec(modelSystemPromptsSchema); err != nil {
		return fmt.Errorf("create model system prompts table: %w", err)
	}
	return nil
}
