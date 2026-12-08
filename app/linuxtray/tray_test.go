//go:build linux

package linuxtray

import (
	"bufio"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

const wait = 5 * time.Second

func startBus(t *testing.T) {
	t.Helper()
	path, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon not available")
	}
	cmd := exec.Command(path, "--session", "--print-address", "--nofork")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start dbus-daemon: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	addr, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Skipf("cannot read dbus address: %v", err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(addr))
}

func pngBytes(t *testing.T, size int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type fakeWatcher struct {
	conn *dbus.Conn
	regs chan string
}

func (w *fakeWatcher) RegisterStatusNotifierItem(service string) *dbus.Error {
	w.regs <- service
	return nil
}

func startWatcher(t *testing.T, regs chan string) *fakeWatcher {
	t.Helper()
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	w := &fakeWatcher{conn: conn, regs: regs}
	if err := conn.Export(w, watcherPath, watcherIface); err != nil {
		t.Fatal(err)
	}
	if r, err := conn.RequestName(watcherName, dbus.NameFlagDoNotQueue); err != nil || r != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("watcher name: %v %v", r, err)
	}
	t.Cleanup(func() { conn.Close() })
	return w
}

type counters struct {
	mu sync.Mutex
	n  map[string]int
	ch chan string
}

func newCounters() *counters { return &counters{n: map[string]int{}, ch: make(chan string, 32)} }
func (c *counters) fn(name string) func() {
	return func() {
		c.mu.Lock()
		c.n[name]++
		c.mu.Unlock()
		c.ch <- name
	}
}
func (c *counters) expect(t *testing.T, name string) {
	t.Helper()
	select {
	case got := <-c.ch:
		if got != name {
			t.Fatalf("callback %q fired, want %q", got, name)
		}
	case <-time.After(wait):
		t.Fatalf("callback %q did not fire", name)
	}
}
func (c *counters) none(t *testing.T) {
	t.Helper()
	select {
	case got := <-c.ch:
		t.Fatalf("unexpected callback %q", got)
	case <-time.After(100 * time.Millisecond):
	}
}

type env struct {
	tray   *Tray
	client *dbus.Conn
	cbs    *counters
	regs   chan string
	w      *fakeWatcher
}

