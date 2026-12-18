package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"github.com/wuxie0ne/english-learner/internal/store"
	"golang.org/x/sys/windows"
)

// Windows 11 can deny SetForegroundWindow to the background CI agent.
// On a disposable GitHub desktop, click only our own verified test field.
func clickFixture(parent, field w32.HWND) {
	w32.SetWindowPos(parent, w32.HWND_TOPMOST, 0, 0, 0, 0, w32.SWP_NOMOVE|w32.SWP_NOSIZE|w32.SWP_SHOWWINDOW)
	x, y := w32.ClientToScreen(field, 15, 12)
	if !w32.SetCursorPos(x, y) {
		fmt.Println("CI cursor unavailable")
		return
	}
	atX, atY, ok := w32.GetCursorPos()
	if !ok || x != atX || y != atY {
		return
	}
	point := uintptr(uint32(x)) | uintptr(uint32(y))<<32
	win, _, _ := user32.NewProc("WindowFromPoint").Call(point)
	if w32.HWND(win) != field {
		fmt.Println("CI test field is obscured by class", w32.GetClassName(w32.HWND(win)), "foreground", w32.GetClassName(w32.HWND(windows.GetForegroundWindow())), "point", x, y)
		return
	}
	type mouseInput struct {
		kind  uint32
		mouse w32.MOUSEINPUT
	}
	events := [2]mouseInput{{mouse: w32.MOUSEINPUT{DwFlags: w32.MOUSEEVENTF_LEFTDOWN}}, {mouse: w32.MOUSEINPUT{DwFlags: w32.MOUSEEVENTF_LEFTUP}}}
	n, _, _ := user32.NewProc("SendInput").Call(2, uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(events[0]))
	fmt.Println("CI test field mouse events", n)
}

// Requires an interactive Windows desktop. Exercise the actual cross-process
// UI Automation provider with a known selection, without typing into user apps.
func TestWindowsEditCaret(t *testing.T) {
	if os.Getenv("LEXO_EDIT_FIXTURE") == "1" {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		str := w32.MustStringToUTF16Ptr
		instance := w32.GetModuleHandle("")
		// STATIC performs transparent hit testing. Use a normal top-level
		// window so the child can be clicked on Windows 11.
		wc := w32.WNDCLASSEX{ClassName: str("LexoEditFixture"), Instance: instance, WndProc: user32.NewProc("DefWindowProcW").Addr()}
		wc.Size = uint32(unsafe.Sizeof(wc))
		if w32.RegisterClassEx(&wc) == 0 {
			t.Fatal("register fixture window")
		}
		parent := w32.CreateWindowEx(0, wc.ClassName, str("Lexo test"), w32.WS_OVERLAPPEDWINDOW, 240, 210, 380, 150, 0, 0, instance, nil)
		if parent == 0 {
			t.Fatal("fixture window")
		}
		defer w32.DestroyWindow(parent)
		prefix := os.Getenv("LEXO_EDIT_PREFIX")
		caret := uintptr(len(prefix) + 12)
		field := w32.CreateWindowEx(0, str("EDIT"), str(prefix+"please confim date"), w32.WS_CHILD|w32.WS_VISIBLE, 10, 10, 330, 36, parent, 0, instance, nil)
		if field == 0 {
			t.Fatal("fixture field")
		}
		w32.ShowWindow(parent, w32.SW_SHOWNORMAL)
		var m w32.MSG
		// Hosted Windows may still be foregrounding the runner console at startup.
		for attempt := 0; attempt < 20; attempt++ {
			if (attempt == 2 || attempt == 12) && os.Getenv("GITHUB_ACTIONS") == "true" {
				clickFixture(parent, field)
			}
			w32.SetForegroundWindow(parent)
			w32.SetFocus(field)
			w32.SendMessage(field, w32.EM_SETSEL, caret, caret)
			for w32.PeekMessage(&m, 0, 0, 0, w32.PM_REMOVE) {
				w32.TranslateMessage(&m)
				w32.DispatchMessage(&m)
			}
			if windows.GetForegroundWindow() == windows.HWND(parent) && w32.GetFocus() == field {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		w32.SendMessage(field, w32.EM_SETSEL, caret, caret)
		fmt.Println("fixture foreground", windows.GetForegroundWindow() == windows.HWND(parent), "field focus", w32.GetFocus() == field)
		// The guide test calls toggle directly, without the foreground
		// permission Windows normally gives a registered hotkey handler.
		// Grant it only to the test host that launched this editor.
		if os.Getenv("LEXO_GUIDE_HOST") == "1" && windows.GetForegroundWindow() == windows.HWND(parent) {
			user32.NewProc("AllowSetForegroundWindow").Call(uintptr(os.Getppid()))
		}
		for w32.GetMessage(&m, 0, 0, 0) > 0 {
			w32.TranslateMessage(&m)
			w32.DispatchMessage(&m)
		}
		return
	}
	if os.Getenv("LEXO_TEST_DESKTOP") != "1" {
		t.Skip("set LEXO_TEST_DESKTOP=1 on Windows")
	}
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsEditCaret$")
	prefix := strings.Repeat("word ", 40)
	child.Env = append(os.Environ(), "LEXO_EDIT_FIXTURE=1", "LEXO_EDIT_PREFIX="+prefix)
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); child.Wait() }()
	reason := "editor did not get foreground focus"
	for ctx.Err() == nil {
		time.Sleep(100 * time.Millisecond)
		var foreground uint32
		windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), &foreground)
		if foreground != uint32(child.Process.Pid) {
			continue
		}
		left, right, status := readCaret(func(app string) bool { return strings.EqualFold(app, filepath.Base(os.Args[0])) })
		reason = status + " (unexpected caret context)"
		want := prefix + "please confi"
		if left != want[len(want)-96:] || right != "m date" {
			continue
		}
		t.Log("Caret confirmed using", status)
		hints, err := db.Hints(left, right, "")
		if err != nil || len(hints.Words) == 0 || hints.Words[0].Text != "confirm" {
			t.Fatal("no confirm hint", err)
		}
		return
	}
	t.Fatal("no usable caret in test editor", reason)
}
