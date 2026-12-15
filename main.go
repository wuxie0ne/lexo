//go:build windows || darwin

package main

import (
	"context"
	"embed"
	"errors"
	"log"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wuxie0ne/english-learner/internal/model"
	"github.com/wuxie0ne/english-learner/internal/speech"
	"github.com/wuxie0ne/english-learner/internal/store"
)

//go:embed all:dist
var frontend embed.FS

//go:embed assets/tray.png
var trayIcon []byte

func main() {
	dir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	db, err := store.Open(dir)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	app := application.New(application.Options{Name: "Lexo", Icon: trayIcon, Assets: application.AssetOptions{Handler: application.AssetFileServerFS(frontend)}, Windows: application.WindowsOptions{DisableQuitOnLastWindowClosed: true}})
	shell := &ShellService{db: db, app: app}
	app.RegisterService(application.NewService(shell))
	defer shell.player.Stop()
	shell.workspace = app.Window.NewWithOptions(application.WebviewWindowOptions{Name: "workspace", BackgroundType: application.BackgroundTypeTranslucent, Windows: application.WindowsWindow{BackdropType: application.Acrylic}, Mac: application.MacWindow{Backdrop: application.MacBackdropTranslucent}, Title: "Lexo", URL: "/?window=workspace", Width: 980, Height: 680, MinWidth: 640, MinHeight: 480})
	shell.input = floating(app, "input", 680, 58)
	shell.insight = floating(app, "insight", 408, 130)
	for _, w := range []*application.WebviewWindow{shell.workspace, shell.input, shell.insight} {
		w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			e.Cancel()
			if w == shell.input {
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
					if shell.input.IsVisible() && !shell.delivered {
						shell.requestClose()
					}
					shell.dismissInsight()
				})
			})
		})
	}
	menu := app.NewMenu()
	menu.Add("Input").OnClick(func(*application.Context) { shell.toggle() })
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		cfg, _ := shell.Settings()
		if shell.bind(cfg.Hotkey) != nil {
			shell.workspace.DispatchWailsEvent(&application.CustomEvent{Name: "hotkey:error"})
		}
	})
	menu.Add("Workspace").OnClick(func(*application.Context) {
		application.InvokeSync(func() { followDesktop(shell.workspace, nil) })
		shell.workspace.Show()
		shell.workspace.UnMinimise()
		shell.workspace.Focus()
	})
	menu.AddSeparator()
	menu.Add("退出 Lexo").OnClick(func(*application.Context) { app.Quit() })
	app.SystemTray.New().SetIcon(trayIcon).SetMenu(menu).SetTooltip("Lexo")
	if err := app.Run(); err != nil {
		log.Print(err)
	}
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
	if name == "insight" {
		opts.Mac.WindowClass = application.MacWindowClassPanel
		opts.Mac.PanelPreferences.NonActivating = true
	}
	return app.Window.NewWithOptions(opts)
}

func (s *ShellService) Voices() []string { return speech.Voices() }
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
	if cfg.TTSProvider == "mimo" {
		return s.player.PlayMiMo(speech.MiMo{Key: cfg.TTSKey, Voice: cfg.TTSVoice, Style: cfg.TTSStyle}, text, repeat)
	}
	return s.player.Play(text, cfg.Voice, cfg.Rate, repeat)
}
func (s *ShellService) StopSpeech() { s.player.Stop() }

type ShellService struct {
	player                    speech.Player
	app                       *application.App
	workspace, input, insight *application.WebviewWindow
	db                        *store.Store
	mu                        sync.Mutex
	current                   Query
	hotkey                    string
	original                  target
	screen                    *application.Screen
	delivered                 bool
}

func (s *ShellService) requestClose() {
	s.input.DispatchWailsEvent(&application.CustomEvent{Name: "input:close"})
}

