package offline

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProbeFailureReport(t *testing.T) {
	python, err := exec.Command("python3", "-I", "-c", "import sys; print(sys.executable)").Output()
	if err != nil {
		t.Skip("requires python3")
	}
	s := New(t.TempDir())
	defer s.Close()
	if err := os.MkdirAll(filepath.Dir(s.python()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(strings.TrimSpace(string(python)), s.python()); err != nil {
		t.Skip(err)
	}
	// Run the actual embedded worker with a deliberately missing dependency.
	original := worker
	t.Cleanup(func() { worker = original })
	worker = strings.Replace(worker, "import numpy as np", "import lexo_missing_dependency as np", 1)
	err = s.selfTest(t.Context())
	s.stop()
	if err == nil {
		t.Fatal("unexpected success")
	}
	msg, ok := s.failure(auto, s.Status().Message, err, s.stderr)
	if !ok || !strings.Contains(msg, "中译英自检失败") || !strings.Contains(msg, "ModuleNotFoundError") || !strings.Contains(msg, "lexo_missing_dependency") {
		t.Fatal(msg, string(s.stderr))
	}
	reopened := New(s.root)
	defer reopened.Close()
	report, e := os.ReadFile(reopened.Status().LogPath)
	if e != nil || !strings.Contains(string(report), "Traceback") || !strings.Contains(string(report), "lexo_missing_dependency") {
		t.Fatal(e, string(report))
	}
	if reopened.Status().Installed {
		t.Fatal("failed self-test marked ready")
	}
}

func TestReportRedactsSecretsAndKeepsOutputBounded(t *testing.T) {
	s := New(t.TempDir())
	defer s.Close()
	var tail outputTail
	tail.Write([]byte(strings.Repeat("x", 70000)))
	tail.Write([]byte("\nAuthorization: Bearer hidden\nlast line"))
	if len(tail) != 64<<10 {
		t.Fatal(len(tail))
	}
	msg, ok := s.failure(mirror, "安装", errors.New("https://user:hidden@host/path?sign=hidden"), tail)
	report, err := os.ReadFile(s.LogPath())
	if !ok || err != nil || strings.Contains(msg+string(report), "hidden") || !strings.Contains(string(report), "last line") {
		t.Fatal(err, msg)
	}
}

func TestReportCannotBeSaved(t *testing.T) {
	s := New(filepath.Join(t.TempDir(), "missing"))
	defer s.Close()
	msg, ok := s.failure(auto, "安装", errors.New("permission denied"), nil)
	if ok || !strings.Contains(msg, "permission denied") || !strings.Contains(msg, "无法保存错误日志") || s.Status().LogPath != "" {
		t.Fatal(msg, string(s.stderr))
	}
}
