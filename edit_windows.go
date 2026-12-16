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
// Never request a whole document or read another process's memory.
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
	pos, ok := send(w32.EM_GETSEL, 0, 0)
	if !ok || pos == -1 || uint16(pos) != uint16(pos>>16) {
		return "", "", false
	}
	line, ok := send(w32.EM_LINEFROMCHAR, uintptr(uint16(pos)), 0)
	if !ok || line < 0 {
		return "", "", false
	}
	start, ok := send(w32.EM_LINEINDEX, uintptr(line), 0)
	offset := int32(uint16(pos)) - start
	if !ok || start < 0 || offset < 0 || offset > 96 {
		return "", "", false
	}
	var buf [160]uint16
	buf[0] = uint16(offset + 64)
	n, ok := send(w32.EM_GETLINE, uintptr(line), pin(&pins, &buf[0]))
	if !ok || n < offset || n > offset+64 {
		return "", "", false
	}
	if end, ok := send(w32.EM_GETSEL, 0, 0); !ok || end != pos || !focused() {
		return "", "", false
	}
	return windows.UTF16ToString(buf[:offset]), windows.UTF16ToString(buf[offset:n]), true
}
