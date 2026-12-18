package main

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/w32"
	"github.com/wuxie0ne/english-learner/internal/store"
	"golang.org/x/sys/windows"
)

// Wails needs the initial OS thread. Run the WebView exercise in its own
// process so the parent can enforce a timeout even if the GUI loop stalls.
func TestMain(m *testing.M) {
	if os.Getenv("GITHUB_ACTIONS") == "true" && os.Getenv("LEXO_ISOLATE_DESKTOP") == "1" {
		if err := runIsolatedDesktop(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if dir := os.Getenv("LEXO_GUIDE_FIXTURE_DIR"); dir != "" {
		if err := runGuideFixture(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func TestWindowsGuide(t *testing.T) {
	if os.Getenv("LEXO_TEST_DESKTOP") != "1" {
		t.Skip("requires a Windows desktop")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsGuide$")
	cmd.Env = append(os.Environ(), "LEXO_GUIDE_FIXTURE_DIR="+t.TempDir())
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	// WebView2 child processes release their profile just after the host exits.
	defer time.Sleep(time.Second)
	if err := cmd.Run(); err != nil {
		t.Fatal("guide process", err, ctx.Err())
	}
}

func runGuideFixture(dir string) error {
	db, err := store.Open(dir)
	if err != nil {
		return err
	}
	defer db.Close()
	// go test compiles this package under its import path, while go build
	// uses "main". Wails looks up named services by reflect.Type.PkgPath.
	assets := fstest.MapFS{}
	pkg := reflect.TypeOf(ShellService{}).PkgPath()
	if err := fs.WalkDir(frontend, "dist", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		b, err := frontend.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, ".js") {
			b = bytes.ReplaceAll(b, []byte("main.ShellService."), []byte(pkg+".ShellService."))
		}
		assets[path] = &fstest.MapFile{Data: b}
		return nil
	}); err != nil {
		return err
	}
	painted := make(chan struct{}, 1)
	app := application.New(application.Options{
		Name:    "LexoDesktopTest",
		Assets:  application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Windows: application.WindowsOptions{WebviewUserDataPath: filepath.Join(dir, "webview")},
		RawMessageHandler: func(w application.Window, msg string, _ *application.OriginInfo) {
			if strings.HasPrefix(msg, "fixture:") {
				fmt.Println(msg)
			}
			if w.Name() == "guide" && msg == "lexo-confirm-visible" {
				select {
				case painted <- struct{}{}:
				default:
				}
			}
		},
	})
	s := &ShellService{app: app, db: db}
	app.RegisterService(application.NewService(s))
	s.guide = floating(app, "guide", 470, 230)
	s.workspace = s.guide
	result := make(chan error, 1)
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go func() {
			result <- checkGuide(s, painted)
			app.Quit()
		}()
	})
	if err := app.Run(); err != nil {
		return err
	}
	select {
	case err := <-result:
		return err
	default:
		return fmt.Errorf("guide closed before verification")
	}
}

func checkGuide(s *ShellService, painted <-chan struct{}) error {
	if err := s.TestGuide(); err != nil {
		return err
	}
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(s.GuideTestStatus(), "已渲染") {
		s.guide.ExecJS(`if (!window.lexoTestLoaded) {window.lexoTestLoaded = true; window.chrome.webview.postMessage("fixture: "+location.search+" "+document.readyState);}`)
		if time.Now().After(deadline) {
			return fmt.Errorf("preview failed: %s", s.GuideTestStatus())
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Println("WebView2: dictionary preview rendered")
	s.DismissGuide()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	editor := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsEditCaret$")
	editor.Env = append(os.Environ(), "LEXO_GUIDE_FIXTURE_DIR=", "LEXO_EDIT_FIXTURE=1")
	editor.Stdout, editor.Stderr = os.Stdout, os.Stderr
	if err := editor.Start(); err != nil {
		return err
	}
	defer func() { cancel(); editor.Wait() }()
	focused := func() bool {
		var pid uint32
		windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), &pid)
		return pid == uint32(editor.Process.Pid)
	}
	s.state.Lock()
	allow := func(name string) bool { return strings.EqualFold(name, filepath.Base(os.Args[0])) && focused() }
	s.state.allow = allow
	s.state.Unlock()
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() { defer close(stopped); s.follow(done) }()
	defer func() { close(done); <-stopped }()
	for ctx.Err() == nil {
		if s.guide.IsVisible() && s.CurrentGuide().Hints.Left == "please confi" {
			s.guide.ExecJS(`(() => {
    const word = document.querySelector(".guide .hint button");
    if (word?.textContent === "confirm" && word.querySelector(".repair")?.textContent === "r" &&
        word.getBoundingClientRect().width > 0 && document.visibilityState === "visible")
      window.chrome.webview.postMessage("lexo-confirm-visible");
   })()`)
		}
		select {
		case <-painted:
			// Sampling once can miss an activation loop: the guide steals
			// focus, hides on the next poll, and immediately reappears.
			checkStable := func() error {
				for until := time.Now().Add(1500 * time.Millisecond); time.Now().Before(until); {
					if !focused() || !s.guide.IsVisible() {
						return fmt.Errorf("guide flickered or stole focus from editor")
					}
					time.Sleep(30 * time.Millisecond)
				}
				return nil
			}
			if err := checkStable(); err != nil {
				return err
			}
			screen, err := s.guide.GetScreen()
			if err != nil || screen == nil {
				return fmt.Errorf("guide screen unavailable: %v", err)
			}
			a, b := screen.WorkArea, s.guide.Bounds()
			left, bottom := b.X-a.X, a.Y+a.Height-b.Y-b.Height
			if left < 0 || left > 16 || bottom < 0 || bottom > 28 {
				return fmt.Errorf("expected lower-left guide, got %v in %v", b, a)
			}
			if !w32.IsWindowVisible(w32.HWND(uintptr(s.guide.NativeWindow()))) {
				return fmt.Errorf("guide HWND hidden")
			}
			if !strings.Contains(s.GuideTestStatus(), "外部输入联想已渲染") {
				return fmt.Errorf("live frame not acknowledged: %s", s.GuideTestStatus())
			}
			fmt.Println("Native EDIT -> UI Automation -> confirm + missing r rendered; editor retains focus")
			s.configure(nil)
			if s.guide.IsVisible() {
				return fmt.Errorf("pause left the guide visible")
			}
			s.configure(allow)
			for !s.guide.IsVisible() && ctx.Err() == nil {
				time.Sleep(50 * time.Millisecond)
			}
			if !s.guide.IsVisible() || s.CurrentGuide().Hints.Left != "please confi" || !focused() {
				return fmt.Errorf("resume failed on unchanged input: %s", s.GuideTestStatus())
			}
			if err := checkStable(); err != nil {
				return err
			}
			fmt.Println("Pause and immediate resume restored suggestions without another keystroke")
			return nil
		case <-time.After(150 * time.Millisecond):
		}
	}
	return fmt.Errorf("live guide failed: %s, editor focused=%t, guide visible=%t", s.GuideTestStatus(), focused(), s.guide.IsVisible())
}