func setup(t *testing.T) *env {
	t.Helper()
	startBus(t)
	regs := make(chan string, 8)
	w := startWatcher(t, regs)
	cbs := newCounters()
	tr, err := New(pngBytes(t, 64, color.NRGBA{R: 255, A: 255}), pngBytes(t, 40, color.NRGBA{G: 255, A: 255}),
		Callbacks{Show: cbs.fn("show"), Settings: cbs.fn("settings"), Quit: cbs.fn("quit"), Update: cbs.fn("update")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tr.Close)
	if err := tr.Start(); err != nil {
		t.Fatal(err)
	}
	client, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return &env{tr, client, cbs, regs, w}
}

func (e *env) obj(p dbus.ObjectPath) dbus.BusObject { return e.client.Object(e.tray.busName, p) }

func (e *env) prop(t *testing.T, name string) dbus.Variant {
	t.Helper()
	v, err := e.obj(sniPath).GetProperty(sniIface + "." + name)
	if err != nil {
		t.Fatalf("get %s: %v", name, err)
	}
	return v
}

func (e *env) layout(t *testing.T) (uint32, layout) {
	t.Helper()
	var rev uint32
	var l layout
	if err := e.obj(menuPath).Call(menuIface+".GetLayout", 0, int32(0), int32(-1), []string{}).Store(&rev, &l); err != nil {
		t.Fatal(err)
	}
	return rev, l
}

func (e *env) pixmaps(t *testing.T) []pixmap {
	t.Helper()
	var px []pixmap
	if err := e.prop(t, "IconPixmap").Store(&px); err != nil {
		t.Fatal(err)
	}
	return px
}

func recvReg(t *testing.T, regs chan string) string {
	t.Helper()
	select {
	case s := <-regs:
		return s
	case <-time.After(wait):
		t.Fatal("no registration")
		return ""
	}
}

func visibleLabels(t *testing.T, l layout) []string {
	t.Helper()
	var out []string
	for _, c := range l.Children {
		var ch layout
		if err := c.Store(&ch); err != nil {
			t.Fatal(err)
		}
		if v, ok := ch.Props["visible"]; ok && v.Value().(bool) {
			if ty, ok := ch.Props["type"]; ok && ty.Value() == "separator" {
				out = append(out, "---")
			} else {
				out = append(out, ch.Props["label"].Value().(string))
			}
		}
	}
	return out
}

func TestRegisterAndProperties(t *testing.T) {
	e := setup(t)
	if got := recvReg(t, e.regs); got != e.tray.busName {
		t.Fatalf("registered %q, want %q", got, e.tray.busName)
	}
	for name, want := range map[string]any{
		"Id": "ollama", "Category": "ApplicationStatus", "Status": "Active",
		"Title": "Ollama", "IconName": "", "ItemIsMenu": false, "Menu": menuPath,
	} {
		if got := e.prop(t, name).Value(); got != want {
			t.Errorf("%s = %v (%T), want %v", name, got, got, want)
		}
	}
	px := e.pixmaps(t)
	if len(px) != len(iconSizes) {
		t.Fatalf("got %d pixmaps", len(px))
	}
	for i, p := range px {
		if int(p.W) != iconSizes[i] || p.W != p.H || len(p.Data) != int(p.W*p.H*4) {
			t.Errorf("pixmap %d: %dx%d, %d bytes", i, p.W, p.H, len(p.Data))
		}
		if p.Data[0] != 255 || p.Data[1] != 255 || p.Data[2] != 0 || p.Data[3] != 0 {
			t.Errorf("pixmap %d first pixel %v, want ARGB ff ff 00 00", i, p.Data[:4])
		}
	}
	var tt tooltip
	if err := e.prop(t, "ToolTip").Store(&tt); err != nil || tt.Title != "Ollama" {
		t.Errorf("tooltip %+v %v", tt, err)
	}
	// Introspection and GetAll work.
	var xml string
	if err := e.obj(sniPath).Call("org.freedesktop.DBus.Introspectable.Introspect", 0).Store(&xml); err != nil || !strings.Contains(xml, "NewIcon") {
		t.Errorf("introspect: %v %q", err, xml)
	}
	var all map[string]dbus.Variant
	if err := e.obj(menuPath).Call("org.freedesktop.DBus.Properties.GetAll", 0, menuIface).Store(&all); err != nil {
		t.Fatal(err)
	}
	if all["Version"].Value() != uint32(3) || all["Status"].Value() != "normal" {
		t.Errorf("menu props %v", all)
	}
	if err := e.obj(menuPath).Call("org.freedesktop.DBus.Introspectable.Introspect", 0).Store(&xml); err != nil || !strings.Contains(xml, "GetLayout") {
		t.Errorf("menu introspect: %v", err)
	}
}

func TestMenuLayoutAndEvents(t *testing.T) {
	e := setup(t)
	_, l := e.layout(t)
	got := visibleLabels(t, l)
	want := []string{"Open Ollama", "Settings…", "---", "Quit Ollama"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("visible items %v, want %v", got, want)
	}
	var gp []propsEntry
	if err := e.obj(menuPath).Call(menuIface+".GetGroupProperties", 0, []int32{menuQuitID}, []string{"label"}).Store(&gp); err != nil ||
		len(gp) != 1 || gp[0].Props["label"].Value() != "Quit Ollama" {
		t.Errorf("GetGroupProperties: %v %v", gp, err)
	}
	var v dbus.Variant
	if err := e.obj(menuPath).Call(menuIface+".GetProperty", 0, menuOpenID, "label").Store(&v); err != nil || v.Value() != "Open Ollama" {
		t.Errorf("GetProperty: %v %v", v, err)
	}
	var need bool
	if err := e.obj(menuPath).Call(menuIface+".AboutToShow", 0, int32(0)).Store(&need); err != nil {
		t.Error(err)
	}
	var a, b []int32
	if err := e.obj(menuPath).Call(menuIface+".AboutToShowGroup", 0, []int32{0, 1}).Store(&a, &b); err != nil {
		t.Error(err)
	}

	for _, c := range []struct {
		id   int32
		name string
	}{{menuOpenID, "show"}, {menuSettingsID, "settings"}, {menuQuitID, "quit"}, {menuUpdateID, "update"}} {
		id, name := c.id, c.name
		if err := e.obj(menuPath).Call(menuIface+".Event", 0, id, "clicked", dbus.MakeVariant(""), uint32(0)).Err; err != nil {
			t.Fatal(err)
		}
		e.cbs.expect(t, name)
	}
	// Non-click events and the separator do nothing.
	e.obj(menuPath).Call(menuIface+".Event", 0, menuOpenID, "hovered", dbus.MakeVariant(""), uint32(0))
	e.obj(menuPath).Call(menuIface+".Event", 0, menuSeparatorID, "clicked", dbus.MakeVariant(""), uint32(0))
	e.cbs.none(t)
	if err := e.obj(menuPath).Call(menuIface+".Event", 0, int32(99), "clicked", dbus.MakeVariant(""), uint32(0)).Err; err == nil {
		t.Error("expected error for unknown id")
	}

	evs := []menuEvent{
		{menuOpenID, "clicked", dbus.MakeVariant(""), 0},
		{menuSettingsID, "clicked", dbus.MakeVariant(""), 0},
	}
	var bad []int32
	if err := e.obj(menuPath).Call(menuIface+".EventGroup", 0, evs).Store(&bad); err != nil || len(bad) != 0 {
		t.Fatalf("EventGroup: %v %v", bad, err)
	}
	// Callbacks run on separate goroutines, so order is not guaranteed.
	fired := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case n := <-e.cbs.ch:
			fired[n] = true
		case <-time.After(wait):
			t.Fatal("missing callback")
		}
	}
	if !fired["show"] || !fired["settings"] {
		t.Fatalf("callbacks fired: %v", fired)
	}
}

