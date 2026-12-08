//go:build linux

// Package linuxtray shows a system tray icon on Linux using the
// StatusNotifierItem (SNI) and com.canonical.dbusmenu D-Bus interfaces, as
// implemented by KDE Plasma and most other desktops (GNOME needs the
// AppIndicator extension). It is pure Go and needs no icon theme or toolkit.
package linuxtray

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	watcherName  = "org.kde.StatusNotifierWatcher"
	watcherPath  = "/StatusNotifierWatcher"
	watcherIface = "org.kde.StatusNotifierWatcher"

	sniIface = "org.kde.StatusNotifierItem"
	sniPath  = dbus.ObjectPath("/StatusNotifierItem")
	menuPath = dbus.ObjectPath("/MenuBar")

	// Icon names are left empty on purpose: the icon is sent as a pixmap only.
	// A themed name would either resolve to the full-colour application icon
	// or, on hosts that do not fall back to the pixmap, to nothing at all.
	iconName       = ""
	updateIconName = ""
	tooltipTitle   = "Ollama"
)

// ErrNoWatcher is returned by Start when no StatusNotifierWatcher is on the
// session bus (for example stock GNOME without the AppIndicator extension).
// The Tray keeps running and registers itself if a watcher appears later, so
// callers may treat this error as non-fatal, but should still call Close.
var ErrNoWatcher = errors.New("linuxtray: no " + watcherName + " on the session bus; the desktop has no system tray support")

// Callbacks are invoked on their own goroutine. Any of them may be nil.
type Callbacks struct {
	Show, Settings, Quit, Update func()
}

// Tray is a StatusNotifierItem with a dbusmenu menu.
type Tray struct {
	cb        Callbacks
	pixmaps   []pixmap
	updatePix []pixmap
	menu      *menuModel
	busName   string
	closeOnce sync.Once
	done      chan struct{}
	wg        sync.WaitGroup

	mu      sync.Mutex
	conn    *dbus.Conn
	props   *prop.Properties
	started bool
	closed  bool
}

// New prepares a tray from PNG-encoded icons. It does not touch D-Bus.
func New(icon, updateIcon []byte, cb Callbacks) (*Tray, error) {
	pix, err := buildPixmaps(icon)
	if err != nil {
		return nil, err
	}
	upix, err := buildPixmaps(updateIcon)
	if err != nil {
		return nil, fmt.Errorf("update icon: %w", err)
	}
	t := &Tray{
		cb:        cb,
		pixmaps:   pix,
		updatePix: upix,
		done:      make(chan struct{}),
		busName:   fmt.Sprintf("org.kde.StatusNotifierItem-%d-1", os.Getpid()),
	}
	t.menu = newMenuModel(t.menuClicked)
	return t, nil
}

// fire runs cb on its own goroutine, tolerating nil and panics.
func fire(name string, f func()) {
	if f == nil {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("tray callback panicked", "callback", name, "panic", r)
			}
		}()
		f()
	}()
}

func (t *Tray) menuClicked(id int32) {
	switch id {
	case menuOpenID:
		fire("show", t.cb.Show)
	case menuSettingsID:
		fire("settings", t.cb.Settings)
	case menuQuitID:
		fire("quit", t.cb.Quit)
	case menuUpdateID:
		fire("update", t.cb.Update)
	}
}

// sniObj is the exported StatusNotifierItem object; every exported method is
// part of the D-Bus interface.
type sniObj struct{ t *Tray }

func (o *sniObj) Activate(x, y int32) *dbus.Error {
	fire("show", o.t.cb.Show)
	return nil
}

func (o *sniObj) SecondaryActivate(x, y int32) *dbus.Error {
	fire("show", o.t.cb.Show)
	return nil
}

// ContextMenu is a no-op: hosts render the menu from the Menu property.
func (o *sniObj) ContextMenu(x, y int32) *dbus.Error { return nil }

func (o *sniObj) Scroll(delta int32, orientation string) *dbus.Error { return nil }

type tooltip struct {
	IconName    string
	IconPixmap  []pixmap
	Title       string
	Description string
}

