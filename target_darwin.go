package main

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wuxie0ne/english-learner/internal/assist"
)

var ax struct {
	trusted func() bool
	check   func(objc.ID) bool
	set     func(uintptr, objc.ID, objc.ID) int32
	timeout func(uintptr, float32) int32
	system  func() uintptr
	pid     func(uintptr, *int32) int32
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
	purego.RegisterLibFunc(&ax.check, lib, "AXIsProcessTrustedWithOptions")
	purego.RegisterLibFunc(&ax.set, lib, "AXUIElementSetAttributeValue")
	purego.RegisterLibFunc(&ax.timeout, lib, "AXUIElementSetMessagingTimeout")
	purego.RegisterLibFunc(&ax.system, lib, "AXUIElementCreateSystemWide")
	purego.RegisterLibFunc(&ax.pid, lib, "AXUIElementGetPid")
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
	ax.timeout(app, 0.25)
	var field uintptr
	if ax.get(app, ns("AXFocusedUIElement"), &field) != 0 || field == 0 {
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
func hideGuide(w *application.WebviewWindow)             { w.Hide() }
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

var promptAccessibility sync.Once

func guidePermission() string {
	if ax.trusted == nil || axRange.read == nil {
		return "系统辅助功能接口不可用"
	}
	if !ax.trusted() {
		return "尚未获得辅助功能权限"
	}
	return ""
}

func requestGuidePermission() {
	if ax.check == nil || ax.trusted() {
		return
	}
	promptAccessibility.Do(func() {
		application.InvokeSync(func() {
			yes := objc.Send[objc.ID](objc.ID(objc.GetClass("NSNumber")), objc.RegisterName("numberWithBool:"), true)
			opts := objc.Send[objc.ID](objc.ID(objc.GetClass("NSDictionary")), objc.RegisterName("dictionaryWithObject:forKey:"), yes, ns("AXTrustedCheckOptionPrompt"))
			ax.check(opts)
		})
	})
}

func (s *ShellService) OpenGuidePermissions() error {
	return s.app.Browser.OpenURL("x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility")
}

// Some editors expose their actual control only through the system-wide
// focused element. Never accept an element from a different process.
func systemFocus(pid int32) uintptr {
	system := ax.system()
	if system == 0 {
		return 0
	}
	defer ax.release(system)
	ax.timeout(system, 0.25)
	var field uintptr
	if ax.get(system, ns("AXFocusedUIElement"), &field) != 0 || field == 0 {
		return 0
	}
	var owner int32
	if ax.pid(field, &owner) != 0 || owner != pid {
		ax.release(field)
		return 0
	}
	return field
}

type axField struct {
	pid    int32
	id     uintptr
	system bool
}

func (f axField) get(name string) (uintptr, int32) {
	var value uintptr
	code := ax.get(f.id, ns(name), &value)
	return value, code
}

func (f axField) Attribute(name string) (string, bool) {
	v, code := f.get(name)
	if v == 0 {
		// AXErrorAttributeUnsupported and AXErrorNoValue are normal for AXSubrole.
		return "", name == "AXSubrole" && (code == -25205 || code == -25212)
	}
	defer ax.release(v)
	if code != 0 || !objc.Send[bool](objc.ID(v), objc.RegisterName("isKindOfClass:"), objc.GetClass("NSString")) {
		return "", false
	}
	if name == "AXValue" && objc.Send[int64](objc.ID(v), objc.RegisterName("length")) > 160 {
		return "", false
	}
	return str(v), true
}
func (f axField) Selection() (int64, int64, bool) {
	v, code := f.get("AXSelectedTextRange")
	if v == 0 {
		return 0, 0, false
	}
	defer ax.release(v)
	var pos [2]int64
	if code != 0 || !axRange.value(v, 4, &pos) {
		return 0, 0, false
	}
	return pos[0], pos[1], true
}
func (f axField) Length() (int64, bool) {
	v, code := f.get("AXNumberOfCharacters")
	if v == 0 {
		return 0, false
	}
	defer ax.release(v)
	if code != 0 {
		return 0, false
	}
	return objc.Send[int64](objc.ID(v), objc.RegisterName("longLongValue")), true
}
func (f axField) Range(start, length int64) (string, bool) {
	span := axRange.create(4, &[2]int64{start, length})
	if span == 0 {
		return "", false
	}
	defer ax.release(span)
	for _, key := range []string{"AXStringForRange", "AXAttributedStringForRange"} {
		var v uintptr
		if axRange.read(f.id, ns(key), span, &v) != 0 || v == 0 {
			continue
		}
		defer ax.release(v)
		if key == "AXAttributedStringForRange" {
			v = objc.Send[uintptr](objc.ID(v), objc.RegisterName("string"))
		}
		return str(v), true
	}
	return "", false
}
func (f axField) StillFocused() bool {
	if objc.Send[int32](front(), objc.RegisterName("processIdentifier")) != f.pid {
		return false
	}
	lookup := focused
	if f.system {
		lookup = systemFocus
	}
	current := lookup(f.pid)
	if current == 0 {
		return false
	}
	defer ax.release(current)
	return ax.equal(current, f.id)
}

// Only the follow goroutine touches this state. Electron can defer creating
// its accessibility tree until an assistive client requests it.
var lastEditorPID int32

func enableEditorAX(app objc.ID, pid int32) {
	if pid == lastEditorPID {
		return
	}
	lastEditorPID = pid
	url := objc.Send[objc.ID](app, objc.RegisterName("bundleURL"))
	path := str(objc.Send[uintptr](url, objc.RegisterName("path")))
	if path == "" {
		return
	}
	if _, err := os.Stat(filepath.Join(path, "Contents", "Frameworks", "Electron Framework.framework")); err != nil {
		return
	}
	element := ax.app(pid)
	if element == 0 {
		return
	}
	defer ax.release(element)
	ax.timeout(element, 0.25)
	yes := objc.Send[objc.ID](objc.ID(objc.GetClass("NSNumber")), objc.RegisterName("numberWithBool:"), true)
	ax.set(element, ns("AXManualAccessibility"), yes)
}

func readCaret(allowed func(string) bool) (string, string, string) {
	if reason := guidePermission(); reason != "" {
		return "", "", reason
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.Send[objc.ID](objc.ID(objc.GetClass("NSAutoreleasePool")), objc.RegisterName("new"))
	defer objc.Send[uintptr](pool, objc.RegisterName("drain"))
	app := front()
	pid := objc.Send[int32](app, objc.RegisterName("processIdentifier"))
	if pid <= 0 || pid == int32(os.Getpid()) {
		return "", "", ""
	}
	if !allowed(str(objc.Send[uintptr](app, objc.RegisterName("bundleIdentifier")))) {
		return "", "", "跟随范围或排除规则已跳过此应用"
	}
	enableEditorAX(app, pid)
	f := axField{pid: pid, id: focused(pid)}
	if f.id == 0 {
		f.id = systemFocus(pid)
		f.system = true
	}
	if f.id == 0 {
		return "", "", "未找到焦点控件，请检查此应用的辅助功能权限"
	}
	defer ax.release(f.id)
	ax.timeout(f.id, 0.25)
	return assist.AXContext(f)
}

func finishDesktop() {}

func guideOwner() uintptr {
	return uintptr(objc.Send[int32](front(), objc.RegisterName("processIdentifier")))
}