func TestActivate(t *testing.T) {
	e := setup(t)
	if err := e.obj(sniPath).Call(sniIface+".Activate", 0, int32(1), int32(2)).Err; err != nil {
		t.Fatal(err)
	}
	e.cbs.expect(t, "show")
}

func TestNilCallbacks(t *testing.T) {
	startBus(t)
	startWatcher(t, make(chan string, 4))
	tr, err := New(pngBytes(t, 32, color.NRGBA{A: 255}), pngBytes(t, 32, color.NRGBA{A: 255}), Callbacks{})
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	if err := tr.Start(); err != nil {
		t.Fatal(err)
	}
	c, _ := dbus.ConnectSessionBus()
	defer c.Close()
	for _, id := range []int32{menuOpenID, menuSettingsID, menuQuitID, menuUpdateID} {
		if err := c.Object(tr.busName, menuPath).Call(menuIface+".Event", 0, id, "clicked", dbus.MakeVariant(""), uint32(0)).Err; err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Object(tr.busName, sniPath).Call(sniIface+".Activate", 0, int32(0), int32(0)).Err; err != nil {
		t.Fatal(err)
	}
}

func TestUpdateAvailable(t *testing.T) {
	e := setup(t)
	before := e.pixmaps(t)
	rev0, _ := e.layout(t)

	sigs := make(chan *dbus.Signal, 32)
	e.client.Signal(sigs)
	for _, m := range []string{"NewIcon", "LayoutUpdated", "ItemsPropertiesUpdated"} {
		iface, path := sniIface, sniPath
		if m != "NewIcon" {
			iface, path = menuIface, menuPath
		}
		if err := e.client.AddMatchSignal(dbus.WithMatchObjectPath(path), dbus.WithMatchInterface(iface), dbus.WithMatchMember(m)); err != nil {
			t.Fatal(err)
		}
	}

	if err := e.tray.UpdateAvailable("1.2.3"); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	deadline := time.After(wait)
	for !(seen["NewIcon"] && seen["LayoutUpdated"] && seen["ItemsPropertiesUpdated"]) {
		select {
		case s := <-sigs:
			seen[s.Name[strings.LastIndex(s.Name, ".")+1:]] = true
		case <-deadline:
			t.Fatalf("signals seen: %v", seen)
		}
	}

	after := e.pixmaps(t)
	if bytes.Equal(before[0].Data, after[0].Data) || after[0].Data[2] != 255 {
		t.Error("icon pixmap did not change to update icon")
	}
	rev1, l := e.layout(t)
	if rev1 <= rev0 {
		t.Errorf("revision %d -> %d", rev0, rev1)
	}
	got := strings.Join(visibleLabels(t, l), "|")
	if want := "An update is available|Restart to update|---|Open Ollama|Settings…|---|Quit Ollama"; got != want {
		t.Errorf("items %q, want %q", got, want)
	}
	// Idempotent.
	if err := e.tray.UpdateAvailable("1.2.3"); err != nil {
		t.Fatal(err)
	}
	e.obj(menuPath).Call(menuIface+".Event", 0, menuUpdateID, "clicked", dbus.MakeVariant(""), uint32(0))
	e.cbs.expect(t, "update")
}

func TestWatcherRestart(t *testing.T) {
	e := setup(t)
	recvReg(t, e.regs)
	e.w.conn.Close()
	// Give the daemon a moment to drop the name, then bring up a new watcher.
	time.Sleep(100 * time.Millisecond)
	regs2 := make(chan string, 4)
	startWatcher(t, regs2)
	if got := recvReg(t, regs2); got != e.tray.busName {
		t.Fatalf("re-registered %q", got)
	}
}

func TestStartWithoutWatcher(t *testing.T) {
	startBus(t)
	tr, err := New(pngBytes(t, 32, color.NRGBA{A: 255}), pngBytes(t, 32, color.NRGBA{A: 255}), Callbacks{})
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	if err := tr.Start(); err == nil || !strings.Contains(err.Error(), "StatusNotifierWatcher") {
		t.Fatalf("Start err = %v, want descriptive no-watcher error", err)
	}
	// A watcher showing up later gets us registered.
	regs := make(chan string, 4)
	startWatcher(t, regs)
	if got := recvReg(t, regs); got != tr.busName {
		t.Fatalf("late registration %q", got)
	}
}

func TestCloseIdempotent(t *testing.T) {
	e := setup(t)
	e.tray.Close()
	e.tray.Close()
	var has bool
	if err := e.client.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, e.tray.busName).Store(&has); err != nil || has {
		t.Errorf("bus name still owned: %v %v", has, err)
	}
	if err := e.tray.UpdateAvailable("x"); err == nil {
		t.Error("UpdateAvailable after Close should fail")
	}
	// Close without Start.
	tr, _ := New(pngBytes(t, 32, color.NRGBA{A: 255}), pngBytes(t, 32, color.NRGBA{A: 255}), Callbacks{})
	tr.Close()
	tr.Close()
}

func TestBadIcon(t *testing.T) {
	if _, err := New([]byte("nope"), nil, Callbacks{}); err == nil {
		t.Error("expected error")
	}
}
