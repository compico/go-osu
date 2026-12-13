package replaycheck

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestProgressLines(t *testing.T) {
	var b bytes.Buffer
	p := NewProgress(&b, false, "check")
	for i := 1; i <= 100; i++ {
		p.Update(i, 100, "ok 5")
	}
	p.Done()
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if len(lines) != 11 { // 0..10 steps of 10 percent
		t.Fatalf("%d lines:\n%s", len(lines), b.String())
	}
	if !strings.Contains(lines[len(lines)-1], "100/100 100%") || !strings.Contains(lines[len(lines)-1], "| ok 5") {
		t.Fatal(lines[len(lines)-1])
	}
	if strings.Contains(b.String(), "\r") {
		t.Fatal("no redraw outside a terminal")
	}
}

func TestProgressTerminal(t *testing.T) {
	var b bytes.Buffer
	p := NewProgress(&b, true, "scan")
	now := time.Unix(1000, 0)
	p.now = func() time.Time { return now }
	p.begin = now
	p.Update(1, 10, "") // drawn: the first
	p.Update(2, 10, "") // too soon: not drawn
	now = now.Add(10 * time.Second)
	p.Update(5, 10, "skip 2")
	p.Update(10, 10, "") // the last is always drawn
	out := b.String()
	if n := strings.Count(out, "\r\x1b[K"); n != 3 {
		t.Fatalf("%d redraws: %q", n, out)
	}
	if !strings.Contains(out, "5/10  50%") || !strings.Contains(out, "~10s left") || !strings.Contains(out, "| skip 2") {
		t.Fatalf("%q", out)
	}
	b.Reset()
	p.Done()
	if b.String() != "\r\x1b[K" {
		t.Fatalf("%q", b.String())
	}
}
