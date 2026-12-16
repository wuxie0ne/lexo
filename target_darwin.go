package main

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"
	"os"
	"runtime"
)

var ax struct {
	trusted func() bool
	app     func(int32) uintptr
	get     func(uintptr, objc.ID, *uintptr) int32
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

func followDesktop(_, _ *application.WebviewWindow) bool { return true }
func present(w *application.WebviewWindow)               { w.Show() }

var axRange struct {
	value  func(uintptr, int32, *[2]int64) bool
	create func(int32, *[2]int64) uintptr
	read   func(uintptr, objc.ID, uintptr, *uintptr) int32
}

func init() {
	lib, err := purego.Dlopen("/System/Library/Frameworks/ApplicationServices.framework/ApplicationServices", purego.RTLD_LAZY)
	if err != nil {
		return
	}
	purego.RegisterLibFunc(&axRange.value, lib, "AXValueGetValue")
	purego.RegisterLibFunc(&axRange.create, lib, "AXValueCreate")
	purego.RegisterLibFunc(&axRange.read, lib, "AXUIElementCopyParameterizedAttributeValue")
}
func str(id uintptr) string {
	if id == 0 {
		return ""
	}
	return objc.Send[string](objc.ID(id), objc.RegisterName("UTF8String"))
}
func contextAtCaret(allowed func(string) bool) (string, string) {
	if axRange.read == nil {
		return "", ""
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.Send[objc.ID](objc.ID(objc.GetClass("NSAutoreleasePool")), objc.RegisterName("new"))
	defer objc.Send[uintptr](pool, objc.RegisterName("drain"))
	t := capture()
	defer t.release()
	if t.field == 0 || !allowed(str(objc.Send[uintptr](t.app, objc.RegisterName("bundleIdentifier")))) {
		return "", ""
	}
	get := func(key string) uintptr {
		var id uintptr
		if ax.get(t.field, ns(key), &id) != 0 {
			return 0
		}
		return id
	}
	role := get("AXRole")
	if role == 0 {
		return "", ""
	}
	defer ax.release(role)
	if name := str(role); name != "AXTextArea" && name != "AXTextField" {
		return "", ""
	}
	var sub uintptr
	err := ax.get(t.field, ns("AXSubrole"), &sub)
	if sub != 0 {
		defer ax.release(sub)
	}
	if err != 0 && err != -25205 && err != -25212 || sub != 0 && str(sub) != "AXSearchField" {
		return "", ""
	}
	sel, size := get("AXSelectedTextRange"), get("AXNumberOfCharacters")
	if sel != 0 {
		defer ax.release(sel)
	}
	if size != 0 {
		defer ax.release(size)
	}
	var pos [2]int64
	if sel == 0 || size == 0 || !axRange.value(sel, 4, &pos) || pos[1] != 0 {
		return "", ""
	}
	end := objc.Send[int64](objc.ID(size), objc.RegisterName("longLongValue"))
	at := pos[0]
	if at < 0 || at > end {
		return "", ""
	}
	read := func(start, n int64) string {
		if n == 0 {
			return ""
		}
		span := axRange.create(4, &[2]int64{start, n})
		if span == 0 {
			return ""
		}
		defer ax.release(span)
		var v uintptr
		if axRange.read(t.field, ns("AXStringForRange"), span, &v) != 0 || v == 0 {
			return ""
		}
		defer ax.release(v)
		return str(v)
	}
	left, right := read(max(0, at-96), min(96, at)), read(at, min(64, end-at))
	if int32(objc.Send[int32](front(), objc.RegisterName("processIdentifier"))) != t.pid {
		return "", ""
	}
	return left, right
}

func readCaret(allowed func(string) bool) (string, string, string) {
	left, right := contextAtCaret(allowed)
	if left == "" && right == "" {
		return "", "", ""
	}
	return left, right, "AX"
}
