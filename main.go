//go:build windows || darwin

package main

import (
	"context"
	"embed"
	"errors"
	"github.com/wuxie0ne/english-learner/internal/assist"
	"github.com/wuxie0ne/english-learner/internal/offline"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wuxie0ne/english-learner/internal/instance"
	"github.com/wuxie0ne/english-learner/internal/model"
	"github.com/wuxie0ne/english-learner/internal/speech"
	"github.com/wuxie0ne/english-learner/internal/store"
)

//go:embed all:dist
var frontend embed.FS

//go:embed assets/tray.png
var trayIcon []byte

type trayAction struct {
	label string
	run   func()
}

func main() {
	runDesktop()
	finishDesktop()
}

func runDesktop() {
	guard := instance.Acquire()
	if guard == nil {
		return
	}
	defer guard.Close()

	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	db, err := store.Open(dir)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	var tray desktopTray
	app := application.New(application.Options{Name: "Lexo", Icon: trayIcon, Assets: application.AssetOptions{Handler: application.AssetFileServerFS(frontend)}, Windows: tray.options()})
	shell := &ShellService{db: db, app: app, local: offline.New(filepath.Join(dir, "Lexo", "offline-v1"))}
	// macOS can terminate through AppKit without returning from app.Run.
	shutdown := sync.OnceFunc(func() {
		shell.player.Close()
		shell.local.Close()
	})
	app.OnShutdown(shutdown)
	defer shutdown()
	app.RegisterService(application.NewService(shell))
	shell.workspace = app.Window.NewWithOptions(application.WebviewWindowOptions{Name: "workspace", BackgroundType: application.BackgroundTypeTranslucent, Windows: application.WindowsWindow{BackdropType: application.Acrylic}, Mac: application.MacWindow{Backdrop: application.MacBackdropTranslucent}, Title: "Lexo", URL: "/?window=workspace", Width: 980, Height: 680, MinWidth: 640, MinHeight: 480})
	shell.insightPos, err = db.InsightPosition()
	if err != nil {
		log.Print("Loading insight position: ", err)
	}
	shell.guide = floating(app, "guide", 470, guideHeight)
	guideReady := guideRuntimeReady(shell.guide)
	done := make(chan struct{})
	defer close(done)
	shell.input = floating(app, "input", 680, 58)
	shell.insight = floating(app, "insight", 408, 130)
	for _, w := range []*application.WebviewWindow{shell.workspace, shell.input, shell.insight, shell.guide} {
		w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			e.Cancel()
			if w == shell.guide {
				shell.DismissGuide()
			} else if w == shell.input {
				shell.requestClose()
			} else if w == shell.insight {
				shell.HideInsight()
			} else {
				w.Hide()
			}
		})
	}
	// Inspect briefly transfers focus back to Input. Wait for native activation
	// to settle before dismissing either member of the popup pair.
	for _, w := range []*application.WebviewWindow{shell.input, shell.insight} {
		w.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) {
			time.AfterFunc(100*time.Millisecond, func() {
				application.InvokeSync(func() {
					if shell.input.IsFocused() {
						return
					}
					if shell.input.IsVisible() {
						shell.requestClose()
					}
					shell.dismissInsight()
				})
			})
		})
	}
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		guard.Listen(func() { tray.restore(); shell.showWorkspace() })
		cfg, _ := shell.Settings()
		shell.state.Lock()
		shell.state.allow, _ = cfg.FollowRule()
		shell.state.Unlock()
		shell.ensureGuidePermission()
		go func() {
			select {
			case <-guideReady:
				shell.follow(done)
			case <-done:
			}
		}()
		if shell.bind(cfg.Hotkey) != nil {
			shell.workspace.DispatchWailsEvent(&application.CustomEvent{Name: "hotkey:error"})
		}
	})
	tray.install(shell, []trayAction{
		{"Input", shell.toggle},
		{"Workspace", shell.showWorkspace},
		{"暂停输入联想", func() { shell.configure(nil) }},
		{"恢复输入联想", func() {
			if cfg, err := shell.Settings(); err == nil {
				rule, _ := cfg.FollowRule()
				shell.configure(rule)
			}
		}},
		{},
		{"退出 Lexo", app.Quit},
	})
	if err := app.Run(); err != nil {
		log.Print(err)
	}
}

