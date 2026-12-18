package main

import "github.com/wailsapp/wails/v3/pkg/application"

const inputHostHeight = 58

func fitInput(w *application.WebviewWindow, bounds application.Rect, _ int) {
	w.SetBounds(bounds)
}
