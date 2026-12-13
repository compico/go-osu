package replaycheck

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// Progress shows how far a long loop is. On a terminal it is one line that is
// redrawn (a bar, the counts, the time left); elsewhere it writes a line at
// every 10 percent, so a log stays short.
type Progress struct {
	w     io.Writer
	tty   bool
	label string
	begin time.Time
	last  time.Time
	step  int // the last 10 percent written when it is not a terminal
	width int
	now   func() time.Time
}

// NewProgress makes a progress display that writes to w. tty tells that w is a
// terminal that understands "\r" and the erase of the line.
func NewProgress(w io.Writer, tty bool, label string) *Progress {
	p := &Progress{w: w, tty: tty, label: label, width: 30, now: time.Now, step: -1}
	p.begin = p.now()
	return p
}

// Update shows done of total; status is a short text after the bar (counts).
func (p *Progress) Update(done, total int, status string) {
	if total <= 0 {
		return
	}
	now := p.now()
	if p.tty {
		// Redraw at most 10 times a second, but always the last one.
		if done < total && now.Sub(p.last) < 100*time.Millisecond {
			return
		}
		p.last = now
		fmt.Fprint(p.w, "\r\x1b[K"+p.line(done, total, status, now))
		return
	}
	if step := done * 10 / total; step != p.step {
		p.step = step
		fmt.Fprintln(p.w, p.line(done, total, status, now))
	}
}

// Done ends the line of the bar.
func (p *Progress) Done() {
	if p.tty {
		fmt.Fprint(p.w, "\r\x1b[K")
	}
}

func (p *Progress) line(done, total int, status string, now time.Time) string {
	filled := done * p.width / total
	bar := strings.Repeat("#", filled) + strings.Repeat("-", p.width-filled)
	s := fmt.Sprintf("%-6s [%s] %d/%d %3d%%", p.label, bar, done, total, done*100/total)
	if elapsed := now.Sub(p.begin); done > 0 && done < total && elapsed > 2*time.Second {
		left := time.Duration(float64(elapsed) / float64(done) * float64(total-done))
		s += " ~" + left.Round(time.Second).String() + " left"
	}
	if status != "" {
		s += " | " + status
	}
	return s
}
