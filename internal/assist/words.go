package assist

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
)

//go:embed core.tsv.gz
var data []byte

//go:embed CMU-LICENSE
var CMU string

//go:embed ECDICT-LICENSE
var ECD string

type Word struct {
	Text, Meaning, IPA, Phones, Base string
	// Text stays folded for history scoring and deduplication.
	Spelling string
}

var gloss = map[string]string{"confirm": "确认；证实", "verify": "核实；验证", "ensure": "确保", "acknowledge": "承认；确认收到", "resolve": "解决；决定", "configure": "配置；设置", "issue": "问题；议题；发行", "make sure": "确保；确认"}

type dictionary struct {
	list  []Word
	exact map[string]int
	index map[string][]int
}

func skeleton(s string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune("aeiou", r) {
			return -1
		}
		return r
	}, s)
}

var dict = sync.OnceValue(func() *dictionary {
	d := &dictionary{exact: map[string]int{}, index: map[string][]int{}}
	add := func(k string, i int) { d.index[k] = append(d.index[k], i) }
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	defer r.Close()
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		p := strings.Split(sc.Text(), "\t")
		if len(p) != 5 {
			continue
		}
		w := strings.ToLower(p[0])
		i := len(d.list)
		if g := gloss[w]; g != "" {
			p[1] = g + "；" + p[1]
		}
		d.list = append(d.list, Word{Text: w, Meaning: p[1], IPA: p[2], Phones: p[4], Base: w, Spelling: p[0]})
		d.exact[w] = i
		for _, x := range strings.Split(p[3], "/") {
			k, v, _ := strings.Cut(x, ":")
			v = strings.ToLower(v)
			if v != "" && strings.Contains("dp3is", k) {
				if _, ok := d.exact[v]; !ok {
					d.exact[v] = i
				}
			}
		}
		for j := 1; j <= min(3, len(w)); j++ {
			add(w[:j], i)
		}
		if strings.Contains(w, " ") {
			continue
		}
		add("#"+skeleton(w), i)
		for j := 1; j < len(w); j++ {
			add("~"+w[j-1:j+1], i)
		}
		seen := map[rune]bool{}
		for _, c := range p[1] {
			if unicode.Is(unicode.Han, c) && !seen[c] {
				add(string(c), i)
				seen[c] = true
			}
		}
	}
	if sc.Err() != nil {
		panic(sc.Err())
	}
	return d
})

func Exact(q string) (Word, bool) {
	q = strings.ToLower(strings.TrimSpace(q))
	d := dict()
	i, ok := d.exact[q]
	if !ok {
		return Word{}, false
	}
	w := d.list[i]
	if w.Text != q {
		w.Spelling = q
	}
	w.Text = q
	return w, true
}

// Distance to a possibly unfinished word, allowing adjacent transpositions.
func distance(a, b string) int {
	var prev, row, next [36]int
	b = b[:min(len(b), len(a)+3)]
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		next[0] = i
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			next[j] = min(row[j]+1, next[j-1]+1, row[j-1]+c)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				next[j] = min(next[j], prev[j-2]+1)
			}
		}
		prev, row = row, next
	}
	best := len(a)
	for j := 1; j <= len(b); j++ {
		best = min(best, row[j])
	}
	return best
}

var common = map[string]string{"cud": "could", "nite": "night", "enuf": "enough", "becos": "because", "langwage": "language", "mesage": "message", "difrent": "different", "recieve": "receive"}

func Suggest(q string) []Word {
	q = strings.ToLower(strings.TrimSpace(q))
	out := []Word{}
	if q == "" || len(q) > 32 {
		return out
	}
	d := dict()
	if w, ok := Exact(q); ok {
		out = append(out, w)
	}
	if v, ok := common[q]; ok {
		if w, ok := Exact(v); ok {
			out = append(out, w)
		}
	}
	// An exact word can still be the prefix of the next keystroke.
	const limit = 3
	type hit struct{ i, score int }
	var hits []hit
	if strings.ContainsFunc(q, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		q = strings.TrimLeftFunc(q, func(r rune) bool { return !unicode.Is(unicode.Han, r) })
		for _, i := range d.index[string([]rune(q)[0])] {
			if pos := strings.Index(d.list[i].Meaning, q); pos >= 0 {
				hits = append(hits, hit{i, min(4, pos/8)})
			}
		}
	} else {
		for _, i := range d.index[q[:min(len(q), 3)]] {
			if d.list[i].Text != q && strings.HasPrefix(d.list[i].Text, q) {
				hits = append(hits, hit{i, 0})
				if len(out)+len(hits) >= limit {
					break
				}
			}
		}
		if len(q) >= 3 && len(out)+len(hits) < limit {
			counts := map[int]int{}
			for j := 1; j < len(q); j++ {
				for _, i := range d.index["~"+q[j-1:j+1]] {
					counts[i]++
				}
			}
			for _, i := range d.index["#"+q] {
				counts[i] += len(q)
			}
			maxDistance := 1
			if len(q) >= 5 {
				maxDistance++
			}
			if len(q) >= 9 {
				maxDistance++
			}
			for i, n := range counts {
				w := d.list[i].Text
				if n < max(1, len(q)-1-maxDistance*2) || strings.HasPrefix(w, q) {
					continue
				}
				dist := distance(q, w)
				if skeleton(w) == q {
					dist = 1
				}
				if dist <= maxDistance {
					hits = append(hits, hit{i, 12*dist + min(6, max(0, len(w)-len(q))) + min(5, i/4000)})
				}
			}
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		return a.score < b.score || a.score == b.score && a.i < b.i
	})
	for _, h := range hits {
		w := d.list[h.i]
		if slices.ContainsFunc(out, func(v Word) bool { return v.Text == w.Text }) {
			continue
		}
		out = append(out, w)
		if len(out) == limit {
			break
		}
	}
	return out
}
