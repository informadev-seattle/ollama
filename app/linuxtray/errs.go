//go:build linux

package linuxtray

import "fmt"

func errNoItem(id int32) error    { return fmt.Errorf("no such menu item %d", id) }
func errNoProp(name string) error { return fmt.Errorf("no such property %q", name) }
