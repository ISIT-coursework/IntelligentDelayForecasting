package domain

import "testing"

func TestVersions(t *testing.T) {
	for _, c := range []struct {
		s, a string
		ok   bool
	}{{"indexed", "publish", true}, {"published", "withdraw", true}, {"index_failed", "retry", true}, {"index_failed", "reject", true}, {"indexed", "reject", true}, {"indexing", "publish", false}, {"withdrawn", "publish", false}, {"published", "reject", false}, {"rejected", "retry", false}} {
		if Allowed(c.s, c.a) != c.ok {
			t.Fatal(c)
		}
	}
	for _, c := range []struct {
		f, b string
		ok   bool
	}{{"pdf", "abc", false}, {"pdf", "%PDF-1.7", true}, {"xml", "<a/>", true}, {"xml", "<!DOCTYPE a><a/>", false}, {"xml", "<a>", false}, {"docx", "not zip", false}, {"markdown", "текст", true}} {
		if Signature(c.f, []byte(c.b)) != c.ok {
			t.Fatal(c)
		}
	}
}
