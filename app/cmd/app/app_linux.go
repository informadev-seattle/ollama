package main

// #cgo pkg-config: gtk+-3.0
// #include "gtk_linux.h"
import "C"

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ollama/ollama/app/assets"
	"github.com/ollama/ollama/app/linuxtray"
	"github.com/ollama/ollama/app/server"
	"github.com/ollama/ollama/app/version"
)

// appID is the GTK program class (Wayland app_id / X11 WM_CLASS). It matches
// the desktop file ID so the shell can associate window, launcher and icon.
const appID = "com.ollama.ollama"

var (
	appLogPath     = filepath.Join(server.StateDir(), "app.log")
	DesktopAppName = "ollama-app"

	// appShutdown cancels the app-level context (set by osRun).
	appShutdown func()

	// instanceListener is the single-instance unix socket (see handleExistingInstance).
	instanceListener net.Listener
)

func maybeMoveAndRestart() appMove { return 0 }

func installSymlink() {}

func LaunchNewApp() {}

func logStartup() {
	exe, _ := os.Executable()
	slog.Info("starting Ollama", "app", exe, "version", version.Version, "OS", "linux")
}

// ---------------------------------------------------------------------------
// Running code on the GTK main thread
// ---------------------------------------------------------------------------

var (
	mainQueueMu sync.Mutex
	mainQueueID uintptr
	mainQueue   = map[uintptr]func(){}
)

// runOnMain queues f to run on the GTK main thread. It is safe to call from any
// goroutine, including before the main loop has started (f then runs as soon as
// the loop does). All GTK / webview calls must go through here or already be on
// the main thread.
func runOnMain(f func()) {
	mainQueueMu.Lock()
	mainQueueID++
	id := mainQueueID
	mainQueue[id] = f
	mainQueueMu.Unlock()
	C.ollama_run_on_main(C.uintptr_t(id))
}

//export goRunOnMain
func goRunOnMain(id C.uintptr_t) {
	mainQueueMu.Lock()
	f := mainQueue[uintptr(id)]
	delete(mainQueue, uintptr(id))
	mainQueueMu.Unlock()
	if f != nil {
		f()
	}
}

// ---------------------------------------------------------------------------
// app callbacks used by the shared code
// ---------------------------------------------------------------------------

// openUI shows the window, creating it if needed. Safe to call from any goroutine.
func openUI(path string) {
	runOnMain(func() {
		if wv.IsRunning() && wv.webview != nil {
			showWindow(wv.webview.Window())
			return
		}
		if path == "/" {
			path = rememberedHomePath()
		}
		centerWindow(wv.Run(path))
	})
}

// rememberedHomePath returns the page for the home tab the user was last on:
// "/connect" for Apps, "/" (Chat, or onboarding on a fresh install) otherwise.
func rememberedHomePath() string {
	if appStore == nil {
		return "/"
	}
	settings, err := appStore.Settings()
	if err != nil || shouldShowOnboarding(settings, err) {
		return "/"
	}
	if settings.LastHomeView == "apps" {
		return "/connect"
	}
	return "/"
}

func openAppsUI() {
	runOnMain(func() {
		centerWindow(wv.Run("/connect"))
	})
}

// quit stops the GTK main loop; osRun then returns and main() shuts down.
func quit() {
	runOnMain(func() { C.ollama_gtk_quit() })
}

// UpdateAvailable is called by the (disabled) updater. Updates are handled by
// the distro's package manager on Linux, so there is never anything to show.
func UpdateAvailable(ver string) error {
	return nil
}

// Tray callbacks. All are safe to call from any goroutine (e.g. a D-Bus handler).

// trayShow shows (and focuses) the main window, creating it if necessary.
func trayShow() { openUI("/") }

// trayOpenSettings shows the main window and navigates to the settings page.
func trayOpenSettings() {
	runOnMain(func() {
		centerWindow(wv.Run("/settings"))
	})
}

// trayQuit quits the application (closing the window only hides it).
func trayQuit() { quit() }

