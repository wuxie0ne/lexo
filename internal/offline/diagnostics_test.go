package offline

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func serviceWithPython(t *testing.T) *Service {
	t.Helper()
	python, err := exec.Command("python3", "-I", "-c", "import sys; print(sys.executable)").Output()
	if err != nil {
		t.Skip("requires python3")
	}
	s := New(t.TempDir())
	t.Cleanup(s.Close)
	if err := os.MkdirAll(filepath.Dir(s.python()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(strings.TrimSpace(string(python)), s.python()); err != nil {
		t.Skip(err)
	}
	return s
}

func TestProbeFailureReport(t *testing.T) {
	s := serviceWithPython(t)
	// Run the actual embedded worker with a deliberately missing dependency.
	original := worker
	t.Cleanup(func() { worker = original })
	worker = strings.Replace(worker, "import numpy as np", "import lexo_missing_dependency as np", 1)
	err := s.selfTest(t.Context())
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

func TestCloseReapsOfflineWorker(t *testing.T) {
	s := serviceWithPython(t)
	if err := s.start(false); err != nil {
		t.Fatal(err)
	}
	cmd := s.proc
	s.Close()
	if cmd.ProcessState == nil || s.proc != nil {
		t.Fatal("offline worker not reaped")
	}
	if _, err := s.request(t.Context(), "speech", "Hello", 1, true); err == nil || s.proc != nil {
		t.Fatal("worker restarted after shutdown")
	}
}

func TestIdleWorkerReleasesAndRestarts(t *testing.T) {
	s := serviceWithPython(t)
	original := worker
	t.Cleanup(func() { worker = original })
	worker = "import sys\nfor line in sys.stdin: print('{\"text\":\"OK\"}',flush=True)"
	for _, path := range []string{s.runtimePath("ready-v1"), s.path(s.speechModel)} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func() {
		t.Helper()
		if got, err := s.Translate(t.Context(), "hello", false); err != nil || got != "OK" {
			t.Fatal(got, err)
		}
	}
	run()
	s.gate <- struct{}{}
	cmd := s.proc
	scheduled := s.idle != nil
	s.releaseAfter(0)
	// Simulate a new session before the old callback can acquire the gate.
	s.releaseAfter(time.Minute)
	<-s.gate
	if !scheduled {
		t.Fatal("missing idle timer")
	}
	run()
	s.gate <- struct{}{}
	reused := cmd == s.proc
	s.releaseAfter(time.Millisecond)
	<-s.gate
	if !reused {
		t.Fatal("discarded a warm worker")
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		s.gate <- struct{}{}
		released := s.proc == nil && cmd.ProcessState != nil && s.idle == nil
		<-s.gate
		if released {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("idle worker not reaped")
		}
		time.Sleep(10 * time.Millisecond)
	}
	run()
}
