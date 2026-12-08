package main

import "github.com/ollama/ollama/app/webview"

// Claude Desktop integration is not available on Linux.
func bindClaudeDesktop(_ webview.WebView) {}
