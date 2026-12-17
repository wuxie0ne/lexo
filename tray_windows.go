package main

import (
	"log"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"github.com/wuxie0ne/english-learner/internal/tray"
	"golang.org/x/sys/windows"
)

const (
	trayCallback   = w32.WM_APP + 0x451
	trayRetry      = trayCallback + 1
	trayMenuClosed = trayCallback + 2
)

// The workspace stays alive when hidden and receives TaskbarCreated broadcasts.
// All icon and menu operations run on its window thread.
type desktopTray struct {
	hwnd           w32.HWND
	taskbarCreated uint32
	guid           windows.GUID
	icon           w32.HICON
	actions        []trayAction
	menuOpen       bool
	selected       func()
	activate       func()
	registration   tray.Registration
	retry          *time.Timer
}

func (t *desktopTray) options() application.WindowsOptions {
	t.taskbarCreated = w32.RegisterWindowMessage(w32.MustStringToUTF16Ptr("TaskbarCreated"))
	return application.WindowsOptions{DisableQuitOnLastWindowClosed: true, WndProcInterceptor: t.intercept}
}

func (t *desktopTray) install(s *ShellService, actions []trayAction) {
	s.app.OnShutdown(t.close)
	s.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		application.InvokeAsync(func() {
			if t.hwnd != 0 {
				return
			}
			hwnd := w32.HWND(uintptr(s.workspace.NativeWindow()))
			if hwnd == 0 {
				log.Print("Lexo tray: workspace window unavailable")
				return
			}
			guid, err := windows.GUIDFromString(tray.Identity)
			if err != nil {
				log.Print(err)
				return
			}
			icon, err := w32.CreateSmallHIconFromImage(trayIcon)
			if err != nil || icon == 0 {
				log.Printf("Lexo tray icon: %v", err)
				return
			}
			t.icon, t.guid, t.actions = icon, guid, actions
			t.hwnd = hwnd
			t.activate = s.showWorkspace
			t.ensure()
		})
	})
}

func (t *desktopTray) notify(op tray.Operation, useGUID bool) bool {
	nid := w32.NOTIFYICONDATA{
		HWnd: t.hwnd, UID: 1, HIcon: t.icon, UCallbackMessage: trayCallback,
		UFlags: w32.NIF_ICON | w32.NIF_MESSAGE | w32.NIF_TIP | w32.NIF_SHOWTIP,
	}
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	copy(nid.SzTip[:], windows.StringToUTF16("Lexo"))
	if useGUID {
		nid.UFlags |= w32.NIF_GUID
		nid.GuidItem = t.guid
	}
	switch op {
	case tray.Delete:
		return w32.ShellNotifyIcon(w32.NIM_DELETE, &nid)
	case tray.Modify:
		return w32.ShellNotifyIcon(w32.NIM_MODIFY, &nid)
	}
	if !w32.ShellNotifyIcon(w32.NIM_ADD, &nid) {
		return false
	}
	nid.UVersion = w32.NOTIFYICON_VERSION_4
	w32.ShellNotifyIcon(w32.NIM_SETVERSION, &nid)
	return true
}

func (t *desktopTray) restore() {
	application.InvokeAsync(func() {
		if t.hwnd != 0 {
			t.ensure()
		}
	})
}

func (t *desktopTray) ensure() {
	if t.retry != nil {
		t.retry.Stop()
		t.retry = nil
	}
	if !t.registration.Ensure(t.notify) {
		hwnd := t.hwnd
		t.retry = time.AfterFunc(3*time.Second, func() { w32.PostMessage(hwnd, trayRetry, 0, 0) })
	}
}

func (t *desktopTray) intercept(hwnd uintptr, msg uint32, _ uintptr, lParam uintptr) (uintptr, bool) {
	if t.hwnd == 0 || hwnd != uintptr(t.hwnd) {
		return 0, false
	}
	switch msg {
	case trayCallback:
		switch lParam & 0xffff {
		case w32.WM_LBUTTONUP, w32.WM_USER + 1: // NIN_KEYSELECT
			t.activate()
		case w32.WM_RBUTTONUP, w32.WM_CONTEXTMENU:
			t.openMenu()
		}
		return 0, true
	case trayMenuClosed:
		t.finishMenu()
		return 0, true
	case trayRetry:
		t.ensure()
		return 0, true
	case t.taskbarCreated:
		if msg != 0 {
			t.ensure()
		}
	case w32.WM_DESTROY:
		t.close()
	}
	return 0, false
}

func (t *desktopTray) openMenu() {
	// A single right click can send both WM_RBUTTONUP and WM_CONTEXTMENU.
	// TrackPopupMenu runs its own message loop. Keep duplicate notifications
	// out of it and dispatch the selected action only back in the outer loop.
	if t.menuOpen {
		return
	}
	x, y, ok := w32.GetCursorPos()
	if !ok {
		return
	}
	m := w32.CreatePopupMenu()
	if m == 0 {
		return
	}
	defer w32.DestroyMenu(w32.HMENU(m))
	for i, item := range t.actions {
		if item.run == nil {
			m.Append(w32.MF_SEPARATOR, 0, "")
		} else {
			m.Append(0, uintptr(i+1), item.label)
		}
	}
	t.menuOpen = true
	w32.SetForegroundWindow(t.hwnd)
	id := w32.TrackPopupMenuCommand(w32.HMENU(m), w32.TPM_RIGHTBUTTON, int32(x), int32(y), t.hwnd, nil)
	if id > 0 && id <= uintptr(len(t.actions)) {
		t.selected = t.actions[id-1].run
	}
	if !w32.PostMessage(t.hwnd, trayMenuClosed, 0, 0) {
		t.finishMenu()
	}
}

func (t *desktopTray) finishMenu() {
	action := t.selected
	t.selected = nil
	t.menuOpen = false
	if action != nil {
		go action()
	}
}

func (t *desktopTray) close() {
	if t.retry != nil {
		t.retry.Stop()
		t.retry = nil
	}
	t.registration.Close(t.notify)
	t.hwnd = 0
	if t.icon != 0 {
		w32.DestroyIcon(t.icon)
		t.icon = 0
	}
}
