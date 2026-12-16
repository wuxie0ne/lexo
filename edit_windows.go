package main

import (
	"runtime"
	"strings"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

var sendEditMessage = user32.NewProc("SendMessageTimeoutW")

// Some standard EDIT providers expose neither a TextPattern caret nor a
// selection. Use only a verified, focused, non-password native EDIT control.
// EM_GETLINE starts at the beginning of the line. Only return the caret window.
func editContext(field windows.HWND, owner windows.HWND, pid uint32) (string, string, bool) {
	if field == 0 {
		return "", "", false
	}
	focused := func() bool {
		var actual uint32
		tid, err := windows.GetWindowThreadProcessId(field, &actual)
		if err != nil || actual != pid || windows.GetForegroundWindow() != owner {
			return false
		}
		var info windows.GUIThreadInfo
		info.Size = uint32(unsafe.Sizeof(info))
		return windows.GetGUIThreadInfo(tid, &info) == nil && info.Focus == field
	}
	if !focused() || !strings.EqualFold(w32.GetClassName(w32.HWND(field)), "Edit") {
		return "", "", false
	}
	style := w32.GetWindowLong(w32.HWND(field), w32.GWL_STYLE)
	if style == 0 || style&(w32.ES_PASSWORD|w32.ES_READONLY) != 0 {
		return "", "", false
	}
	var pins runtime.Pinner
	defer pins.Unpin()
	send := func(msg, w, l uintptr) (int32, bool) {
		var result uintptr
		ok, _, _ := sendEditMessage.Call(uintptr(field), msg, w, l, 2, 80, pin(&pins, &result))
		return int32(result), ok != 0
	}
	if password, ok := send(w32.EM_GETPASSWORDCHAR, 0, 0); !ok || password != 0 {
		return "", "", false
	}
	// The packed EM_GETSEL result overflows past 65535 even on short lines
	// late in a document. Use its full-width output parameters instead.
	position := func() (int32, bool) {
		var a, b int32 = -1, -1
		_, ok := send(w32.EM_GETSEL, pin(&pins, &a), pin(&pins, &b))
		return a, ok && a >= 0 && a == b
	}
	pos, ok := position()
	if !ok {
		return "", "", false
	}
	line, ok := send(w32.EM_LINEFROMCHAR, uintptr(pos), 0)
	if !ok || line < 0 {
		return "", "", false
	}
	start, ok := send(w32.EM_LINEINDEX, uintptr(line), 0)
	offset := int(pos) - int(start)
	// EM_GETLINE takes a WORD capacity, in UTF-16 code units.
	const maxLine = 1<<16 - 1
	if !ok || start < 0 || offset < 0 || offset > maxLine {
		return "", "", false
	}
	buf := make([]uint16, min(offset+64, maxLine))
	buf[0] = uint16(len(buf))
	n, ok := send(w32.EM_GETLINE, uintptr(line), pin(&pins, &buf[0]))
	if !ok || int(n) < offset || int(n) > len(buf) {
		return "", "", false
	}
	if end, ok := position(); !ok || end != pos || !focused() {
		return "", "", false
	}
	return windows.UTF16ToString(buf[max(0, offset-96):offset]), windows.UTF16ToString(buf[offset:n]), true
}
