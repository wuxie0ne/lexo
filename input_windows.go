package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"
)

const inputHostHeight = 400

var (
	createRectRgn = windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateRectRgn")
	setWindowRgn  = user32.NewProc("SetWindowRgn")
)

// Resizing a focused WebView2 can send the next IME composition to (0,0).
// Keep the host stable from before Show, clipping both paint and hit testing
// to the editor and its current results. See WebView2Feedback#5675.
func fitInput(w *application.WebviewWindow, bounds application.Rect, available int) {
	host := bounds
	host.Height = available
	if !w.IsVisible() && w.Bounds() != host {
		w.SetBounds(host)
	}
	hwnd := w32.HWND(uintptr(w.NativeWindow()))
	if !clipInput(hwnd, bounds.Height) {
		// A failed region must not leave an invisible surface intercepting clicks.
		setWindowRgn.Call(uintptr(hwnd), 0, 1)
		w.SetBounds(bounds)
	}
}

func clipInput(hwnd w32.HWND, height int) bool {
	r := w32.GetWindowRect(hwnd)
	dpi := int(w32.GetDpiForWindow(hwnd))
	if dpi == 0 || r.Right <= r.Left || r.Bottom <= r.Top {
		return false
	}
	h := min(int(r.Bottom-r.Top), (height*dpi+95)/96)
	region, _, _ := createRectRgn.Call(0, 0, uintptr(r.Right-r.Left), uintptr(h))
	if region == 0 {
		return false
	}
	// The system owns the region only on success.
	if ok, _, _ := setWindowRgn.Call(uintptr(hwnd), region, 1); ok == 0 {
		w32.DeleteObject(w32.HGDIOBJ(region))
		return false
	}
	return true
}