// Start connects to the session bus, exports the tray objects and registers
// with the StatusNotifierWatcher. It does not block. If no watcher is present
// it returns ErrNoWatcher, but keeps watching for one to appear.
func (t *Tray) Start() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return errors.New("linuxtray: tray is closed")
	}
	if t.started {
		return errors.New("linuxtray: already started")
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("linuxtray: connect to session bus: %w", err)
	}
	if err := t.setup(conn); err != nil {
		conn.Close()
		return err
	}
	t.conn = conn
	t.started = true

	sigs := make(chan *dbus.Signal, 16)
	conn.Signal(sigs)
	t.wg.Add(1)
	go t.watchLoop(conn, sigs)

	has, err := t.watcherPresent(conn)
	if err != nil {
		return fmt.Errorf("linuxtray: query bus: %w", err)
	}
	if !has {
		return ErrNoWatcher
	}
	if err := t.register(conn); err != nil {
		return fmt.Errorf("linuxtray: register with %s: %w", watcherName, err)
	}
	return nil
}

func (t *Tray) setup(conn *dbus.Conn) error {
	props, err := prop.Export(conn, sniPath, prop.Map{
		sniIface: {
			"Category":            {Value: "ApplicationStatus"},
			"Id":                  {Value: "ollama"},
			"Title":               {Value: tooltipTitle},
			"Status":              {Value: "Active"},
			"WindowId":            {Value: uint32(0)},
			"IconThemePath":       {Value: ""},
			"IconName":            {Value: iconName},
			"IconPixmap":          {Value: t.pixmaps},
			"OverlayIconName":     {Value: ""},
			"OverlayIconPixmap":   {Value: []pixmap{}},
			"AttentionIconName":   {Value: ""},
			"AttentionIconPixmap": {Value: []pixmap{}},
			"AttentionMovieName":  {Value: ""},
			"ToolTip":             {Value: tooltip{IconName: iconName, IconPixmap: []pixmap{}, Title: tooltipTitle}},
			"ItemIsMenu":          {Value: false},
			"Menu":                {Value: menuPath},
		},
	})
	if err != nil {
		return fmt.Errorf("linuxtray: export properties: %w", err)
	}
	t.props = props
	if err := conn.Export(&sniObj{t}, sniPath, sniIface); err != nil {
		return fmt.Errorf("linuxtray: export item: %w", err)
	}

	menuProps, err := prop.Export(conn, menuPath, prop.Map{
		menuIface: {
			"Version":       {Value: uint32(3)},
			"TextDirection": {Value: "ltr"},
			"Status":        {Value: "normal"},
			"IconThemePath": {Value: []string{}},
		},
	})
	if err != nil {
		return fmt.Errorf("linuxtray: export menu properties: %w", err)
	}
	mo := &menuObj{t.menu}
	if err := conn.Export(mo, menuPath, menuIface); err != nil {
		return fmt.Errorf("linuxtray: export menu: %w", err)
	}

	sniNode := introspect.Node{Name: string(sniPath), Interfaces: []introspect.Interface{
		introspect.IntrospectData,
		prop.IntrospectData,
		{
			Name:       sniIface,
			Methods:    introspect.Methods(&sniObj{t}),
			Properties: props.Introspection(sniIface),
			Signals: []introspect.Signal{
				{Name: "NewTitle"}, {Name: "NewIcon"}, {Name: "NewAttentionIcon"},
				{Name: "NewOverlayIcon"}, {Name: "NewToolTip"},
				{Name: "NewStatus", Args: []introspect.Arg{{Name: "status", Type: "s"}}},
			},
		},
	}}
	menuNode := introspect.Node{Name: string(menuPath), Interfaces: []introspect.Interface{
		introspect.IntrospectData,
		prop.IntrospectData,
		{
			Name:       menuIface,
			Methods:    introspect.Methods(mo),
			Properties: menuProps.Introspection(menuIface),
			Signals: []introspect.Signal{
				{Name: "ItemsPropertiesUpdated", Args: []introspect.Arg{
					{Name: "updatedProps", Type: "a(ia{sv})"}, {Name: "removedProps", Type: "a(ias)"}}},
				{Name: "LayoutUpdated", Args: []introspect.Arg{
					{Name: "revision", Type: "u"}, {Name: "parent", Type: "i"}}},
				{Name: "ItemActivationRequested", Args: []introspect.Arg{
					{Name: "id", Type: "i"}, {Name: "timestamp", Type: "u"}}},
			},
		},
	}}
	if err := conn.Export(introspect.NewIntrospectable(&sniNode), sniPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return fmt.Errorf("linuxtray: export introspection: %w", err)
	}
	if err := conn.Export(introspect.NewIntrospectable(&menuNode), menuPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return fmt.Errorf("linuxtray: export menu introspection: %w", err)
	}

	reply, err := conn.RequestName(t.busName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return fmt.Errorf("linuxtray: request bus name: %w", err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		return fmt.Errorf("linuxtray: bus name %s is already owned", t.busName)
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender("org.freedesktop.DBus"),
		dbus.WithMatchObjectPath("/org/freedesktop/DBus"),
		dbus.WithMatchInterface("org.freedesktop.DBus"),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, watcherName),
	); err != nil {
		return fmt.Errorf("linuxtray: watch NameOwnerChanged: %w", err)
	}
	return nil
}

