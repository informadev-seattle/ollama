package main

import "github.com/ollama/ollama/app/webview"

// Codex desktop integration is not available on Linux.
func bindCodexDesktop(_ webview.WebView) {}
