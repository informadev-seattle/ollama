package updater

import (
	"errors"
	"os"
	"path/filepath"
)

// Auto-update is disabled on Linux: packages are updated by the distribution's
// package manager. Everything here is a no-op so the shared code compiles and
// the app never checks for, downloads or installs updates.

func init() {
	Disabled = true
	VerifyDownload = func() error { return errors.New("updates are not supported on linux") }
	Installer = "ollama-linux.tgz" // never downloaded: the checker is disabled
	UserAgentOS = "Linux"

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}
	appDataDir := filepath.Join(cacheDir, "ollama")
	UpdateStageDir = filepath.Join(appDataDir, "updates")
	UpgradeMarkerFile = filepath.Join(appDataDir, "upgraded")
	UpgradeLogFile = filepath.Join(appDataDir, "upgrade.log")
}

var errUnsupported = errors.New("updates are not supported on linux; use your package manager")

// DoUpgrade always fails on Linux.
func DoUpgrade(interactive bool) error { return errUnsupported }

// DoPostUpgradeCleanup does nothing on Linux.
func DoPostUpgradeCleanup() error { return nil }

// DoUpgradeAtStartup always fails on Linux.
func DoUpgradeAtStartup() error { return errUnsupported }

// IsUpdatePending is always false on Linux.
func IsUpdatePending() bool { return false }