func (t *Tray) watcherPresent(conn *dbus.Conn) (bool, error) {
	var has bool
	err := conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, watcherName).Store(&has)
	return has, err
}

func (t *Tray) register(conn *dbus.Conn) error {
	return conn.Object(watcherName, watcherPath).Call(watcherIface+".RegisterStatusNotifierItem", 0, t.busName).Err
}

// registerWithRetry is used after the watcher (re)appears: it may own its name
// before it has exported its object.
func (t *Tray) registerWithRetry(conn *dbus.Conn) {
	delay := 50 * time.Millisecond
	for i := 0; i < 8; i++ {
		select {
		case <-t.done:
			return
		case <-time.After(delay):
		}
		err := t.register(conn)
		if err == nil {
			slog.Debug("tray registered with StatusNotifierWatcher")
			return
		}
		slog.Debug("tray registration failed, retrying", "error", err)
		delay *= 2
	}
	slog.Warn("unable to register tray with StatusNotifierWatcher")
}

func (t *Tray) watchLoop(conn *dbus.Conn, sigs chan *dbus.Signal) {
	defer t.wg.Done()
	for {
		select {
		case <-t.done:
			return
		case s, ok := <-sigs:
			if !ok {
				return
			}
			if s.Name != "org.freedesktop.DBus.NameOwnerChanged" || len(s.Body) != 3 {
				continue
			}
			name, _ := s.Body[0].(string)
			newOwner, _ := s.Body[2].(string)
			if name != watcherName || newOwner == "" {
				continue
			}
			slog.Debug("StatusNotifierWatcher appeared, registering tray")
			t.registerWithRetry(conn)
		}
	}
}

// UpdateAvailable switches to the update icon and reveals the update menu item.
func (t *Tray) UpdateAvailable(ver string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.started || t.closed {
		return errors.New("linuxtray: tray is not running")
	}
	conn := t.conn
	set := func(name string, v any) error {
		t.props.SetMust(sniIface, name, v)
		return nil
	}
	desc := "An update is available"
	if ver != "" {
		desc = fmt.Sprintf("Ollama version %s is ready to install", ver)
	}
	if err := set("IconPixmap", t.updatePix); err != nil {
		return err
	}
	if err := set("IconName", updateIconName); err != nil {
		return err
	}
	if err := set("ToolTip", tooltip{IconName: updateIconName, IconPixmap: []pixmap{}, Title: tooltipTitle, Description: desc}); err != nil {
		return err
	}

	_, rev, updated := t.menu.setUpdateVisible(true)
	if len(updated) > 0 {
		if err := conn.Emit(menuPath, menuIface+".ItemsPropertiesUpdated", updated, []removedEntry{}); err != nil {
			return err
		}
		if err := conn.Emit(menuPath, menuIface+".LayoutUpdated", rev, int32(0)); err != nil {
			return err
		}
	}
	if err := conn.Emit(sniPath, sniIface+".NewIcon"); err != nil {
		return err
	}
	return conn.Emit(sniPath, sniIface+".NewToolTip")
}

// Close releases the bus name and connection. It is safe to call repeatedly.
func (t *Tray) Close() {
	t.closeOnce.Do(func() {
		t.mu.Lock()
		t.closed = true
		conn := t.conn
		t.mu.Unlock()
		close(t.done)
		if conn != nil {
			// Closing the connection drops our name, which makes the watcher
			// unregister the item (StatusNotifierItemUnregistered).
			if _, err := conn.ReleaseName(t.busName); err != nil {
				slog.Debug("release tray bus name", "error", err)
			}
			conn.Close()
		}
		t.wg.Wait()
	})
}
