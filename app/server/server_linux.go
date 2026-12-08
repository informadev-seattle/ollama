package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ollama/ollama/envconfig"
)

// StateDir follows the XDG base directory spec: $XDG_STATE_HOME/ollama,
// falling back to ~/.local/state/ollama. Logs and the pid file live here.
func StateDir() string {
	if d := os.Getenv("XDG_STATE_HOME"); d != "" && filepath.IsAbs(d) {
		return filepath.Join(d, "ollama")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "ollama")
}

var (
	pidFile       = filepath.Join(StateDir(), "ollama.pid")
	serverLogPath = filepath.Join(StateDir(), "server.log")
)

func commandContext(ctx context.Context, name string, arg ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, arg...)
	// Don't deliver terminal ^C or the app's own group signals straight to the
	// child; the app stops it gracefully via cmd.Cancel.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

func terminate(proc *os.Process) error {
	return proc.Signal(os.Interrupt)
}

func terminated(pid int) (bool, error) {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false, fmt.Errorf("failed to find process: %v", err)
	}

	err = proc.Signal(syscall.Signal(0))
	if err != nil {
		if errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.ESRCH) {
			return true, nil
		}
		return false, fmt.Errorf("error signaling process: %v", err)
	}
	return false, nil
}

// reapServers is intentionally not implemented on Linux: servers we did not
// start (typically the distro's systemd unit) are never killed by the app.
func reapServers() error {
	return errors.New("not stopping external ollama servers on linux")
}

// externalServerRunning reports whether something already answers on the
// configured OLLAMA_HOST; if so the app uses it instead of spawning its own.
func externalServerRunning(ctx context.Context) bool {
	return probeServer(ctx)
}

// probeServer reports whether an Ollama server answers on the configured host.
func probeServer(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, envconfig.ConnectableHost().String()+"/api/version", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// cleanupPrevious stops the server recorded in the pid file by an earlier run
// of the app that exited without stopping it. Left alone, that server would be
// mistaken for an external one and keep running with its old settings. The pid
// is only trusted if it still belongs to an ollama process.
func cleanupPrevious() error {
	data, err := os.ReadFile(pidFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return os.Remove(pidFile)
	}
	comm, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm"))
	if err != nil || strings.TrimSpace(string(comm)) != "ollama" {
		// Gone, or the pid now belongs to something else.
		return os.Remove(pidFile)
	}
	return cleanup()
}
