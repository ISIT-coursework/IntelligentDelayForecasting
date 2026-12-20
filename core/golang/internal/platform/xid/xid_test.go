package xid

import "testing"

func TestOrdered(t *testing.T) {
	g := V7{}
	a := g.New()
	for range 10000 {
		b := g.New()
		parsed, e := Parse(b.String())
		if e != nil || parsed != b || a.String() >= b.String() || b[6]>>4 != 7 {
			t.Fatal(a, b, e)
		}
		a = b
	}
}
