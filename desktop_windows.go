package main

import (
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

// IVirtualDesktopManager. Use the Wails UI thread's COM apartment.
type desktopVTable struct {
	ole.IUnknownVtbl
	isCurrent, getID, move uintptr
}

// Return whether the window was already on this desktop. A visible input
// left on another desktop must be brought here, not toggled closed.
func followDesktop(window, anchor *application.WebviewWindow) bool {
	hwnd := uintptr(window.NativeWindow())
	if hwnd == 0 {
		return true
	}
	manager, err := ole.CreateInstance(ole.NewGUID("{AA509086-5CA9-4C25-8F95-589D3C07B48A}"), ole.NewGUID("{A5CD92FF-29BE-454C-8D04-D82879FB3F1B}"))
	if err != nil {
		return true
	}
	defer manager.Release()
	vt := (*desktopVTable)(unsafe.Pointer(manager.RawVTable))
	self := uintptr(unsafe.Pointer(manager))
	var current int32
	hr, _, _ := syscall.SyscallN(vt.isCurrent, self, hwnd, uintptr(unsafe.Pointer(&current)))
	if hr == 0 && current != 0 {
		return true
	}
	ref := uintptr(windows.GetForegroundWindow())
	if anchor != nil && anchor.IsVisible() {
		ref = uintptr(anchor.NativeWindow())
	}
	if ref == 0 || ref == hwnd {
		return true
	}
	var id windows.GUID
	hr, _, _ = syscall.SyscallN(vt.getID, self, ref, uintptr(unsafe.Pointer(&id)))
	if hr != 0 || id == (windows.GUID{}) {
		return true
	}
	hr, _, _ = syscall.SyscallN(vt.move, self, hwnd, uintptr(unsafe.Pointer(&id)))
	return hr != 0
}
