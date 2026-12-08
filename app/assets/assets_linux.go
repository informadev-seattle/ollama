package assets

import _ "embed"

// PNG versions of the tray icons, used by the StatusNotifierItem tray.
var (
	//go:embed tray.png
	TrayPNG []byte

	//go:embed tray_upgrade.png
	TrayUpgradePNG []byte
)
