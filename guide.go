//go:build windows || darwin

package main

import (
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wuxie0ne/english-learner/internal/assist"
	"github.com/wuxie0ne/english-learner/internal/model"
	"github.com/wuxie0ne/english-learner/internal/store"
	"regexp"
	"strings"
	"sync"
	"time"
)

type Guide struct {
	Pinned bool
	Hints  store.Hints
	TestID int
	LiveID int
}
type guideState struct {
	sync.Mutex
	view        Guide
	hovered     bool
	hoverEnd    time.Time
	allow       model.FollowRule
	epoch       int
	revision    int
	placedOn    string
	boost       string
	boostUntil  time.Time
	owner       uintptr
	sample      *Guide
	testUntil   time.Time
	sampleUntil time.Time
	testID      int
	painted     bool
	livePainted bool
	status      string
	matched     string
}

func (s *ShellService) Licenses() string                   { return assist.ECD + "\n" + assist.CMU }
func (s *ShellService) Suggestions(q string) []assist.Word { return assist.Suggest(q) }
func (s *ShellService) CurrentGuide() Guide {
	s.state.Lock()
	defer s.state.Unlock()
	if s.state.sample != nil {
		return *s.state.sample
	}
	return s.state.view
}

// Exercise the normal dictionary, history query, native window and WebView.
// Keep the user's pinned sentence separate and never insert a test record.
func (s *ShellService) TestGuide() error {
	h, err := s.db.Hints("confim", "", "")
	if err != nil {
		return fmt.Errorf("本地检索失败，%w", err)
	}
	if len(h.Words) == 0 {
		return errors.New("本地词典未返回测试词")
	}
	s.state.Lock()
	s.state.epoch++
	s.state.revision++
	s.state.testID = s.state.epoch
	s.state.testUntil = time.Now().Add(30 * time.Second)
	s.state.sampleUntil = time.Now().Add(6 * time.Second)
	s.state.status = "等待外部编辑框"
	s.state.matched = ""
	s.state.painted = false
	s.state.livePainted = false
	s.state.view.LiveID = 0
	s.state.sample = &Guide{Hints: h, TestID: s.state.testID}
	s.state.Unlock()
	s.renderGuide()
	return nil
}

func (s *ShellService) GuidePainted(id int) {
	s.state.Lock()
	defer s.state.Unlock()
	if id == s.state.testID && id != 0 {
		s.state.painted = true
	}
}

func (s *ShellService) GuideLivePainted(id int) {
	s.state.Lock()
	defer s.state.Unlock()
	if id == s.state.testID && id != 0 && s.state.matched != "" {
		s.state.livePainted = true
	}
}

// The system prompt is asynchronous. Never hold the guide lock while
// presenting it, and recheck the live authorization on each later read.
func (s *ShellService) GuidePermission() string {
	s.state.Lock()
	enabled := s.state.allow != nil
	s.state.Unlock()
	if !enabled {
		return ""
	}
	return guidePermission()
}

func (s *ShellService) ensureGuidePermission() {
	if s.GuidePermission() != "" {
		requestGuidePermission()
	}
}

func (s *ShellService) GuideTestStatus() string {
	s.state.Lock()
	defer s.state.Unlock()
	display := "等待悬浮窗渲染"
	if s.state.painted {
		display = "测试词已渲染"
	}
	if s.state.allow == nil {
		return display + " · 联想已关闭或暂停，请检查设置与托盘菜单"
	}
	if reason := guidePermission(); reason != "" {
		return display + " · " + reason
	}
	if s.state.matched != "" {
		if s.state.livePainted {
			return "外部输入联想已渲染 · " + s.state.matched
		}
		return "已读取外部输入，等待联想窗渲染 · " + s.state.matched
	}
	return display + " · " + s.state.status
}
func (s *ShellService) configure(list model.FollowRule) {
	s.state.Lock()
	s.state.sample = nil
	s.state.allow = list
	s.state.revision++
	s.state.epoch++
	s.state.view = Guide{}
	s.state.owner = 0
	s.state.boost = ""
	s.state.view.LiveID = 0
	s.state.livePainted = false
	s.state.matched = ""
	s.state.Unlock()
	s.ensureGuidePermission()
	s.renderGuide()
}

