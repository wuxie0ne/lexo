package main

import (
	"os"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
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

// The guide uses the default HWND-backed WebView2. Keep the controller
// visible inside its parent, and show/hide only that parent. Wails Show
// uses SW_SHOW, which can activate even a WS_EX_NOACTIVATE window.
func hideGuide(w *application.WebviewWindow) {
	w32.ShowWindow(w32.HWND(uintptr(w.NativeWindow())), w32.SW_HIDE)
}

func present(w *application.WebviewWindow) {
	h := uintptr(w.NativeWindow())
	const exStyle = ^uintptr(19)
	style, _, _ := user32.NewProc("GetWindowLongPtrW").Call(h, exStyle)
	const noActivate = 0x08000000
	if style&noActivate == 0 {
		user32.NewProc("SetWindowLongPtrW").Call(h, exStyle, style|noActivate)
		// A WebView created hidden needs one Wails Show to enable rendering.
		editor := capture()
		w32.ShowWindow(w32.HWND(h), w32.SW_SHOWNA)
		w.Show()
		if uintptr(windows.GetForegroundWindow()) == h {
			editor.restore()
		}
		return
	}
	w32.ShowWindow(w32.HWND(h), w32.SW_SHOWNA)
}

// UI Automation is available without a system permission prompt. Elevated
// applications can still deny access and are reported by readCaret.
func guidePermission() string { return "" }
func requestGuidePermission() {}

// WebView2 and IME DLL teardown may callback into Go. Use the syscall
// wrapper after runDesktop has completed its deferred cleanup.
func finishDesktop() { windows.ExitProcess(0) }

func guideOwner() uintptr { return uintptr(windows.GetForegroundWindow()) }
