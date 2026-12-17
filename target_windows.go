package main

import (
	"os"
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
func present(w *application.WebviewWindow) {
	// Keep Wails and WebView2 visibility in sync without activating the guide.
	h := uintptr(w.NativeWindow())
	const exStyle = ^uintptr(19)
	style, _, _ := user32.NewProc("GetWindowLongPtrW").Call(h, exStyle)
	user32.NewProc("SetWindowLongPtrW").Call(h, exStyle, style|0x08000000)
	w.Show()
}

// UI Automation is available without a system permission prompt. Elevated
// applications can still deny access and are reported by readCaret.
func guidePermission() string { return "" }
func requestGuidePermission() {}
