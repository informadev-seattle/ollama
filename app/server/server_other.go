//go:build windows || darwin

package server

import "context"

// externalServerRunning is only meaningful on Linux, where Ollama is commonly
// already running as a system service. Windows and macOS always manage their own.
func externalServerRunning(context.Context) bool { return false }

func cleanupPrevious() error { return cleanup() }
