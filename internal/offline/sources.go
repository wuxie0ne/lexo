package offline

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

const (
	nju       = "https://mirror.nju.edu.cn"
	njuPython = nju + "/github-release/astral-sh/python-build-standalone"
	njuIndex  = nju + "/pypi/web/simple"
)

type sourceMode string

const (
	auto     sourceMode = "auto"
	mirror   sourceMode = "mirror"
	official sourceMode = "official"
)

func (m sourceMode) try(ctx context.Context, action func(bool) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m == official {
		return action(false)
	}
	if m != mirror && m != auto {
		return errors.New("未知下载方式")
	}
	err := action(true)
	if err == nil || m == mirror || ctx.Err() != nil {
		return err
	}
	return action(false)
}

// Only rewrite URLs from the embedded, checksum-pinned manifest.
func mirrorURL(url string) (string, string) {
	if path, ok := strings.CutPrefix(url, "https://files.pythonhosted.org/packages/"); ok {
		return nju + "/pypi/web/packages/" + path, "南京大学"
	}
	if rest, ok := strings.CutPrefix(url, "https://huggingface.co/Xenova/opus-mt-"); ok {
		pair, rev, ok := strings.Cut(rest, "/resolve/")
		_, path, found := strings.Cut(rev, "/")
		if ok && found && (pair == "zh-en" || pair == "en-zh") {
			return "https://modelscope.cn/models/Xenova/opus-mt-" + pair + "/resolve/master/" + path, "ModelScope"
		}
	}
	if strings.HasPrefix(url, "https://github.com/thewh1teagle/kokoro-onnx/releases/download/") {
		return "https://gh-proxy.com/" + url, "gh-proxy.com"
	}
	return "", ""
}

func (m sourceMode) mirrors(raw string) []string {
	if m != mirror && m != auto {
		return nil
	}
	primary, name := mirrorURL(raw)
	switch name {
	case "南京大学":
		path := strings.TrimPrefix(raw, "https://files.pythonhosted.org")
		return []string{primary, "https://pypi.tuna.tsinghua.edu.cn" + path, "https://mirrors.ustc.edu.cn/pypi" + path, "https://mirrors.aliyun.com/pypi" + path}
	case "gh-proxy.com":
		return []string{primary, "https://gh-proxy.org/" + raw, "https://hk.gh-proxy.com/" + raw, "https://cdn.gh-proxy.com/" + raw}
	case "ModelScope":
		repo, file, ok := strings.Cut(strings.TrimPrefix(primary, "https://modelscope.cn/models/"), "/resolve/master/")
		if ok {
			urls := []string{primary}
			// HF Mirror can redirect to the upstream Hugging Face domain.
			if m == auto {
				urls = append(urls, strings.Replace(raw, "https://huggingface.co/", "https://hf-mirror.com/", 1))
			}
			return append(urls, "https://www.modelscope.cn/api/v1/models/"+repo+"/repo?Revision=master&FilePath="+url.QueryEscape(file))
		}
	}
	return nil
}

func (s *Service) download(ctx context.Context, m sourceMode, label, path string, r resource) error {
	attempt := func(name string, urls ...string) error {
		msg := label + " · " + name
		s.progress(msg)
		src := r
		src.URL = urls[0]
		return fetch(ctx, path, src, func(done, rate int64) {
			speed := fmt.Sprintf("%.0f KiB/s", float64(rate)/1024)
			if rate >= 1<<20 {
				speed = fmt.Sprintf("%.1f MiB/s", float64(rate)/(1<<20))
			}
			s.progress(fmt.Sprintf("%s · %.1f MiB · %s", msg, float64(done)/(1<<20), speed))
		}, urls[1:]...)
	}
	return m.try(ctx, func(useMirror bool) error {
		if !useMirror {
			if m == auto {
				return attempt("回退到官方源", r.URL)
			}
			return attempt("官方源", r.URL)
		}
		urls := m.mirrors(r.URL)
		if len(urls) == 0 {
			return errors.New("缺少镜像")
		}
		if r.Size >= parallelThreshold && len(urls) > 1 {
			err := attempt("多源加速", urls...)
			// The pool already tried alternate routes on connection failures.
			// Isolate bad content or incompatible range responses by retrying individually.
			if ctx.Err() != nil || (!errors.Is(err, errIntegrity) && !errors.Is(err, errRange)) {
				return err
			}
		}
		var err error
		for _, raw := range urls {
			u, _ := url.Parse(raw)
			err = attempt(u.Hostname(), raw)
			if err == nil || ctx.Err() != nil {
				return err
			}
		}
		return err
	})
}

// uv reads several environment variables even in --no-config mode.
// Keep unrelated settings (including system proxies and certificate paths).
func (s *Service) uvEnv(useMirror bool) []string {
	var env []string
	for _, item := range os.Environ() {
		k, _, _ := strings.Cut(item, "=")
		switch strings.ToUpper(k) {
		case "UV_CONCURRENT_DOWNLOADS", "UV_DEFAULT_INDEX", "UV_INDEX", "UV_INDEX_URL", "UV_EXTRA_INDEX_URL", "UV_FIND_LINKS", "UV_NO_INDEX", "UV_PYTHON_INSTALL_MIRROR", "UV_PYTHON_DOWNLOADS_JSON_URL", "UV_PYTHON_INSTALL_DIR", "UV_CACHE_DIR", "UV_NO_CONFIG":
			continue
		}
		env = append(env, item)
	}
	env = append(env, "UV_PYTHON_INSTALL_DIR="+s.runtimePath("python"), "UV_CACHE_DIR="+s.runtimePath("cache"), "UV_NO_CONFIG=1", "UV_CONCURRENT_DOWNLOADS=1")
	if useMirror {
		return append(env, "UV_PYTHON_INSTALL_MIRROR="+njuPython, "UV_DEFAULT_INDEX="+njuIndex)
	}
	return append(env, "UV_DEFAULT_INDEX=https://pypi.org/simple")
}
