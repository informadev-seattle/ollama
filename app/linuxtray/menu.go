//go:build linux

package linuxtray

import (
	"sync"

	"github.com/godbus/dbus/v5"
)

const (
	menuIface = "com.canonical.dbusmenu"

	menuRootID        int32 = 0
	menuOpenID        int32 = 1
	menuSettingsID    int32 = 2
	menuSeparatorID   int32 = 3
	menuQuitID        int32 = 4
	menuUpdateInfoID  int32 = 5
	menuUpdateID      int32 = 6
	menuUpdateSepID   int32 = 7
	menuOpenLabel           = "Open Ollama"
	menuSettingsLabel       = "Settings…"
	menuQuitLabel           = "Quit Ollama"
	menuUpdateInfo          = "An update is available"
	menuUpdateLabel         = "Restart to update"
)

// layout is the dbusmenu (ia{sv}av) node type.
type layout struct {
	ID       int32
	Props    map[string]dbus.Variant
	Children []dbus.Variant
}

type propsEntry struct {
	ID    int32
	Props map[string]dbus.Variant
}

type removedEntry struct {
	ID    int32
	Names []string
}

type menuEvent struct {
	ID        int32
	EventID   string
	Data      dbus.Variant
	Timestamp uint32
}

type menuItem struct {
	id        int32
	label     string
	separator bool
	enabled   bool
	visible   bool
}

// menuModel holds the menu state shared between the tray and the D-Bus object.
type menuModel struct {
	mu       sync.Mutex
	revision uint32
	items    []*menuItem // display order
	onClick  func(id int32)
}

func newMenuModel(onClick func(id int32)) *menuModel {
	return &menuModel{
		revision: 1,
		onClick:  onClick,
		items: []*menuItem{
			{id: menuUpdateInfoID, label: menuUpdateInfo, enabled: false},
			{id: menuUpdateID, label: menuUpdateLabel, enabled: true},
			{id: menuUpdateSepID, separator: true, enabled: true},
			{id: menuOpenID, label: menuOpenLabel, enabled: true, visible: true},
			{id: menuSettingsID, label: menuSettingsLabel, enabled: true, visible: true},
			{id: menuSeparatorID, separator: true, enabled: true, visible: true},
			{id: menuQuitID, label: menuQuitLabel, enabled: true, visible: true},
		},
	}
}

func (m *menuModel) find(id int32) *menuItem {
	for _, it := range m.items {
		if it.id == id {
			return it
		}
	}
	return nil
}

func itemProps(it *menuItem, names []string) map[string]dbus.Variant {
	all := map[string]dbus.Variant{
		"enabled": dbus.MakeVariant(it.enabled),
		"visible": dbus.MakeVariant(it.visible),
	}
	if it.separator {
		all["type"] = dbus.MakeVariant("separator")
	} else {
		all["label"] = dbus.MakeVariant(it.label)
	}
	return filterProps(all, names)
}

func rootProps(names []string) map[string]dbus.Variant {
	return filterProps(map[string]dbus.Variant{
		"children-display": dbus.MakeVariant("submenu"),
	}, names)
}

func filterProps(all map[string]dbus.Variant, names []string) map[string]dbus.Variant {
	if len(names) == 0 {
		return all
	}
	out := make(map[string]dbus.Variant, len(names))
	for _, n := range names {
		if v, ok := all[n]; ok {
			out[n] = v
		}
	}
	return out
}

// setUpdateVisible shows or hides the update entries. It reports whether
// anything changed and the new revision.
func (m *menuModel) setUpdateVisible(v bool) (changed bool, rev uint32, updated []propsEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range []int32{menuUpdateInfoID, menuUpdateID, menuUpdateSepID} {
		it := m.find(id)
		if it.visible != v {
			it.visible = v
			changed = true
			updated = append(updated, propsEntry{ID: id, Props: map[string]dbus.Variant{"visible": dbus.MakeVariant(v)}})
		}
	}
	if changed {
		m.revision++
	}
	return changed, m.revision, updated
}

// menuObj is the exported com.canonical.dbusmenu object. Every exported
// method is part of the D-Bus interface.
type menuObj struct{ m *menuModel }

func (o *menuObj) GetLayout(parentID, depth int32, names []string) (uint32, layout, *dbus.Error) {
	m := o.m
	m.mu.Lock()
	defer m.mu.Unlock()
	if parentID == menuRootID {
		l := layout{ID: menuRootID, Props: rootProps(names), Children: []dbus.Variant{}}
		if depth != 0 {
			for _, it := range m.items {
				l.Children = append(l.Children, dbus.MakeVariant(layout{ID: it.id, Props: itemProps(it, names), Children: []dbus.Variant{}}))
			}
		}
		return m.revision, l, nil
	}
	it := m.find(parentID)
	if it == nil {
		return 0, layout{}, dbus.MakeFailedError(errNoItem(parentID))
	}
	return m.revision, layout{ID: it.id, Props: itemProps(it, names), Children: []dbus.Variant{}}, nil
}

func (o *menuObj) GetGroupProperties(ids []int32, names []string) ([]propsEntry, *dbus.Error) {
	m := o.m
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []propsEntry{}
	if len(ids) == 0 {
		out = append(out, propsEntry{ID: menuRootID, Props: rootProps(names)})
		for _, it := range m.items {
			out = append(out, propsEntry{ID: it.id, Props: itemProps(it, names)})
		}
		return out, nil
	}
	for _, id := range ids {
		if id == menuRootID {
			out = append(out, propsEntry{ID: id, Props: rootProps(names)})
		} else if it := m.find(id); it != nil {
			out = append(out, propsEntry{ID: id, Props: itemProps(it, names)})
		}
	}
	return out, nil
}

func (o *menuObj) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	m := o.m
	m.mu.Lock()
	defer m.mu.Unlock()
	var props map[string]dbus.Variant
	if id == menuRootID {
		props = rootProps(nil)
	} else if it := m.find(id); it != nil {
		props = itemProps(it, nil)
	} else {
		return dbus.Variant{}, dbus.MakeFailedError(errNoItem(id))
	}
	v, ok := props[name]
	if !ok {
		return dbus.Variant{}, dbus.MakeFailedError(errNoProp(name))
	}
	return v, nil
}

func (o *menuObj) Event(id int32, eventID string, data dbus.Variant, timestamp uint32) *dbus.Error {
	o.m.mu.Lock()
	it := o.m.find(id)
	o.m.mu.Unlock()
	if it == nil {
		return dbus.MakeFailedError(errNoItem(id))
	}
	if eventID == "clicked" && o.m.onClick != nil {
		o.m.onClick(id)
	}
	return nil
}

func (o *menuObj) EventGroup(events []menuEvent) ([]int32, *dbus.Error) {
	bad := []int32{}
	for _, e := range events {
		if err := o.Event(e.ID, e.EventID, e.Data, e.Timestamp); err != nil {
			bad = append(bad, e.ID)
		}
	}
	if len(bad) == len(events) && len(events) > 0 {
		return bad, dbus.MakeFailedError(errNoItem(bad[0]))
	}
	return bad, nil
}

func (o *menuObj) AboutToShow(id int32) (bool, *dbus.Error) {
	return false, nil
}

func (o *menuObj) AboutToShowGroup(ids []int32) ([]int32, []int32, *dbus.Error) {
	return []int32{}, []int32{}, nil
}