func (s *ShellService) ResizeInput(height int) {
	s.mu.Lock()
	screen := s.screen
	s.mu.Unlock()
	if screen == nil {
		screen = s.app.Screen.GetPrimary()
	}
	if screen == nil {
		return
	}
	a := screen.WorkArea
	w := min(680, a.Width)
	top := min(a.Height*2/3, max(0, a.Height-400))
	s.input.SetBounds(application.Rect{X: a.X + (a.Width-w)/2, Y: a.Y + top, Width: w, Height: min(max(58, height), a.Height-top)})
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
		restore := !s.delivered && s.input.IsFocused()
		s.input.Hide()
		s.dismissInsight()
		if restore {
			s.original.restore()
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
		s.delivered = false
		screen := s.original.screen()
		if screen == nil {
			screen, _ = s.workspace.GetScreen()
		}
		s.mu.Lock()
		s.screen = screen
		s.mu.Unlock()
		s.ResizeInput(58)
		s.input.Show()
		s.input.Focus()
		s.input.DispatchWailsEvent(&application.CustomEvent{Name: "input:focus"})
	})
}

func (s *ShellService) Insert(text string) error {
	return application.InvokeSyncWithError(func() error {
		if s.delivered || !s.input.IsFocused() || strings.TrimSpace(text) == "" || strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }) >= 0 {
			return errors.New("请手动复制")
		}
		if !s.original.insert(text) {
			s.input.Focus()
			return errors.New("未能确认目标")
		}
		s.delivered = true
		return nil
	})
}
func (s *ShellService) SaveOutput(session, source, text string) error {
	return s.db.SaveInput(session, source, text)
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
	Pinned  bool   `json:"pinned"`
	Session string `json:"session"`
	ID      string `json:"id"`
	Text    string `json:"text"`
	Lookup  bool   `json:"lookup"`
}

func insightRect(area application.Rect, height int) application.Rect {
	w, h := min(408, area.Width-24), min(max(104, height), min(576, area.Height-32))
	return application.Rect{X: area.X + area.Width - w - 16, Y: area.Y + area.Height - h - 16, Width: w, Height: h}
}
func (s *ShellService) Inspect(q Query) {
	application.InvokeSync(func() {
		s.mu.Lock()
		q.Pinned = s.current.Pinned
		s.current = q
		s.mu.Unlock()
		followDesktop(s.insight, s.input)
		if screen, err := s.input.GetScreen(); err == nil && screen != nil {
			s.insight.SetBounds(insightRect(screen.WorkArea, 130))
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
		next := insightRect(area, height)
		// Preserve a dragged title bar when a late analysis changes the height.
		dx, dy := old.X-next.X, old.Y+old.Height-next.Y-next.Height
		if dx < -2 || dx > 2 || dy < -2 || dy > 2 {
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
	if cfg.Hotkey == "" {
		cfg.Hotkey = "CmdOrCtrl+Shift+L"
	}
	if cfg.Rate == 0 {
		cfg.Rate = 1
	}
	return cfg, err
}
func (s *ShellService) SaveSettings(settings model.Settings) error {
	if err := settings.ValidateForSave(); err != nil {
		return err
	}
	if err := s.bind(settings.Hotkey); err != nil {
		return err
	}
	return s.db.SaveSettings(settings)
}
func (s *ShellService) TestSettings(ctx context.Context, settings model.Settings) error {
	return settings.Test(ctx)
}
func (s *ShellService) Generate(ctx context.Context, text string) ([]string, error) {
	settings, err := s.db.Settings()
	if err != nil {
		return nil, err
	}
	return settings.Generate(ctx, text)
}
func (s *ShellService) Lookup(ctx context.Context, q Query) (string, error) {
	settings, err := s.db.Settings()
	if err != nil {
		return "", err
	}
	result, err := settings.Lookup(ctx, q.Text)
	if err != nil {
		return "", err
	}
	if q.Lookup {
		err = s.db.SaveLookup(q.ID, q.Text, result)
	}
	return result, err
}
