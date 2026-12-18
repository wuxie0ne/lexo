package main

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// Exercise the actual HWND region as recent inputs and dictionary hints appear
// and disappear. IME positioning itself needs a Windows desktop with a Pinyin IME.
func TestInputClipPreservesHost(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h := w32.CreateWindowEx(0, w32.MustStringToUTF16Ptr("STATIC"), nil, w32.WS_POPUP,
		100, 100, 900, 700, 0, 0, w32.GetModuleHandle(""), nil)
	if h == 0 {
		t.Fatal("create input host")
	}
	defer w32.DestroyWindow(h)
	before := *w32.GetWindowRect(h)
	getBox := user32.NewProc("GetWindowRgnBox")
	for _, height := range []int{58, 300, 58, 95, 58} {
		if !clipInput(h, height) || *w32.GetWindowRect(h) != before {
			t.Fatalf("host changed at height %d", height)
		}
		var box w32.RECT
		ok, _, _ := getBox.Call(uintptr(h), uintptr(unsafe.Pointer(&box)))
		want := min(700, (height*int(w32.GetDpiForWindow(h))+95)/96)
		if ok == 0 || box.Top != 0 || box.Left != 0 || box.Right != 900 || int(box.Bottom) != want {
			t.Fatalf("unexpected visible area at height %d: %+v", height, box)
		}
	}
}
