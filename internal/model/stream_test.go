package model

import (
	"strings"
	"testing"
)

func TestSingleTranslationStream(t *testing.T) {
	const chunk = "data: {\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n"
	part := ""
	emit := func(v string) { part = v }
	if _, err := readStream(strings.NewReader(chunk), emit); err == nil {
		t.Fatal("accepted interrupted response")
	}
	v, err := readStream(strings.NewReader(chunk+"data: [DONE]\n"), emit)
	if v != "Hello" || v != part || err != nil {
		t.Fatal(v, part, err)
	}
}
