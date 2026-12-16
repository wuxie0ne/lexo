package offline

import (
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Keep subprocess output bounded. Read only after Cmd.Wait has drained stderr.
type outputTail []byte

func (b *outputTail) Write(p []byte) (int, error) {
	const limit = 64 << 10
	n := len(p)
	if n >= limit {
		*b = append((*b)[:0], p[n-limit:]...)
	} else {
		if excess := len(*b) + n - limit; excess > 0 {
			*b = (*b)[:copy(*b, (*b)[excess:])]
		}
		*b = append(*b, p...)
	}
	return n, nil
}

var (
	credentials = regexp.MustCompile(`(?i)(https?://)[^/\s]+@`)
	query       = regexp.MustCompile(`(?i)(https?://[^?\s]+)\?[^\s]+`)
	secrets     = regexp.MustCompile(`(?i)\b(authorization|api[_-]?key|token|password)\s*[:=]\s*[^\r\n]+`)
	ansi        = regexp.MustCompile("\x1b\\[[0-9;]*m")
)

func cleanDiagnostic(s string) string {
	s = ansi.ReplaceAllString(strings.ToValidUTF8(s, "�"), "")
	s = credentials.ReplaceAllString(s, "${1}***@")
	s = query.ReplaceAllString(s, "${1}?[redacted]")
	return secrets.ReplaceAllString(s, "${1}=***")
}

func summary(s string) string {
	text := []rune(strings.Join(strings.Fields(cleanDiagnostic(s)), " "))
	if len(text) > 220 {
		return string(text[:219]) + "…"
	}
	return string(text)
}

func (s *Service) LogPath() string { return s.path("install-error.txt") }

// Only failed installs write a report. The previous report survives app restarts.
func (s *Service) failure(mode sourceMode, stage string, err error, details outputTail) (string, bool) {
	report := fmt.Sprintf("Lexo · %s · %s/%s · %s\n%s失败\n%v\n\n%s\n",
		time.Now().Format(time.RFC3339), runtime.GOOS, runtime.GOARCH, mode, stage, err, details)
	msg := stage + "失败，" + summary(err.Error())
	if e := os.WriteFile(s.LogPath(), []byte(cleanDiagnostic(report)), 0600); e != nil {
		return msg + "。无法保存错误日志，" + summary(e.Error()), false
	}
	return msg + "。可打开错误日志查看详情。", true
}