func osRun(shutdown func(), hasCompletedFirstRun, startHidden, showOnboarding bool, urlSchemeRequest string) {
	appShutdown = shutdown

	// GTK needs a display. Fail with a clear message instead of a webview crash.
	cAppID := C.CString(appID)
	defer C.free(unsafe.Pointer(cAppID))
	if C.ollama_gtk_init(cAppID) == 0 {
		log.Fatalf("Failed to start: unable to open a display (is DISPLAY or WAYLAND_DISPLAY set?)")
	}

	startInstanceServer()
	defer func() {
		if instanceListener != nil {
			instanceListener.Close()
		}
	}()

	// The tray keeps the app reachable while the window is hidden. A desktop
	// without a StatusNotifierItem host (stock GNOME) has no tray: the app
	// still works, and launching it again shows the window.
	tray, err := linuxtray.New(assets.TrayPNG, assets.TrayUpgradePNG, linuxtray.Callbacks{
		Show: trayShow, Settings: trayOpenSettings, Quit: trayQuit,
	})
	if err != nil {
		slog.Warn("tray unavailable", "error", err)
	} else {
		if err := tray.Start(); err != nil {
			slog.Warn("tray not shown", "error", err)
			if startHidden && errors.Is(err, linuxtray.ErrNoWatcher) {
				// Nothing to click on: don't leave the user with an invisible app.
				startHidden = false
			}
		}
		defer tray.Close()
	}

	// We are on the main thread here, so the first window can be created
	// directly; the page's "ready" binding shows it once it has rendered.
	runInitialWindowsUI(startHidden, showOnboarding, rememberedHomePath(), urlSchemeRequest, startHiddenTasks, handleURLSchemeInCurrentInstance, func(path string) {
		centerWindow(wv.Run(path))
	})

	if !hasCompletedFirstRun {
		// Only create the autostart entry on first start so we can respect
		// the user deleting it.
		if err := createLoginShortcut(); err != nil {
			slog.Warn("unable to create autostart entry", "error", err)
		}
	}

	// Blocks until quit() is called.
	C.ollama_gtk_main()

	wv.Terminate()
}

// ---------------------------------------------------------------------------
// window helpers; ptr is the GtkWindow* returned by webview.Window().
// All must be called on the GTK main thread.
// ---------------------------------------------------------------------------

func centerWindow(ptr unsafe.Pointer) {
	if ptr != nil {
		C.ollama_center_window(ptr)
	}
}

func showWindow(ptr unsafe.Pointer) {
	if ptr != nil {
		C.ollama_show_window(ptr)
	}
}

// hideWindow hides the window. The delete-event hook installed here makes the
// window manager's close button hide the window as well.
func hideWindow(ptr unsafe.Pointer) {
	if ptr != nil {
		C.ollama_hide_window(ptr)
	}
}

func setOnboardingWindowStyle(_ unsafe.Pointer, _ bool) {}

// The window uses the desktop's native title bar.
func drag(ptr unsafe.Pointer) {}

func doubleClick(ptr unsafe.Pointer) {}

// ---------------------------------------------------------------------------
// "background" argument: start a hidden copy and wait for it, as on Windows.
// ---------------------------------------------------------------------------

func runInBackground() {
	exe, err := os.Executable()
	if err != nil {
		slog.Error("failed to get executable path", "error", err)
		os.Exit(1)
	}
	if err := exec.Command(exe, "hidden").Run(); err != nil {
		slog.Error("failed to run Ollama", "exe", exe, "error", err)
		os.Exit(1)
	}
}

// checkAndHandleExistingInstance is only called on Windows (app.go); on Linux
// single-instance handling, including URL forwarding, is in handleExistingInstance.
func checkAndHandleExistingInstance(string) {}

// ---------------------------------------------------------------------------
// Autostart
// ---------------------------------------------------------------------------

// desktopExecQuote quotes a path for the Exec key of a desktop entry.
func desktopExecQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\\\`, `"`, `\"`, "`", "\\`", `$`, `\$`, `%`, `%%`)
	return `"` + r.Replace(s) + `"`
}

