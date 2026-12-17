package offline

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

//go:embed assets.json *.txt
var resources embed.FS

type resource struct {
	URL, Hash string
	Size      int64
}

func (s *Service) modelAssets() (map[string]resource, error) {
	manifest, err := resources.ReadFile("assets.json")
	if err != nil {
		return nil, err
	}
	var assets map[string]resource
	if err := json.Unmarshal(manifest, &assets); err != nil {
		return nil, err
	}
	if _, ok := assets[s.speechModel]; !ok {
		return nil, fmt.Errorf("缺少语音模型配置 %s", s.speechModel)
	}
	for name := range assets {
		if strings.HasPrefix(name, "kokoro-") && name != s.speechModel {
			delete(assets, name)
		}
	}
	return assets, nil
}

var wheels = map[string]resource{
	"darwin/arm64":  {"https://files.pythonhosted.org/packages/03/31/eaf2a50ef5d8a1f82ba4f3563735f38f080ff3fdf34760e27a1df5d8a409/uv-0.13.13-py3-none-macosx_11_0_arm64.whl", "c2fb77e3002ee32e993f964a0f5edb2df289bf4e20ca0cc4f0b82e0668910c02", 14883579},
	"windows/arm64": {"https://files.pythonhosted.org/packages/d1/c1/6c34f305d24ad902bf4307b00d1002205dbd08f59fc04dbe82ddd705b229/uv-0.13.13-py3-none-win_arm64.whl", "126fb0b32079248bd3973834a04600d1c36e9c4dc7b8f8234922f604bb602caa", 16000942},
	"windows/amd64": {"https://files.pythonhosted.org/packages/59/e9/646732e4df8bf1bae092fc6ec6ba7342e761765e21be7abc9407d55d7212/uv-0.13.13-py3-none-win_amd64.whl", "1ea07f3b99c765389a9373b132d221da89fe592571a10c561a7f0571c5a2292f", 15827532},
}

func valid(path, hash string) bool {
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return e == nil && fmt.Sprintf("%x", h.Sum(nil)) == hash
}

func (s *Service) progress(msg string) { s.mu.Lock(); s.message = msg; s.mu.Unlock() }
func (s *Service) Install(source string) error {
	mode := sourceMode(source)
	if mode != mirror && mode != auto && mode != official {
		return errors.New("未知下载方式")
	}
	s.mu.Lock()
	if s.busy || s.closed {
		s.mu.Unlock()
		return errors.New("服务正在安装或关闭")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.installing.Add(1)
	s.busy = true
	s.failed = false
	s.message = "准备安装"
	s.cancel = cancel
	s.mu.Unlock()
	go func() {
		defer s.installing.Done()
		var details outputTail
		err := s.setup(ctx, mode, &details)
		s.mu.Lock()
		if ctx.Err() != nil {
			s.message = "安装已取消，可稍后继续"
		} else if err != nil {
			s.message, s.failed = s.failure(mode, s.message, err, details)
		} else {
			s.message = "已安装，翻译和朗读自检通过"
		}
		s.busy = false
		s.cancel = nil
		s.mu.Unlock()
		cancel()
	}()
	return nil
}
func (s *Service) setup(ctx context.Context, mode sourceMode, details *outputTail) error {
	s.gate <- struct{}{}
	s.stop()
	s.stderr = nil
	<-s.gate
	if err := os.MkdirAll(s.runtimePath(), 0700); err != nil {
		return err
	}
	// Keep an existing, working installation selectable after a cancelled check.
	defer func() {
		s.gate <- struct{}{}
		s.stop()
		if len(s.stderr) > 0 {
			fmt.Fprintf(details, "Python stderr\n%s\n", s.stderr)
		}
		s.stderr = nil
		<-s.gate
	}()

	bootstrap, ok := wheels[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return errors.New("不支持此系统架构")
	}
	wheel := s.runtimePath("uv.whl")
	if err := s.download(ctx, mode, "下载并校验运行环境", wheel, bootstrap); err != nil {
		return err
	}
	s.progress("解压 uv 安装包")
	z, err := zip.OpenReader(wheel)
	if err != nil {
		return err
	}
	defer z.Close()
	name, lock := "uv", "aarch64-apple-darwin.txt"
	if runtime.GOOS == "windows" {
		name = "uv.exe"
		lock = "windows.txt"
	}
	uv := s.runtimePath(name)
	found := false
	for _, f := range z.File {
		if !strings.HasSuffix(f.Name, "/scripts/"+name) {
			continue
		}
		src, e := f.Open()
		if e != nil {
			return e
		}
		body, e := io.ReadAll(src)
		src.Close()
		if e != nil {
			return e
		}
		if err = os.WriteFile(uv, body, 0700); err != nil {
			return err
		}
		found = true
		break
	}
	if !found {
		return errors.New("uv missing")
	}
	run := func(label string, args ...string) error {
		return mode.try(ctx, func(useMirror bool) error {
			name := "官方源"
			if useMirror {
				name = "南京大学"
			} else if mode == auto {
				name = "回退到官方源"
			}
			s.progress(label + " · " + name)
			cmd := exec.CommandContext(ctx, uv, args...)
			hide(cmd)
			cmd.Dir = s.runtimePath()
			cmd.Env = s.uvEnv(useMirror)
			var output outputTail
			cmd.Stdout, cmd.Stderr = &output, &output
			if err := cmd.Run(); err != nil {
				fmt.Fprintf(details, "%s · %s · %v\n%s\n", label, name, err, output)
				text := strings.TrimSpace(string(output))
				if text != "" {
					return fmt.Errorf("uv %w，%s", err, text[strings.LastIndex(text, "\n")+1:])
				}
				return err
			}
			return nil
		})
	}
	if _, e := os.Stat(s.python()); e != nil {
		if err = run("安装独立 Python 3.11 环境", "venv", "--managed-python", "--python", "3.11", ".venv"); err != nil {
			return err
		}
	}
	deps, err := resources.ReadFile(lock)
	if err != nil {
		return err
	}
	if err = os.WriteFile(s.runtimePath("deps.txt"), deps, 0600); err != nil {
		return err
	}

	if err = run("安装离线推理组件", "pip", "install", "--python", s.python(), "--only-binary", ":all:", "--require-hashes", "-r", "deps.txt"); err != nil {
		return err
	}
	assets, err := s.modelAssets()
	if err != nil {
		return err
	}
	var keys []string
	for k := range assets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		label := fmt.Sprintf("下载并校验模型 %d/%d · %s", i+1, len(keys), filepath.Base(k))
		if err = s.download(ctx, mode, label, s.path(k), assets[k]); err != nil {
			return err
		}
	}
	return s.selfTest(ctx)
}

var installProbes = []struct{ task, text, label string }{
	{"zh-en", "请确认交付日期。", "中译英"},
	{"en-zh", "Please confirm the delivery date.", "英译中"},
	{"speech", "Hello", "英语朗读"},
}

func (s *Service) selfTest(ctx context.Context) error {
	for _, q := range installProbes {
		s.progress(q.label + "自检")
		if _, err := s.request(ctx, q.task, q.text, 1, true); err != nil {
			return err
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.progress("保存安装状态")
	return os.WriteFile(s.runtimePath("ready-v1"), []byte("1"), 0600)
}
