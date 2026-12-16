package main

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The Windows 11 hosted runner can leave an onboarding window covering
// the default desktop (actions/runner-images#14069). Give the test and its
// child windows a separate interactive desktop for the duration of this run.
func runIsolatedDesktop() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const desktopSwitch = 0x0100
	closeDesktop := user32.NewProc("CloseDesktop")
	switchDesktop := user32.NewProc("SwitchDesktop")
	old, _, err := user32.NewProc("OpenInputDesktop").Call(0, 0, desktopSwitch)
	if old == 0 {
		return fmt.Errorf("open input desktop: %w", err)
	}
	defer closeDesktop.Call(old)
	name := windows.StringToUTF16Ptr(fmt.Sprintf("LexoDesktopTest%d", os.Getpid()))
	desktop, _, err := user32.NewProc("CreateDesktopW").Call(uintptr(unsafe.Pointer(name)), 0, 0, 0, windows.GENERIC_ALL, 0)
	if desktop == 0 {
		return fmt.Errorf("create test desktop: %w", err)
	}
	defer closeDesktop.Call(desktop)
	if ok, _, err := switchDesktop.Call(desktop); ok == 0 {
		return fmt.Errorf("switch to test desktop: %w", err)
	}
	defer switchDesktop.Call(old)

	log, err := os.CreateTemp("", "lexo-test-*.log")
	if err != nil {
		return err
	}
	defer os.Remove(log.Name())
	defer log.Close()
	out := windows.Handle(log.Fd())
	if err = windows.SetHandleInformation(out, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
		return err
	}
	si := windows.StartupInfo{Desktop: name, Flags: windows.STARTF_USESTDHANDLES, StdOutput: out, StdErr: out}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	if err = os.Unsetenv("LEXO_ISOLATE_DESKTOP"); err != nil {
		return err
	}
	cmd := windows.StringToUTF16Ptr(windows.ComposeCommandLine(os.Args))
	if err = windows.CreateProcess(nil, cmd, nil, nil, true, windows.CREATE_NO_WINDOW, nil, nil, &si, &pi); err != nil {
		return err
	}
	windows.CloseHandle(pi.Thread)
	defer windows.CloseHandle(pi.Process)
	state, err := windows.WaitForSingleObject(pi.Process, 90000)
	if state != windows.WAIT_OBJECT_0 || err != nil {
		windows.TerminateProcess(pi.Process, 1)
		return fmt.Errorf("test desktop wait failed (%d): %v", state, err)
	}
	if _, err = log.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err = io.Copy(os.Stdout, log); err != nil {
		return err
	}
	var code uint32
	if err = windows.GetExitCodeProcess(pi.Process, &code); err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("desktop checks exited with code %d", code)
	}
	return nil
}