func (s *ShellService) showWorkspace() {
	application.InvokeAsync(func() {
		followDesktop(s.workspace, nil)
		s.workspace.Show()
		s.workspace.UnMinimise()
		s.workspace.Focus()
	})
}

// ApplicationStarted can precede WebView2's initial window positioning.
// Wait for the guide runtime before placing the first suggestion.
func guideRuntimeReady(w *application.WebviewWindow) <-chan struct{} {
	ready := make(chan struct{})
	signal := sync.OnceFunc(func() { close(ready) })
	w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { signal() })
	return ready
}

func floating(app *application.App, name string, width, height int) *application.WebviewWindow {
	opts := application.WebviewWindowOptions{
		Name: name, Title: "Lexo · " + name, URL: "/?window=" + name,
		Width: width, Height: height, Hidden: true,
		Frameless: true, AlwaysOnTop: true, DisableResize: true,
		Windows: application.WindowsWindow{HiddenOnTaskbar: true},
	}
	opts.CloseButtonState = application.ButtonHidden
	opts.MinimiseButtonState = application.ButtonHidden
	opts.MaximiseButtonState = application.ButtonHidden
	opts.BackgroundType = application.BackgroundTypeTranslucent
	opts.Windows.BackdropType = application.Acrylic
	opts.Mac.Backdrop = application.MacBackdropTranslucent
	if name == "guide" {
		opts.Mac.CollectionBehavior = application.MacWindowCollectionBehaviorCanJoinAllSpaces | application.MacWindowCollectionBehaviorFullScreenAuxiliary
	}
	if name == "insight" || name == "guide" {
		opts.Mac.WindowClass = application.MacWindowClassPanel
		opts.Mac.PanelPreferences.NonActivating = true
	}
	return app.Window.NewWithOptions(opts)
}

func (s *ShellService) SentenceSuggestions(text string) ([]string, error) {
	return s.db.SentenceSuggestions(text)
}

func (s *ShellService) OpenInput() { s.toggle() }
func (s *ShellService) QuitApp()   { s.app.Quit() }
func (s *ShellService) Shortcut() string {
	var key string
	application.InvokeSync(func() { key = s.hotkey })
	return key
}

func (s *ShellService) Voices() []string { return speech.Voices(s.app.Context()) }
func (s *ShellService) Speak(text string, repeat bool) error {
	cfg, err := s.Settings()
	if err != nil {
		return err
	}
	return s.readAloud(cfg, text, repeat)
}
func (s *ShellService) PreviewVoice(cfg model.Settings) error {
	return s.readAloud(cfg, "Good morning. Let's practice English together.", false)
}
func (s *ShellService) readAloud(cfg model.Settings, text string, repeat bool) error {
	if cfg.TTSProvider == "builtin" {
		return s.player.PlayManaged(text, cfg.Rate, s.local.Speak)
	}
	if cfg.TTSProvider == "kokoro" {
		return s.player.PlayLocalVoice(text, cfg.Rate)
	}
	if cfg.TTSProvider == "azure" {
		return s.player.PlayAzure(cfg.SpeechKey, cfg.AzureRegion, cfg.SpeechVoice, text, cfg.Rate)
	}
	if cfg.TTSProvider == "mimo" {
		return s.player.PlayMiMo(speech.MiMo{Key: cfg.TTSKey, Voice: cfg.TTSVoice, Style: cfg.TTSStyle}, text, repeat)
	}
	return s.player.Play(text, cfg.Voice, cfg.Rate, repeat)
}
func (s *ShellService) StopSpeech() { s.player.Stop() }