// The guide does not take focus. For translated text, track the window
// that actually regained focus after Input closed.
func (s *ShellService) rememberGuideOwner() {
	owner := guideOwner()
	s.state.Lock()
	defer s.state.Unlock()
	if s.state.boost != "" && s.state.owner == 0 {
		s.state.owner = owner
	}
}

func (s *ShellService) HoverGuide(inside bool) {
	s.state.Lock()
	defer s.state.Unlock()
	if s.state.hovered && !inside {
		s.state.hoverEnd = time.Now()
	}
	s.state.hovered = inside
}

func (s *ShellService) PinGuide(pinned bool) {
	s.state.Lock()
	if s.state.sample != nil {
		s.state.Unlock()
		return
	}
	s.state.view.Pinned = pinned
	s.state.epoch++
	if !pinned {
		// Reevaluate the current editor, including a now empty caret.
		s.state.revision++
	}
	s.state.Unlock()
	s.renderGuide()
}

func (s *ShellService) DismissGuide() {
	s.state.Lock()
	if s.state.sample != nil {
		s.state.sample = nil
	} else {
		s.state.view = Guide{}
		s.state.boost = ""
	}
	s.state.epoch++
	s.state.Unlock()
	s.renderGuide()
}
func (s *ShellService) ShowTranslation(id, source, text string) error {
	if err := s.db.Record(id, "translation", source, text, text); err != nil {
		return err
	}
	s.state.Lock()
	s.state.sample = nil
	s.state.boost = text
	s.state.boostUntil = time.Now().Add(time.Minute)
	s.state.owner = 0
	s.state.view = Guide{Pinned: s.state.view.Pinned, Hints: store.Hints{Lines: []string{text}}}
	s.state.revision++
	s.state.epoch++
	s.state.Unlock()
	s.renderGuide()
	return nil
}

// Fixed viewport: header, three candidate rows and padding in logical pixels.
const guideHeight = 144

func (s *ShellService) renderGuide() {
	application.InvokeSync(func() {
		v := s.CurrentGuide()
		if len(v.Hints.Lines)+len(v.Hints.Words) == 0 {
			s.HoverGuide(false)
			hideGuide(s.guide)
			s.guide.DispatchWailsEvent(&application.CustomEvent{Name: "guide:changed"})
			return
		}
		visible := s.guide.IsVisible()
		if !visible || v.TestID != 0 || s.state.placedOn == "" {
			var screen *application.Screen
			if v.TestID == 0 && v.Hints.Left != "" && len(s.app.Screen.GetAll()) > 1 {
				editor := capture()
				screen = editor.screen()
				editor.release()
			}
			if screen == nil {
				screen, _ = s.workspace.GetScreen()
			}
			if screen != nil && (s.state.placedOn != screen.ID || v.TestID != 0) {
				a := screen.WorkArea
				w, h := min(470, a.Width), min(guideHeight, a.Height)
				s.guide.SetBounds(application.Rect{X: a.X + min(12, a.Width-w), Y: a.Y + max(0, a.Height-24-h), Width: w, Height: h})
				s.state.placedOn = screen.ID
			}
		}
		// A visible window can still be on a different virtual desktop.
		if !followDesktop(s.guide, nil) || !visible {
			present(s.guide)
		}
		s.guide.DispatchWailsEvent(&application.CustomEvent{Name: "guide:changed"})
	})
}

var leftWords = regexp.MustCompile("[A-Za-z ,’'-]*$")
var rightWords = regexp.MustCompile("^[A-Za-z ,’'-]*")

