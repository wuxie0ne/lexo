package speech

import (
	"golang.org/x/sys/windows"
	"os/exec"
	"syscall"
)

func configureSpeechProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}