type ShellService struct {
	local                            *offline.Service
	player                           speech.Player
	app                              *application.App
	state                            guideState
	guide, workspace, input, insight *application.WebviewWindow
	db                               *store.Store
	mu                               sync.Mutex
	current                          Query
	hotkey                           string
	original                         target
	screen                           *application.Screen
	inputHeight                      int
	insightPos                       *store.InsightPosition
}

func (s *ShellService) requestClose() {
	s.input.DispatchWailsEvent(&application.CustomEvent{Name: "input:close"})
}

func (s *ShellService) ResizeInput(height int) {
	application.InvokeSync(func() {
		s.inputHeight = max(58, height)
		s.placeInput()
	})
}

// Measure history while hidden and use that size before WebView2 gains focus.
// Never reserve a blank native surface below the actual input.
func (s *ShellService) placeInput() {
	screen := s.screen
	if screen == nil {
		screen = s.app.Screen.GetPrimary()
	}
	if screen == nil {
		return
	}
	a := screen.WorkArea
	w := min(680, a.Width)
	top := min(a.Height*2/3, max(0, a.Height-400))
	bounds := application.Rect{X: a.X + (a.Width-w)/2, Y: a.Y + top, Width: w, Height: min(max(58, s.inputHeight), a.Height-top)}
	if s.input.Bounds() != bounds {
		s.input.SetBounds(bounds)
	}
}
func (s *ShellService) Recent(session string) ([]string, error) {
	s.db.StartSession(session)
	return s.db.Recent()
}
func (s *ShellService) Analyze(ctx context.Context, q model.Study) (model.Analysis, error) {
	cfg, err := s.db.Settings()
	if err != nil {
		return model.Analysis{}, err
	}
	return s.db.Analyze(ctx, q, cfg.Analyze)
}
func (s *ShellService) Library() (store.Library, error)       { return s.db.Library() }
func (s *ShellService) Learn(kind, term, status string) error { return s.db.Learn(kind, term, status) }
func (s *ShellService) DeleteRecord(event string) error       { return s.db.Delete(event) }
func (s *ShellService) SaveDraft(session, text string) error {
	return s.db.SaveInput(session, text, "")
}
func (s *ShellService) HideInput() {
	application.InvokeSync(func() {
		// A click outside must keep focus where the user put it.
		// Hiding the active input can activate Insight or Workspace. Return
		// focus while Lexo still owns it, before hiding either window.
		if s.input.IsFocused() {
			s.original.restore()
		}
		s.dismissInsight()
		s.input.Hide()
		s.rememberGuideOwner()
		// A click on the result (e.g. Copy) transfers focus within Lexo.
		// Keep the editor until the unpinned result is dismissed.
		if s.insight.IsFocused() && !s.CurrentQuery().Pinned {
			return
		}
		s.original.release()
		s.original = target{}
	})
}

func (s *ShellService) toggle() {
	application.InvokeSync(func() {
		if followDesktop(s.input, nil) && s.input.IsVisible() {
			s.requestClose()
			return
		}
		s.original.release()
		s.original = capture()

		screen := s.original.screen()
		if screen == nil {
			screen, _ = s.workspace.GetScreen()
		}
		s.screen = screen
		s.placeInput()
		s.input.Show()
		s.input.Focus()
		s.dismissInsight()
		s.input.DispatchWailsEvent(&application.CustomEvent{Name: "input:focus"})
	})
}

func (s *ShellService) bind(key string) error {
	return application.InvokeSyncWithError(func() error {
		// Wails canonicalizes modifier order and native aliases (Ctrl and CmdOrCtrl on Windows).
		if s.hotkey != "" && s.app.GlobalShortcut.IsRegistered(key) {
			return nil
		}
		if err := s.app.GlobalShortcut.Register(key, s.toggle); err != nil {
			return errors.New("快捷键无效或被占用")
		}
		if s.hotkey != "" {
			if err := s.app.GlobalShortcut.Unregister(s.hotkey); err != nil {
				s.app.GlobalShortcut.Unregister(key)
				return err
			}
		}
		s.hotkey = key
		return nil
	})
}

