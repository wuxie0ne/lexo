package memo

import (
	"testing"
	"time"
)

func TestLimits(t *testing.T) {
	c := New(2, 6)
	a, b, d := Hash("a"), Hash("b"), Hash("d")
	c.Put(a, []byte("one"))
	c.Put(b, []byte("two"))
	e := c.entries[b]
	e.used = e.used.Add(-time.Minute)
	c.entries[b] = e
	c.Get(a)
	c.Put(d, []byte("new"))
	if c.Get(b) != nil || string(c.Get(a)) != "one" {
		t.Fatal("wrong eviction")
	}
	c.Put(d, []byte("larger"))
	if c.Get(a) != nil || c.size != 6 {
		t.Fatal("byte budget")
	}
	e = c.entries[d]
	e.expires = time.Now().Add(-time.Second)
	c.entries[d] = e
	if c.Get(d) != nil || c.size != 0 {
		t.Fatal("expired")
	}
}
