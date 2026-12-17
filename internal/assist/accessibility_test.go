package assist

import (
	"strings"
	"testing"
	"unicode/utf16"
)

type editor struct {
	role, sub, text                                     string
	pos, selected                                       int64
	missingCount, invalidSubrole, lostFocus, unreadable bool
	ranges                                              [][2]int64
}

func (e *editor) Attribute(key string) (string, bool) {
	if key == "AXValue" {
		return e.text, true
	}
	if key == "AXRole" {
		return e.role, true
	}
	return e.sub, !e.invalidSubrole
}
func (e *editor) Selection() (int64, int64, bool) { return e.pos, e.selected, true }
func (e *editor) Length() (int64, bool) {
	return int64(len(utf16.Encode([]rune(e.text)))), !e.missingCount
}
func (e *editor) Range(start, n int64) (string, bool) {
	e.ranges = append(e.ranges, [2]int64{start, n})
	if e.unreadable {
		return "", false
	}
	return string(utf16.Decode(utf16.Encode([]rune(e.text))[start : start+n])), true
}
func (e *editor) StillFocused() bool { return !e.lostFocus }

func TestAXTyping(t *testing.T) {
	for _, e := range []*editor{{role: "AXTextArea"}, {role: "AXTextField", sub: "AXUnknown", missingCount: true}, {role: "AXComboBox", sub: "AXSearchField"}} {
		for _, c := range "confim" {
			e.text += string(c)
			e.pos++
			l, r, source := AXContext(e)
			if source != "AX" || l != e.text || r != "" {
				t.Fatal(e, source, l, r)
			}
		}
		if words := Suggest(e.text); len(words) == 0 || words[0].Text != "confirm" {
			t.Fatal(words)
		}
	}
}
func TestAXBoundaries(t *testing.T) {
	e := &editor{role: "AXTextArea", text: strings.Repeat("x", 150) + "🙂confi" + "m " + strings.Repeat("y", 120), pos: 157}
	l, r, status := AXContext(e)
	if status != "AX" || !strings.HasSuffix(l, "🙂confi") || !strings.HasPrefix(r, "m ") || len(e.ranges) != 2 || e.ranges[0] != [2]int64{61, 96} || e.ranges[1] != [2]int64{157, 64} {
		t.Fatal(l, r, status, e.ranges)
	}
}
func TestAXRejectsUnsafeReads(t *testing.T) {
	for _, e := range []*editor{{role: "AXTextField", sub: "AXSecureTextField"}, {role: "AXTextArea", invalidSubrole: true}, {role: "AXWebArea"}, {role: "AXTextField", selected: 2}, {role: "AXTextField", sub: "AXOther"}} {
		e.text, e.pos = "secret", 3
		l, r, status := AXContext(e)
		if l != "" || r != "" || len(e.ranges) > 0 || status == "" {
			t.Fatal(e, status)
		}
	}
	for _, e := range []*editor{{role: "AXTextField", lostFocus: true}, {role: "AXTextArea", unreadable: true}} {
		e.text, e.pos = "confim", 6
		l, r, status := AXContext(e)
		if l != "" || r != "" || status == "AX" {
			t.Fatal(e, status)
		}
	}
}

func TestAXShortFieldFallback(t *testing.T) {
	e := &editor{role: "AXTextField", text: "🙂confim", pos: 7, unreadable: true}
	l, r, status := AXContext(e)
	if l != "🙂confi" || r != "m" || status != "AX" {
		t.Fatal(l, r, status)
	}
	e.text += strings.Repeat("x", 64)
	if l, r, _ := AXContext(e); l != "" || r != "" {
		t.Fatal("read beyond right boundary")
	}
	e.text = "confim"
	e.pos = 6
	e.missingCount = true
	if l, r, _ := AXContext(e); l != "" || r != "" {
		t.Fatal("read without count")
	}
}
