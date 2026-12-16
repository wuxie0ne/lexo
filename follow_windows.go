package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

// Slots and interface IDs from UIAutomationClient.h (64-bit Windows).
func uia(o *ole.IUnknown, slot int, args ...uintptr) bool {
	fn := *(*uintptr)(unsafe.Add(unsafe.Pointer(o.RawVTable), slot*8))
	hr, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	runtime.KeepAlive(o)
	return int32(hr) == 0
}

var (
	iidText2 = ole.NewGUID("{506A921A-FCC9-409F-B23B-37EB74106872}")
	iidText  = ole.NewGUID("{32EBA289-3583-42C9-9C59-3B6D9A1E9B6A}")
)

// Pin COM out parameters across Go stack growth during syscall argument setup.
func pin[T any](pins *runtime.Pinner, value *T) uintptr {
	pins.Pin(value)
	return uintptr(unsafe.Pointer(value))
}

// UIA supplies its own focused element. A WebView or hosted editor can
// have a different active window in GetGUIThreadInfo than its top-level HWND.
func readCaret(allowed func(string) bool) (string, string, string) {
	hwnd := windows.GetForegroundWindow()
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil || pid == 0 || pid == uint32(os.Getpid()) {
		return "", "", ""
	}
	proc, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if e != nil {
		return "", "", "无法访问前台应用，请检查权限级别"
	}
	defer windows.CloseHandle(proc)
	buf := make([]uint16, 512)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(proc, 0, &buf[0], &n) != nil {
		return "", "", "无法确认前台应用"
	}
	if !allowed(filepath.Base(windows.UTF16ToString(buf))) {
		return "", "", "跟随范围或排除规则已跳过此应用"
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		// go-ole also reports S_FALSE (already initialized) as an error.
		if code, ok := err.(*ole.OleError); !ok || code.Code() != 1 {
			return "", "", "Windows 辅助功能初始化失败"
		}
	}
	defer ole.CoUninitialize()
	client, e := ole.CreateInstance(ole.NewGUID("{FF48DBA4-60EF-4201-AA87-54103EEF594E}"), ole.NewGUID("{30CBE57D-D9D0-452A-AB13-7AC5AC4825EE}"))
	if e != nil {
		return "", "", "无法启动 Windows UI Automation"
	}
	defer client.Release()
	var pins runtime.Pinner
	defer pins.Unpin()
	var el *ole.IUnknown
	if !uia(client, 8, pin(&pins, &el)) || el == nil {
		return "", "", "未找到焦点控件"
	}
	defer el.Release()
	var kind, secret, elementPID uint32
	if !uia(el, 20, pin(&pins, &elementPID)) || elementPID != pid {
		return "", "", "焦点控件与前台进程不匹配"
	}
	if !uia(el, 35, pin(&pins, &secret)) || secret != 0 {
		return "", "", "受保护的输入框，已跳过"
	}
	const edit, group, document = 50004, 50026, 50030
	if !uia(el, 21, pin(&pins, &kind)) || (kind != edit && kind != group && kind != document) {
		return "", "", fmt.Sprintf("不支持的编辑控件（%d）", kind)
	}
	caret, method := caretRange(el)
	if caret == nil {
		var field windows.HWND
		if kind == edit && uia(el, 36, pin(&pins, &field)) {
			if l, r, ok := editContext(field, hwnd, pid); ok {
				return l, r, "Windows Edit"
			}
		}
		return "", "", "编辑器未提供可用的文本光标（" + method + "）"
	}
	defer caret.Release()
	if kind == document || kind == group {
		// Chrome exposes contenteditable as Group. Both Group and Document
		// also occur on static pages, so require an explicitly writable range.
		var ro ole.VARIANT
		defer ro.Clear()
		if !uia(caret, 9, 40015, pin(&pins, &ro)) || ro.VT != ole.VT_BOOL || int16(ro.Val) != 0 {
			return "", "", "文档只读或无法确认可编辑状态"
		}
	}
	read := func(edge, delta int) (string, bool) {
		var span *ole.IUnknown
		if !uia(caret, 3, pin(&pins, &span)) || span == nil {
			return "", false
		}
		defer span.Release()
		var moved int32
		if !uia(span, 14, uintptr(edge), 0, uintptr(delta), pin(&pins, &moved)) {
			return "", false
		}
		if moved == 0 {
			return "", true
		}
		var b *uint16
		if !uia(span, 12, 96, pin(&pins, &b)) {
			return "", false
		}
		if b == nil {
			return "", true
		}
		defer ole.SysFreeString((*int16)(unsafe.Pointer(b)))
		return ole.BstrToString(b), true
	}
	left, ok := read(0, -96)
	right, ok2 := read(1, 64)
	if windows.GetForegroundWindow() != hwnd {
		return "", "", ""
	}
	var current *ole.IUnknown
	if !uia(client, 8, pin(&pins, &current)) || current == nil {
		return "", "", ""
	}
	defer current.Release()
	var same int32
	if !uia(client, 3, pin(&pins, el), pin(&pins, current), pin(&pins, &same)) || same == 0 {
		return "", "", ""
	}
	if !ok || !ok2 {
		return "", "", "无法读取光标附近的文本"
	}
	return left, right, method
}

// GetCurrentPatternAs requests the exact COM interface used by each call.
// Older providers only expose TextPattern with a collapsed selection.
func caretRange(el *ole.IUnknown) (*ole.IUnknown, string) {
	var p runtime.Pinner
	defer p.Unpin()
	var pattern2, pattern, selection *ole.IUnknown
	if uia(el, 14, 10024, pin(&p, iidText2), pin(&p, &pattern2)) && pattern2 != nil {
		defer pattern2.Release()
		var caret *ole.IUnknown
		var active int32
		ok := uia(pattern2, 10, pin(&p, &active), pin(&p, &caret))
		if ok && active != 0 && caret != nil {
			return caret, "TextPattern2"
		}
		if caret != nil {
			caret.Release()
		}
	}
	var focused int32
	if !uia(el, 26, pin(&p, &focused)) || focused == 0 {
		return nil, "焦点未确认"
	}
	if !uia(el, 14, 10014, pin(&p, iidText), pin(&p, &pattern)) || pattern == nil {
		return nil, "不支持 TextPattern"
	}
	defer pattern.Release()
	if !uia(pattern, 5, pin(&p, &selection)) || selection == nil {
		return nil, "无法读取选区"
	}
	defer selection.Release()
	var count, distance int32
	var caret *ole.IUnknown
	if !uia(selection, 3, pin(&p, &count)) || count != 1 || !uia(selection, 4, 0, pin(&p, &caret)) || caret == nil {
		return nil, "无单一选区"
	}
	if !uia(caret, 5, 0, pin(&p, caret), 1, pin(&p, &distance)) || distance != 0 {
		caret.Release()
		return nil, "选区未折叠"
	}
	return caret, "TextPattern"
}
