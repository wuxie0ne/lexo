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
	app := application.New(application.Options{Name: "Lexo", Assets: application.AssetOptions{Handler: application.AssetFileServerFS(frontend)}, Windows: application.WindowsOptions{DisableQuitOnLastWindowClosed: true}})
	shell := &ShellService{db: db, app: app}
	app.RegisterService(application.NewService(shell))
	defer shell.player.Stop()
	shell.workspace = app.Window.NewWithOptions(application.WebviewWindowOptions{Name: "workspace", Title: "Lexo", URL: "/?window=workspace", Width: 980, Height: 680, MinWidth: 640, MinHeight: 480})
	shell.input = floating(app, "input", 720, 64)
	shell.insight = floating(app, "insight", 400, 520)
	for _, w := range []*application.WebviewWindow{shell.workspace, shell.input, shell.insight} {
		w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			e.Cancel()
			if w == shell.input {
				shell.requestClose()
			} else {
				w.Hide()
			}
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
	w := min(720, a.Width)
	top := min(a.Height*3/5, max(0, a.Height-480))
	s.input.SetBounds(application.Rect{X: a.X + (a.Width-w)/2, Y: a.Y + top, Width: w, Height: min(max(64, height), a.Height-top)})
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
		s.input.Hide()
		if !s.delivered {
			s.original.restore()
		}
		s.original.release()
		s.original = target{}
	})
}

func (s *ShellService) toggle() {
	application.InvokeSync(func() {
		if s.input.IsVisible() {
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
		s.ResizeInput(64)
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
		if s.hotkey == key {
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
func (s *ShellService) HideInsight() { s.player.Stop(); s.insight.Hide() }

type Query struct {
	Session string `json:"session"`
	ID      string `json:"id"`
	Text    string `json:"text"`
	Lookup  bool   `json:"lookup"`
}

func (s *ShellService) Inspect(q Query) {
	s.mu.Lock()
	s.current = q
	s.mu.Unlock()
	if screen, err := s.input.GetScreen(); err == nil && screen != nil {
		a := screen.WorkArea
		w, h := min(400, a.Width), min(520, a.Height)
		s.insight.SetBounds(application.Rect{X: a.X + max(0, a.Width-w-16), Y: a.Y + max(0, a.Height-h-16), Width: w, Height: h})
	}
	s.insight.Show()
	s.insight.DispatchWailsEvent(&application.CustomEvent{Name: "insight:query"})
	if s.input.IsVisible() && s.insight.IsFocused() {
		s.input.Focus()
	}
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
	if err := settings.Validate(); err != nil {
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
