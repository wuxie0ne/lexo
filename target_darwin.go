package main

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"
	"os"
)

// Only use the focused AX element, never read its value or the clipboard.
var ax struct {
	trusted func() bool
	app     func(int32) uintptr
	get     func(uintptr, objc.ID, *uintptr) int32
	set     func(uintptr, objc.ID, objc.ID) int32
	point   func(uintptr, int32, *[2]float64) bool
	equal   func(uintptr, uintptr) bool
	release func(uintptr)
}

func init() {
	lib, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return
	}
	purego.RegisterLibFunc(&ax.trusted, lib, "AXIsProcessTrusted")
	purego.RegisterLibFunc(&ax.app, lib, "AXUIElementCreateApplication")
	purego.RegisterLibFunc(&ax.get, lib, "AXUIElementCopyAttributeValue")
	purego.RegisterLibFunc(&ax.set, lib, "AXUIElementSetAttributeValue")
	purego.RegisterLibFunc(&ax.point, lib, "AXValueGetValue")
	purego.RegisterLibFunc(&ax.equal, purego.RTLD_DEFAULT, "CFEqual")
	purego.RegisterLibFunc(&ax.release, purego.RTLD_DEFAULT, "CFRelease")
}
func ns(s string) objc.ID {
	return objc.Send[objc.ID](objc.ID(objc.GetClass("NSString")), objc.RegisterName("stringWithUTF8String:"), s)
}
func front() objc.ID {
	ws := objc.Send[objc.ID](objc.ID(objc.GetClass("NSWorkspace")), objc.RegisterName("sharedWorkspace"))
	return objc.Send[objc.ID](ws, objc.RegisterName("frontmostApplication"))
}

type target struct {
	app   objc.ID
	pid   int32
	field uintptr
}

func focused(pid int32) uintptr {
	if ax.trusted == nil || !ax.trusted() {
		return 0
	}
	app := ax.app(pid)
	if app == 0 {
		return 0
	}
	defer ax.release(app)
	var field uintptr
	if ax.get(app, ns("AXFocusedUIElement"), &field) != 0 {
		return 0
	}
	return field
}
func capture() target {
	app := front()
	pid := objc.Send[int32](app, objc.RegisterName("processIdentifier"))
	if pid <= 0 || pid == int32(os.Getpid()) {
		return target{}
	}
	return target{objc.Send[objc.ID](app, objc.RegisterName("retain")), pid, focused(pid)}
}
func (t target) release() {
	if t.field != 0 {
		ax.release(t.field)
	}
	if t.app != 0 {
		objc.Send[uintptr](t.app, objc.RegisterName("release"))
	}
}
func (t target) screen() *application.Screen {
	var pos uintptr
	if t.field != 0 && ax.get(t.field, ns("AXPosition"), &pos) == 0 && pos != 0 {
		defer ax.release(pos)
		var p [2]float64
		if ax.point(pos, 1, &p) {
			return application.ScreenNearestDipPoint(application.Point{X: int(p[0]), Y: int(p[1])})
		}
	}
	return nil
}
func (t target) restore() bool {
	if t.app == 0 || objc.Send[bool](t.app, objc.RegisterName("isTerminated")) {
		return false
	}
	return objc.Send[bool](t.app, objc.RegisterName("activateWithOptions:"), uintptr(2))
}
func (t target) insert(text string) bool {
	if t.field == 0 || !t.restore() {
		return false
	}
	current := focused(t.pid)
	if current == 0 {
		return false
	}
	defer ax.release(current)
	if !ax.equal(t.field, current) || objc.Send[int32](front(), objc.RegisterName("processIdentifier")) != t.pid {
		return false
	}
	return ax.set(current, ns("AXSelectedText"), ns(text)) == 0
}

func followDesktop(_, _ *application.WebviewWindow) bool { return true }
