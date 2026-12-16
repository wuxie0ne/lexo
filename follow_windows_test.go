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

	"github.com/wailsapp/wails/v3/pkg/w32"
	"github.com/wuxie0ne/english-learner/internal/store"
	"golang.org/x/sys/windows"
)

// Requires an interactive Windows desktop. Exercise the actual cross-process
// UI Automation provider with a known selection, without typing into user apps.
func TestWindowsEditCaret(t *testing.T) {
	if os.Getenv("LEXO_EDIT_FIXTURE") == "1" {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		str := w32.MustStringToUTF16Ptr
		instance := w32.GetModuleHandle("")
		parent := w32.CreateWindowEx(0, str("STATIC"), str("Lexo test"), w32.WS_OVERLAPPEDWINDOW|w32.WS_VISIBLE, 40, 40, 380, 150, 0, 0, instance, nil)
		if parent == 0 {
			t.Fatal("fixture window")
		}
		defer w32.DestroyWindow(parent)
		field := w32.CreateWindowEx(0, str("EDIT"), str("please confim date"), w32.WS_CHILD|w32.WS_VISIBLE, 10, 10, 330, 36, parent, 0, instance, nil)
		if field == 0 {
			t.Fatal("fixture field")
		}
		w32.ShowWindow(parent, w32.SW_SHOWNORMAL)
		var m w32.MSG
		// Hosted Windows may still be foregrounding the runner console at startup.
		for attempt := 0; attempt < 20; attempt++ {
			w32.SetForegroundWindow(parent)
			w32.SetFocus(field)
			w32.SendMessage(field, w32.EM_SETSEL, 12, 12)
			for w32.PeekMessage(&m, 0, 0, 0, w32.PM_REMOVE) {
				w32.TranslateMessage(&m)
				w32.DispatchMessage(&m)
			}
			if windows.GetForegroundWindow() == windows.HWND(parent) && w32.GetFocus() == field {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		fmt.Println("fixture foreground", windows.GetForegroundWindow() == windows.HWND(parent), "field focus", w32.GetFocus() == field)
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
	child.Env = append(os.Environ(), "LEXO_EDIT_FIXTURE=1")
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
		if left != "please confi" || right != "m date" {
			continue
		}
		t.Log("UI Automation caret confirmed using", status)
		hints, err := db.Hints(left, right, "")
		if err != nil || len(hints.Words) == 0 || hints.Words[0].Text != "confirm" {
			t.Fatal("no confirm hint", err)
		}
		return
	}
	t.Fatal("no usable caret in test editor", reason)
}
