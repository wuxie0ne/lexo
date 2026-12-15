package speech

import (
	"golang.org/x/sys/windows"
	"testing"
)

func TestSpeechWithoutConsole(t *testing.T) {
	cmd := powershell(t.Context(), "$s.Dispose()")
	attr := cmd.SysProcAttr
	if attr == nil || !attr.HideWindow || attr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatal("speech may open a console")
	}
}
