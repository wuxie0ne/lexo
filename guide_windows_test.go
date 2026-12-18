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
	"github.com/wuxie0ne/english-learner/internal/model"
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
		// ExitProcess can reenter Go via a Windows callback during WebView2
		// teardown. Use the syscall wrapper after fixture defers have run.
		if err := runGuideFixture(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			windows.ExitProcess(1)
		}
		windows.ExitProcess(0)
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
	measured := make(chan struct{}, 1)
	app := application.New(application.Options{
		Name:    "LexoDesktopTest",
		Assets:  application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Windows: application.WindowsOptions{WebviewUserDataPath: filepath.Join(dir, "webview")},
		RawMessageHandler: func(w application.Window, msg string, _ *application.OriginInfo) {
			if strings.HasPrefix(msg, "fixture:") {
				fmt.Println(msg)
			}
			if w.Name() == "guide" && msg == "lexo-long-line-fit" {
				select {
				case measured <- struct{}{}:
				default:
				}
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
	s.guide = floating(app, "guide", 470, guideHeight)
	s.input = floating(app, "input", 680, 58)
	s.insight = floating(app, "insight", 408, 130)
	s.workspace = s.guide
	result := make(chan error, 1)
	ready := guideRuntimeReady(s.guide)
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go func() {
			select {
			case <-ready:
				result <- checkGuide(s, painted, measured)
			case <-time.After(10 * time.Second):
				result <- fmt.Errorf("guide runtime not ready")
			}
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

func checkGuide(s *ShellService, painted, measured <-chan struct{}) error {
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
	if err := checkGuideRows(s, measured); err != nil {
		return err
	}
	s.DismissGuide()
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	editor := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWindowsEditCaret$")
	editor.Env = append(os.Environ(), "LEXO_GUIDE_FIXTURE_DIR=", "LEXO_EDIT_FIXTURE=1", "LEXO_GUIDE_HOST=1")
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
    const list = document.querySelector(".guide-results");
    if (!list || list.children.length < 3 || [...list.children].slice(0,3).some(row =>
        Math.abs(row.getBoundingClientRect().height * 3 - list.getBoundingClientRect().height) > 1 ||
        row.getBoundingClientRect().bottom > window.innerHeight + 1)) return;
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
			if b.Height != guideHeight {
				return fmt.Errorf("unexpected guide height: %v", b)
			}
			fmt.Println("Fixed guide height and three-row viewport verified")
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
			s.guide.ExecJS(`document.querySelector(".guide").dispatchEvent(new MouseEvent("mouseover",{bubbles:true}))`)
			time.Sleep(8500 * time.Millisecond)
			if !s.guide.IsVisible() || !focused() {
				return fmt.Errorf("hover failed to prevent idle dismissal")
			}
			s.guide.ExecJS(`document.querySelector(".guide").dispatchEvent(new MouseEvent("mouseout",{bubbles:true}))`)
			time.Sleep(500 * time.Millisecond)
			if !s.guide.IsVisible() {
				return fmt.Errorf("no grace period on mouse leave")
			}
			for end := time.Now().Add(9 * time.Second); s.guide.IsVisible() && time.Now().Before(end); {
				time.Sleep(100 * time.Millisecond)
			}
			if s.guide.IsVisible() {
				return fmt.Errorf("idle dismissal did not resume")
			}
			fmt.Println("Hover paused idle dismissal and mouse leave restarted countdown")
			s.configure(nil)
			for attempt := 0; attempt < 2; attempt++ {
				s.toggle()
				until := time.Now().Add(2 * time.Second)
				for !s.input.IsFocused() && time.Now().Before(until) {
					time.Sleep(30 * time.Millisecond)
				}
				if !s.input.IsVisible() || !s.input.IsFocused() {
					return fmt.Errorf("input did not focus on open %d", attempt+1)
				}
				s.requestClose()
				until = time.Now().Add(2 * time.Second)
				for (s.input.IsVisible() || !focused()) && time.Now().Before(until) {
					time.Sleep(30 * time.Millisecond)
				}
				if s.input.IsVisible() || !focused() {
					return fmt.Errorf("input close did not restore editor on open %d", attempt+1)
				}
			}
			fmt.Println("Input opened, closed and restored editor focus twice")
			return checkDoubleEnter(s)
		case <-time.After(150 * time.Millisecond):
		}
	}
	return fmt.Errorf("live guide failed: %s, editor focused=%t, guide visible=%t", s.GuideTestStatus(), focused(), s.guide.IsVisible())
}

// Exercise React in the real WebView, without sending keys to another app.
// Builtin English input passes through locally. No model credentials needed.
func checkDoubleEnter(s *ShellService) error {
	if err := s.db.SaveSettings(model.Settings{BuiltinTranslation: true}); err != nil {
		return err
	}
	s.toggle()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		s.input.ExecJS(`(() => {
 const el=document.querySelector('textarea');
 if (!el || !document.hasFocus() || document.activeElement!==el || window.sentPair) return;
 window.sentPair=true;
 Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,'value').set.call(el,'Please confirm.');
 el.dispatchEvent(new Event('input',{bubbles:true}));
 const enter=()=>el.dispatchEvent(new KeyboardEvent('keydown',{key:'Enter',bubbles:true,cancelable:true}));
 setTimeout(()=>{enter();setTimeout(enter,120)},30);
 })()`)
		q := s.CurrentQuery()
		if q.Analyze && q.Text == "Please confirm." && s.insight.IsVisible() && !s.input.IsVisible() {
			lib, err := s.db.Library()
			if err != nil {
				return err
			}
			if len(lib.Records) != 1 || lib.Records[0].Event != q.Session {
				return fmt.Errorf("expected one translation linked to analysis")
			}
			fmt.Println("Double Enter: one translation, input hidden, analysis open")
			return nil
		}
		time.Sleep(80 * time.Millisecond)
	}
	return fmt.Errorf("double Enter did not open analysis: input focused=%t query=%+v", s.input.IsFocused(), s.CurrentQuery())
}

func TestInsightAnchorAcrossResizes(t *testing.T) {
	area := application.Rect{X: -1600, Y: 20, Width: 1600, Height: 900}
	pos := &store.InsightPosition{X: 120, Y: 70}
	for _, height := range []int{130, 560, 220} {
		b := positionedInsight(area, height, pos)
		if b.X != -1480 || b.Y != 90 {
			t.Fatal(b)
		}
	}
	pos.X, pos.Y = 2100, 1100
	b := positionedInsight(area, 560, pos)
	if b.X+b.Width != 0 || b.Y+b.Height != 920 {
		t.Fatal(b)
	}
}

// Feed edits at the active polling interval, including a correction and a
// single long result. Check both native bounds and the WebView viewport.
func checkGuideRows(s *ShellService, measured <-chan struct{}) error {
	before := s.guide.Bounds()
	const sentence = "Could you please check the revised delivery schedule and confirm the meeting time?"
	for _, left := range []string{"co", "con", "conf", "confi", "confim", "confi", "confir", "confirm", ""} {
		h, err := s.db.Hints(left, "", "")
		if err != nil {
			return err
		}
		if len(left) > 3 || left == "" {
			h.Lines = []string{sentence}
		}
		s.state.Lock()
		s.state.sample = &Guide{Hints: h}
		s.state.Unlock()
		s.renderGuide()
		time.Sleep(85 * time.Millisecond)
		if b := s.guide.Bounds(); b != before || !s.guide.IsVisible() {
			return fmt.Errorf("unstable guide at %q: %v -> %v", left, before, b)
		}
	}
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		s.guide.ExecJS(`(() => {
 const list=document.querySelector(".guide-results"), text=list?.querySelector(".example-text");
 if(text && list.children.length===1 && text.scrollWidth>text.clientWidth &&
    Math.abs(list.firstElementChild.getBoundingClientRect().height*3-list.getBoundingClientRect().height)<1 &&
    list.querySelector(".copy-action").getBoundingClientRect().right<=window.innerWidth)
    window.chrome.webview.postMessage("lexo-long-line-fit");
 })()`)
		select {
		case <-measured:
			fmt.Println("Rapid edits and backspace preserved bounds; long sentence fits one row with actions")
			return nil
		case <-time.After(80 * time.Millisecond):
		}
	}
	return fmt.Errorf("long sentence layout did not fit")
}
