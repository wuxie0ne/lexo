// Package instance coordinates launches before Lexo opens its database or UI.
package instance

// Old releases predate the named event. Require both the workspace and a
// Lexo-specific popup from the same process, including hidden tray windows.
type windowsByPID map[uint32]uint8

func (seen windowsByPID) match(pid uint32, class, title string) bool {
	if pid == 0 || class != "WailsWebviewWindow" {
		return false
	}
	switch title {
	case "Lexo":
		seen[pid] |= 1
	case "Lexo · input", "Lexo · insight":
		seen[pid] |= 2
	}
	return seen[pid] == 3
}