// Native placement and visibility changes are serialized on the UI thread.
func (s *ShellService) dismissInsight() {
	if s.insight.IsVisible() && !s.insight.IsFocused() && !s.CurrentQuery().Pinned {
		s.closeInsight()
	}
}
func (s *ShellService) closeInsight() {
	if !s.input.IsVisible() {
		if s.insight.IsFocused() && !s.CurrentQuery().Pinned {
			s.original.restore()
		}
		s.original.release()
		s.original = target{}
	}
	s.mu.Lock()
	s.current = Query{}
	s.mu.Unlock()
	s.player.Stop()
	s.insight.Hide()
	s.insight.DispatchWailsEvent(&application.CustomEvent{Name: "insight:closed"})
}
func (s *ShellService) HideInsight() { application.InvokeSync(s.closeInsight) }
func (s *ShellService) PinInsight(id string, pinned bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" || s.current.ID != id {
		return false
	}
	s.current.Pinned = pinned
	return true
}

type Query struct {
	Sentence string `json:"sentence,omitempty"`
	Analyze  bool   `json:"analyze"`
	Pinned   bool   `json:"pinned"`
	Session  string `json:"session"`
	ID       string `json:"id"`
	Text     string `json:"text"`
	Lookup   bool   `json:"lookup"`
}

func insightRect(area application.Rect, height int) application.Rect {
	w, h := min(408, area.Width-24), min(max(104, height), min(576, area.Height-32))
	return application.Rect{X: area.X + area.Width - w - 16, Y: area.Y + area.Height - h - 16, Width: w, Height: h}
}

// Only a completed drag changes the saved anchor. Content resizes and
// monitor changes must never overwrite the user's preferred position.
func (s *ShellService) SaveInsightPosition(x, y int) error {
	var pos *store.InsightPosition
	application.InvokeSync(func() {
		if !s.insight.IsVisible() {
			return
		}
		s.insight.SetPosition(x, y)
		screen, err := s.insight.GetScreen()
		if err != nil || screen == nil {
			return
		}
		b := s.insight.Bounds()
		pos = &store.InsightPosition{Screen: screen.ID, X: b.X - screen.WorkArea.X, Y: b.Y - screen.WorkArea.Y}
		s.insightPos = pos
		s.insight.SetBounds(positionedInsight(screen.WorkArea, b.Height, pos))
	})
	if pos == nil {
		return errors.New("无法获取窗口所在屏幕")
	}
	return s.db.SaveInsightPosition(*pos)
}

func positionedInsight(area application.Rect, height int, pos *store.InsightPosition) application.Rect {
	r := insightRect(area, height)
	if pos != nil {
		r.X = area.X + max(0, min(pos.X, area.Width-r.Width))
		r.Y = area.Y + max(0, min(pos.Y, area.Height-r.Height))
	}
	return r
}

func (s *ShellService) Inspect(q Query) {
	if q.Analyze && q.Session == "" {
		q.Session = s.db.SentenceEvent(q.Text)
	}
	application.InvokeSync(func() {
		s.mu.Lock()
		q.Pinned = s.current.Pinned
		s.current = q
		s.mu.Unlock()
		followDesktop(s.insight, s.input)
		screen, _ := s.input.GetScreen()
		if s.insightPos != nil {
			for _, candidate := range s.app.Screen.GetAll() {
				if candidate.ID == s.insightPos.Screen {
					screen = candidate
					break
				}
			}
		}
		if screen != nil {
			rect := positionedInsight(screen.WorkArea, 130, s.insightPos)
			if s.insightPos == nil && s.guide.IsVisible() {
				rect.Y = screen.WorkArea.Y + 20
			}
			s.insight.SetBounds(rect)
		}
		s.insight.Show()
		s.insight.DispatchWailsEvent(&application.CustomEvent{Name: "insight:query"})
		if s.input.IsVisible() && s.insight.IsFocused() {
			s.input.Focus()
		}
	})
}

