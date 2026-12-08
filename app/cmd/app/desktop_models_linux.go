package main

import "net/http"

// Desktop model settings (Claude Desktop / Codex integration) are not available
// on Linux; a nil handler tells the UI server there is nothing to serve.
func desktopModelSettingsHandler() http.Handler { return nil }
