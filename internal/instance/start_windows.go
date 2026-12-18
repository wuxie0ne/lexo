package instance

import (
	"errors"
	"log"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32          = windows.NewLazySystemDLL("user32.dll")
	windowText      = user32.NewProc("GetWindowTextW")
	allowForeground = user32.NewProc("AllowSetForegroundWindow")
)

// EnumWindows calls this synchronously. Reuse a single callback even when
// the user needs multiple attempts to close pre-upgrade copies.
type scan struct {
	seen windowsByPID
	pid  uint32
}

var inspectWindow = windows.NewCallback(func(hwnd windows.HWND, param *scan) uintptr {
	var class, title [64]uint16
	if _, err := windows.GetClassName(hwnd, &class[0], int32(len(class))); err != nil || windows.UTF16ToString(class[:]) != "WailsWebviewWindow" {
		return 1
	}
	windowText.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	var pid uint32
	windows.GetWindowThreadProcessId(hwnd, &pid)
	if param.seen.match(pid, windows.UTF16ToString(class[:]), windows.UTF16ToString(title[:])) && !exiting(pid) {
		param.pid = pid
		return 0
	}
	return 1
})

// A process in ExitProcess may still own hidden windows while DLLs detach.
// Keep blocking on an unknown status, including access denied.
func exiting(pid uint32) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer windows.CloseHandle(h)
	var code uint32
	const stillActive = 259
	return windows.GetExitCodeProcess(h, &code) == nil && code != stillActive
}

func workspacePID() uint32 {
	state := scan{seen: make(windowsByPID)}
	windows.EnumWindows(inspectWindow, unsafe.Pointer(&state))
	return state.pid
}

// The auto-reset event doubles as the atomic instance lock and the activation
// signal. A signal sent during startup remains pending until ApplicationStarted.
type Guard struct {
	event windows.Handle
	stop  chan struct{}
	wg    sync.WaitGroup
}

func acquire(name string) (*Guard, error) {
	key, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	event, err := windows.CreateEvent(nil, 0, 0, key)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		defer windows.CloseHandle(event)
		if pid := workspacePID(); pid != 0 {
			allowForeground.Call(uintptr(pid))
		}
		return nil, windows.SetEvent(event)
	}
	if err != nil {
		return nil, err
	}
	return &Guard{event: event, stop: make(chan struct{})}, nil
}

func message(text string, flags uint32) int32 {
	result, _ := windows.MessageBox(0, windows.StringToUTF16Ptr(text), windows.StringToUTF16Ptr("Lexo"), flags)
	return result
}

func Acquire() *Guard {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	var guard *Guard
	if err == nil {
		// Stable across versions, installation directories and renamed executables.
		guard, err = acquire(`Local\Lexo.Workspace.` + user.User.Sid.String())
	}
	if err != nil {
		log.Print(err)
		message("无法确认 Lexo 是否正在运行。请用相同的 Windows 用户和权限启动，或先从托盘退出 Lexo。", windows.MB_ICONERROR)
		return nil
	}
	if guard == nil {
		return nil
	}
	const retry = 4 // IDRETRY
	for workspacePID() != 0 {
		if message("检测到旧版 Lexo 仍在运行。请从系统托盘逐个选择「退出 Lexo」，再点击「重试」打开新版。关闭窗口不会退出。", windows.MB_RETRYCANCEL|windows.MB_ICONINFORMATION) != retry {
			guard.Close()
			return nil
		}
	}
	return guard
}

func (g *Guard) Listen(activate func()) {
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		for {
			if _, err := windows.WaitForSingleObject(g.event, windows.INFINITE); err != nil {
				log.Print(err)
				return
			}
			select {
			case <-g.stop:
				return
			default:
				activate()
			}
		}
	}()
}
func (g *Guard) Close() {
	close(g.stop)
	windows.SetEvent(g.event)
	g.wg.Wait()
	windows.CloseHandle(g.event)
}
