package model

import "testing"

func TestAlignment(t *testing.T) {
	a := Analysis{Kind: "sentence", Text: "I can read.", Meaning: "我会读", Parts: []Pair{{"I", "我"}, {"can read.", "会读"}}}
	outer := Span{0, 2, 0, "core", "句子"}
	a.Chunks = []Span{outer, {1, 2, 1, "nested", "内层"}}
	if !a.Valid(a.Text) || a.Valid("changed") {
		t.Fatal("alignment")
	}
	for _, chunks := range [][]Span{{{0, 3, 0, "modifier", ""}}, {outer, outer}, {{1, 2, 1, "nested", ""}}, {{-1, 1, 0, "core", ""}}} {
		a.Chunks = chunks
		if a.Valid(a.Text) {
			t.Fatal(chunks)
		}
	}
	word := Analysis{Kind: "word", Text: "knight", Meaning: "骑士", IPA: "naɪt", Syllables: []string{"knight"}, Phonics: []Phoneme{{"k", "", "silent"}, {"n", "n", "consonant"}, {"igh", "aɪ", "vowel"}, {"t", "t", "consonant"}}}
	if !word.Valid(word.Text) {
		t.Fatal("phonics")
	}
	word.Phonics = word.Phonics[1:]
	if word.Valid(word.Text) {
		t.Fatal("missing silent letter")
	}
}