func (s *ShellService) ResizeInsight(id string, height int) {
	application.InvokeSync(func() {
		if id == "" || s.CurrentQuery().ID != id || !s.insight.IsVisible() {
			return
		}
		screen, err := s.insight.GetScreen()
		if err != nil || screen == nil {
			return
		}
		area := screen.WorkArea
		old := s.insight.Bounds()
		next := positionedInsight(area, height, s.insightPos)
		// Preserve a dragged title bar when a late analysis changes the height.
		dx, dy := old.X-next.X, old.Y+old.Height-next.Y-next.Height
		if s.insightPos == nil && (dx < -2 || dx > 2 || dy < -2 || dy > 2) {
			next.X = max(area.X, min(old.X, area.X+area.Width-next.Width))
			next.Y = max(area.Y, min(old.Y, area.Y+area.Height-next.Height))
		}
		if old != next {
			s.insight.SetBounds(next)
		}
	})
}
func (s *ShellService) CurrentQuery() Query { s.mu.Lock(); defer s.mu.Unlock(); return s.current }
func (s *ShellService) Settings() (model.Settings, error) {
	cfg, err := s.db.Settings()
	if err != nil {
		return model.Settings{FollowMode: "off"}, err
	}
	cfg.FollowMode = cfg.Mode()
	if cfg.Hotkey == "" {
		cfg.Hotkey = "CmdOrCtrl+Shift+L"
	}
	if cfg.Rate == 0 {
		cfg.Rate = 1
	}
	return cfg, err
}
func (s *ShellService) OfflineStatus() offline.Status { return s.local.Status() }
func (s *ShellService) OpenOfflineLog() error {
	path := s.local.Status().LogPath
	if path == "" {
		return errors.New("没有可用的安装错误日志")
	}
	return s.app.Browser.OpenFile(path)
}
func (s *ShellService) InstallOffline(mode string) error { return s.local.Install(mode) }
func (s *ShellService) CancelOffline()                   { s.local.Cancel() }
func (s *ShellService) SaveSettings(settings model.Settings) error {
	if err := settings.ValidateForSave(); err != nil {
		return err
	}
	if settings.BuiltinTranslation || settings.TTSProvider == "builtin" {
		st := s.local.Status()
		if !st.Installed || st.Busy {
			return errors.New("请先安装内置离线服务")
		}
	}
	if err := s.bind(settings.Hotkey); err != nil {
		return err
	}
	if err := s.db.SaveSettings(settings); err != nil {
		return err
	}
	rule, _ := settings.FollowRule()
	s.configure(rule)
	return nil
}
func (s *ShellService) TestSettings(ctx context.Context, settings model.Settings) error {
	if settings.BuiltinTranslation {
		_, err := s.local.Translate(ctx, "你好", true)
		return err
	}
	return settings.Test(ctx)
}
func (s *ShellService) Generate(ctx context.Context, text, id string) (string, error) {
	settings, err := s.db.Settings()
	if err != nil {
		return "", err
	}
	if settings.BuiltinTranslation {
		if !hasChinese(text) {
			return text, nil
		}
		return s.local.Translate(ctx, text, true)
	}
	return settings.WriteEnglish(ctx, text, func(part string) {
		s.input.DispatchWailsEvent(&application.CustomEvent{Name: "write:" + id, Data: part})
	})
}
func (s *ShellService) Lookup(ctx context.Context, q Query) (string, error) {
	settings, err := s.db.Settings()
	if err != nil {
		return "", err
	}
	var result string
	if word, ok := assist.Exact(q.Text); ok {
		result = word.Meaning
		if word.IPA != "" {
			result = "/" + word.IPA + "/  " + result
		}
	} else if settings.BuiltinTranslation {
		result, err = s.local.Translate(ctx, q.Text, hasChinese(q.Text))
	} else {
		result, err = settings.Lookup(ctx, q.Text)
	}
	if err != nil {
		return "", err
	}
	if q.Lookup {
		err = s.db.SaveSentenceLookup(q.ID, q.Text, result, q.Sentence)
	}
	return result, err
}

func hasChinese(v string) bool {
	return strings.ContainsFunc(v, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}
