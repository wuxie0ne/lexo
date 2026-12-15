package main

import (
	"os"
	"unicode/utf16"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

var user32 = windows.NewLazySystemDLL("user32.dll")

type target struct {
	window, field windows.HWND
	pid           uint32
}

func capture() target {
	w := windows.GetForegroundWindow()
	var pid uint32
	thread, err := windows.GetWindowThreadProcessId(w, &pid)
	if err != nil || thread == 0 || pid == uint32(os.Getpid()) {
		return target{}
	}
	var info windows.GUIThreadInfo
	info.Size = uint32(unsafe.Sizeof(info))
	if windows.GetGUIThreadInfo(thread, &info) != nil || info.Active != w {
		return target{}
	}
	return target{w, info.Focus, pid}
}
func (t target) screen() *application.Screen {
	var r windows.Rect
	if ok, _, _ := user32.NewProc("GetWindowRect").Call(uintptr(t.window), uintptr(unsafe.Pointer(&r))); ok == 0 {
		return nil
	}
	return application.ScreenNearestPhysicalRect(application.Rect{X: int(r.Left), Y: int(r.Top), Width: int(r.Right - r.Left), Height: int(r.Bottom - r.Top)})
}
func (t target) restore() bool {
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(t.window, &pid); err != nil || pid == 0 || pid != t.pid {
		return false
	}
	if ok, _, _ := user32.NewProc("SetForegroundWindow").Call(uintptr(t.window)); ok == 0 {
		return false
	}
	// Activation across UI threads is asynchronous. Let the target process
	// the activation before checking the original window and focused field.
	const wmNull, smtoAbortIfHung = 0, 2
	if ok, _, _ := user32.NewProc("SendMessageTimeoutW").Call(uintptr(t.window), wmNull, 0, 0, smtoAbortIfHung, 200, 0); ok == 0 {
		return false
	}
	return capture() == t
}
func (t target) release() {}
func (t target) insert(text string) bool {
	if t.field == 0 || !t.restore() {
		return false
	}
	// INPUT on Windows amd64: 8-byte header followed by the 32-byte input union.
	type input struct {
		Kind     uint32
		_        uint32
		VK, Scan uint16
		Flags    uint32
		_        [24]byte
	}
	var batch []input
	for _, unit := range utf16.Encode([]rune(text)) {
		batch = append(batch, input{Kind: 1, Scan: unit, Flags: 4}, input{Kind: 1, Scan: unit, Flags: 6})
	}
	for _, key := range []uintptr{0x10, 0x11, 0x12, 0x5b, 0x5c} {
		if state, _, _ := user32.NewProc("GetAsyncKeyState").Call(key); state&0x8000 != 0 {
			return false
		}
	}
	if len(batch) == 0 || capture() != t {
		return false
	}
	n, _, _ := user32.NewProc("SendInput").Call(uintptr(len(batch)), uintptr(unsafe.Pointer(&batch[0])), unsafe.Sizeof(batch[0]))
	return n == uintptr(len(batch))
}
