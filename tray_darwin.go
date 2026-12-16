package main

import "github.com/wailsapp/wails/v3/pkg/application"

type desktopTray struct{}

func (*desktopTray) options() application.WindowsOptions { return application.WindowsOptions{} }
func (*desktopTray) restore()                            {}
func (*desktopTray) install(s *ShellService, actions []trayAction) {
	menu := s.app.NewMenu()
	for _, action := range actions {
		if action.run == nil {
			menu.AddSeparator()
			continue
		}
		menu.Add(action.label).OnClick(func(*application.Context) { action.run() })
	}
	s.app.SystemTray.New().SetIcon(trayIcon).SetMenu(menu).SetTooltip("Lexo")
}
