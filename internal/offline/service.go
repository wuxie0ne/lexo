// Package offline manages an optional local worker. Inference uses only private
// pipes, never a shared localhost port, a cloud credential or an external daemon.
package offline

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

//go:embed worker.py
var worker string

type Status struct {
	Installed, Busy  bool
	Message, LogPath string
}
type Service struct {
	root         string
	speechModel  string
	mu           sync.Mutex
	busy, failed bool
	message      string
	cancel       context.CancelFunc
	closed       bool
	activeCancel context.CancelFunc
	installing   sync.WaitGroup
	gate         chan struct{}
	idle         *time.Timer // protected by gate, like proc and its pipes
	proc         *exec.Cmd
	input        io.WriteCloser
	reader       *json.Decoder
	stderr       outputTail
}

// macOS pins ONNX Runtime 1.23.2, which lacks the INT8 model's ConvInteger kernel.
func speechModelFor(goos string) string {
	if goos == "darwin" {
		return "kokoro-v1.0.fp16.onnx"
	}
	return "kokoro-v1.0.int8.onnx"
}

func New(root string) *Service {
	return &Service{root: root, speechModel: speechModelFor(runtime.GOOS), gate: make(chan struct{}, 1)}
}

func (s *Service) path(p ...string) string { return filepath.Join(s.root, filepath.Join(p...)) }

// Keep installed x64 environments intact. Both architectures share pinned models.
func (s *Service) runtimePath(parts ...string) string {
	if runtime.GOOS == "windows" && runtime.GOARCH == "arm64" {
		return filepath.Join(s.root, "arm64", filepath.Join(parts...))
	}
	return s.path(parts...)
}
func (s *Service) python() string {
	if runtime.GOOS == "windows" {
		return s.runtimePath(".venv", "Scripts", "python.exe")
	}
	return s.runtimePath(".venv", "bin", "python")
}
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, a := os.Stat(s.runtimePath("ready-v1"))
	_, b := os.Stat(s.python())
	_, modelErr := os.Stat(s.path(s.speechModel))
	st := Status{Installed: a == nil && b == nil && modelErr == nil, Busy: s.busy, Message: s.message}
	if !s.busy && (s.message == "" || s.failed) {
		if info, err := os.Stat(s.LogPath()); err == nil && info.Mode().IsRegular() {
			st.LogPath = s.LogPath()
		}
	}
	return st
}
func (s *Service) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	if s.activeCancel != nil {
		s.activeCancel()
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	s.installing.Wait()
	s.gate <- struct{}{}
	s.stop()
	<-s.gate
}
func (s *Service) cancelIdle() {
	if s.idle != nil {
		s.idle.Stop()
		s.idle = nil
	}
}

// Keep models warm for consecutive requests, then release the Python process.
// An expired callback may already be waiting behind a newer request.
func (s *Service) releaseAfter(delay time.Duration) {
	s.cancelIdle()
	var timer *time.Timer
	timer = time.AfterFunc(delay, func() {
		s.gate <- struct{}{}
		defer func() { <-s.gate }()
		if s.idle == timer {
			s.stop()
		}
	})
	s.idle = timer
}

func (s *Service) stop() error {
	s.cancelIdle()
	if s.proc == nil {
		return nil
	}
	s.input.Close()
	s.proc.Process.Kill()
	err := s.proc.Wait()
	s.proc = nil
	s.reader = nil
	s.input = nil
	return err
}
func (s *Service) start(probe bool) error {
	if s.proc != nil {
		return nil
	}
	args := []string{"-I", "-X", "utf8", "-u"}
	if probe {
		args = append(args, "-X", "faulthandler")
	}
	cmd := exec.Command(s.python(), append(args, "-c", worker, s.root, s.speechModel)...)
	hide(cmd)
	cmd.Dir = s.root
	if probe {
		cmd.Stderr = &s.stderr
	}
	w, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	r, err := cmd.StdoutPipe()
	if err != nil {
		w.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		if probe {
			return fmt.Errorf("Python 启动失败，%w", err)
		}
		return errors.New("离线服务启动失败，请检查安装")
	}
	s.input = w
	s.reader = json.NewDecoder(r)
	s.proc = cmd
	return nil
}

type result struct {
	Text, Error string
	PCM         []byte
}

func (s *Service) request(ctx context.Context, task, text string, rate float64, probe bool) (result, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	select {
	case s.gate <- struct{}{}:
	case <-ctx.Done():
		return result{}, ctx.Err()
	}
	defer func() { <-s.gate }()
	s.mu.Lock()
	closed := s.closed
	s.activeCancel = cancel
	defer func() { s.mu.Lock(); s.activeCancel = nil; s.mu.Unlock() }()
	s.mu.Unlock()
	st := s.Status()
	if closed || !probe && (!st.Installed || st.Busy) {
		return result{}, errors.New("请先完成内置离线服务安装")
	}
	if err := s.start(probe); err != nil {
		return result{}, err
	}
	s.cancelIdle()
	if !probe {
		defer func() {
			if s.proc != nil {
				s.releaseAfter(5 * time.Minute)
			}
		}()
	}
	var v result
	done := make(chan error, 1)
	go func() {
		err := json.NewEncoder(s.input).Encode(map[string]any{"task": task, "text": text, "rate": rate, "probe": probe})
		if err == nil {
			err = s.reader.Decode(&v)
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			exit := s.stop()
			if probe {
				if exit != nil {
					if detail := strings.TrimSpace(string(s.stderr)); detail != "" {
						return result{}, fmt.Errorf("Python 异常退出（%v），%s（%w）", exit, detail[strings.LastIndex(detail, "\n")+1:], err)
					}
					return result{}, fmt.Errorf("Python 异常退出（%v），%w", exit, err)
				}
				return result{}, fmt.Errorf("读取 Python 响应失败，%w", err)
			}
			return result{}, errors.New("内置服务异常退出")
		}
	case <-ctx.Done():
		s.proc.Process.Kill()
		<-done
		s.stop()
		if probe && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return result{}, fmt.Errorf("等待本机推理超时（%s），%w", task, ctx.Err())
		}
		return result{}, ctx.Err()
	}
	if probe {
		if v.Error != "" {
			return result{}, errors.New(v.Error)
		}
		if task == "speech" && len(v.PCM) == 0 {
			return result{}, errors.New("未生成音频")
		}
		if task != "speech" && strings.TrimSpace(v.Text) == "" {
			return result{}, errors.New("译文为空")
		}
	}
	if v.Error != "" || v.Text == "" && len(v.PCM) == 0 {
		return result{}, errors.New("离线处理失败，请检查模型或缩短文本")
	}
	return v, nil
}
func (s *Service) Translate(ctx context.Context, text string, toEnglish bool) (string, error) {
	pair := "en-zh"
	if toEnglish {
		pair = "zh-en"
	}
	v, err := s.request(ctx, pair, text, 1, false)
	return v.Text, err
}
func (s *Service) Speak(ctx context.Context, text string, rate float64) ([]byte, error) {
	v, err := s.request(ctx, "speech", text, rate, false)
	return v.PCM, err
}