func (s *ShellService) follow(done <-chan struct{}) {
	_ = assist.Suggest("hello")
	const active = 85 * time.Millisecond
	timer := time.NewTimer(active)
	interval := active
	unchanged := 0
	defer timer.Stop()
	var oldL, oldR string
	var oldRevision int
	var last time.Time
	for {
		timer.Reset(interval)
		select {
		case <-done:
			return
		case <-timer.C:
		}
		// Schedule the next poll after the previous one so a slow editor
		// cannot cause a continuous queue of accessibility requests.
		s.state.Lock()
		testing := time.Now().Before(s.state.testUntil)
		pinned := s.state.view.Pinned
		if s.state.sample != nil && time.Now().After(s.state.sampleUntil) {
			s.state.sample = nil
			s.state.Unlock()
			s.renderGuide()
			continue
		}
		lostOwner := false
		if s.state.boost != "" && !pinned && s.state.owner != 0 {
			current := guideOwner()
			lostOwner = current != 0 && current != s.state.owner
		}
		hovered, hoverEnd := s.state.hovered, s.state.hoverEnd
		if s.state.boost != "" && (lostOwner || (!hovered && !time.Now().Before(s.state.boostUntil))) {
			s.state.boost = ""
			s.state.owner = 0
			if !pinned {
				s.state.view.Hints = store.Hints{}
			}
			s.state.revision++
			s.state.epoch++
			s.state.Unlock()
			s.renderGuide()
			continue
		}
		revision := s.state.revision
		previous := s.state.view.Hints.Lines
		list, epoch, boost := s.state.allow, s.state.epoch, s.state.boost
		s.state.Unlock()
		if list == nil {
			interval = 300 * time.Millisecond
			unchanged = 0
			oldL = ""
			oldR = ""
			continue
		}
		changed := revision != oldRevision
		if changed {
			// A test or configuration change must re-evaluate even unchanged text.
			// DismissGuide intentionally suppresses the old suggestion until input changes.
			oldL, oldR = "", ""
			oldRevision = revision
			unchanged = 0
		}
		left, right, status := readCaret(list)
		left, right = leftWords.FindString(left), rightWords.FindString(right)
		if testing && status != "" {
			s.state.Lock()
			if epoch == s.state.epoch && (left == "" && right == "" || left != oldL || right != oldR) {
				s.state.status = status
				if (status == "TextPattern" || status == "TextPattern2" || status == "AX") && left == "" {
					s.state.status += " · 已找到光标，请在光标前输入至少两个英文字母"
				}
			}
			s.state.Unlock()
		}
		if strings.TrimSpace(left) == "" && boost == "" {
			right = ""
		}
		interval = active
		if !changed && oldL == left && oldR == right {
			unchanged++
			if unchanged >= 24 && !testing {
				interval = 200 * time.Millisecond
			}
			if pinned || hovered || last.IsZero() || time.Since(last) < 8*time.Second || time.Since(hoverEnd) < 8*time.Second || boost != "" {
				continue
			}
			last = time.Time{}
			left = ""
			right = ""
		} else {
			unchanged = 0
			oldL, oldR = left, right
			last = time.Now()
		}
		if pinned && strings.TrimSpace(left+right) == "" {
			continue
		}
		h, err := s.db.Hints(left, right, boost, previous...)
		if pinned && err == nil && len(h.Words)+len(h.Lines) == 0 {
			continue
		}
		if err != nil {
			s.state.Lock()
			if testing {
				s.state.status = "本地历史检索失败"
			}
			s.state.Unlock()
			oldL, oldR = "", ""
			continue
		}
		s.state.Lock()
		if s.state.epoch != epoch {
			s.state.Unlock()
			continue
		}
		s.state.view.LiveID = 0
		if testing && left != "" {
			s.state.status = fmt.Sprintf("%s · 词典 %d 条，例句 %d 条", status, len(h.Words), len(h.Lines))
			if len(h.Words)+len(h.Lines) > 0 {
				s.state.matched = s.state.status
				s.state.view.LiveID = s.state.testID
				s.state.sample = nil
			}
		}
		s.state.view.Hints = h
		s.state.Unlock()
		s.renderGuide()
	}
}