// createLoginShortcut writes ~/.config/autostart/ollama-app.desktop if it does
// not exist yet, so the app starts hidden at login. The Windows equivalent
// copies a Startup shortcut; "hidden" is the same start-hidden argument.
func createLoginShortcut() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("unable to determine executable: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	// Don't register throwaway `go run` binaries.
	if strings.HasPrefix(exe, os.TempDir()+string(os.PathSeparator)+"go-build") {
		slog.Debug("running from go build cache, skipping autostart entry")
		return nil
	}

	cfg, err := os.UserConfigDir()
	if err != nil {
		return fmt.Errorf("unable to determine config dir: %w", err)
	}
	dir := filepath.Join(cfg, "autostart")
	path := filepath.Join(dir, "ollama-app.desktop")

	if _, err := os.Stat(path); err == nil {
		slog.Debug("autostart entry already exists", "path", path)
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	entry := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Ollama
Comment=Run and chat with large language models locally
Exec=%s hidden
Icon=ollama
Terminal=false
X-GNOME-Autostart-enabled=true
`, desktopExecQuote(exe))
	if err := os.WriteFile(path, []byte(entry), 0o644); err != nil {
		return err
	}
	slog.Info("created autostart entry", "path", path)
	return nil
}

// ---------------------------------------------------------------------------
// Single instance
//
// The first instance listens on a unix socket in $XDG_RUNTIME_DIR. A second
// launch connects, forwards its request (show the window, and/or an ollama://
// URL) as one line and exits.
// ---------------------------------------------------------------------------

func instanceSocketPath() (string, error) {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" && filepath.IsAbs(dir) {
		return filepath.Join(dir, "ollama-app.sock"), nil
	}
	// No runtime dir (unusual): use a private per-user dir under the temp dir.
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("ollama-app-%d", os.Getuid()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		return "", fmt.Errorf("%s is not a private directory", dir)
	}
	return filepath.Join(dir, "ollama-app.sock"), nil
}

func urlFromArgs() string {
	for _, arg := range os.Args[1:] {
		if strings.HasPrefix(arg, "ollama://") {
			return arg
		}
	}
	return ""
}

// handleExistingInstance forwards this launch to an already running instance
// and exits, or becomes the primary instance by taking the socket.
func handleExistingInstance(startHidden bool) bool {
	path, err := instanceSocketPath()
	if err != nil {
		slog.Warn("single instance disabled", "error", err)
		return true
	}

	for range 3 {
		ln, err := net.Listen("unix", path)
		if err == nil {
			_ = os.Chmod(path, 0o600)
			instanceListener = ln
			return true
		}

		conn, derr := net.DialTimeout("unix", path, 2*time.Second)
		if derr != nil {
			// Nobody is listening: stale socket from a crashed instance.
			slog.Debug("removing stale instance socket", "path", path, "error", derr)
			os.Remove(path)
			continue
		}

		msg := "PING"
		if u := urlFromArgs(); u != "" {
			msg = "URL " + u
		} else if !startHidden {
			msg = "SHOW"
		}
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		fmt.Fprintln(conn, msg)
		// Wait for the primary to acknowledge so a quick exit can't drop the request.
		_, _ = bufio.NewReader(conn).ReadString('\n')
		conn.Close()
		slog.Info("existing instance found, exiting", "request", strings.SplitN(msg, " ", 2)[0])
		os.Exit(0)
	}

	slog.Warn("unable to claim instance socket, continuing without single-instance protection", "path", path)
	return true
}

// startInstanceServer serves requests forwarded by later launches.
func startInstanceServer() {
	ln := instanceListener
	if ln == nil {
		return
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				if !errors.Is(err, net.ErrClosed) {
					slog.Warn("instance socket accept failed", "error", err)
				}
				return
			}
			go handleInstanceConn(conn)
		}
	}()
}

func handleInstanceConn(conn net.Conn) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil && line == "" {
		return
	}
	line = strings.TrimSpace(line)
	switch {
	case line == "SHOW":
		slog.Debug("second launch: showing window")
		trayShow()
	case strings.HasPrefix(line, "URL "):
		u := strings.TrimPrefix(line, "URL ")
		if !strings.HasPrefix(u, "ollama://") {
			slog.Warn("ignoring forwarded request with unexpected URL")
			break
		}
		slog.Info("second launch: handling URL", "url", u)
		handleURLSchemeInCurrentInstance(u)
	case line == "PING":
	default:
		slog.Warn("ignoring unknown instance request")
	}
	fmt.Fprintln(conn, "OK")
}
