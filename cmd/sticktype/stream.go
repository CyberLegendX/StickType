package main

import "time"

const reportTimeout = 250 * time.Millisecond

// Each tick needs the newest coordinates plus the edges of short taps.
// Keeping a fixed budget prevents a noisy device building up work indefinitely.
type mouseStream struct {
	frames   [16]Pad
	count    int
	overflow bool
}

func (s *mouseStream) push(p Pad) {

	if s.count > 0 {
		last := &s.frames[s.count-1]
		same := p.Buttons == last.Buttons && p.FullTouch == last.FullTouch
		for i, c := range p.Contacts {
			prev := last.Contacts[i]
			if prev.Down != c.Down || (c.Down && prev.ID != c.ID) {
				same = false
			}
		}
		if same {
			*last = p
			return
		}
	}
	if s.count == len(s.frames) {
		s.overflow = true
		return
	}
	s.frames[s.count] = p
	s.count++
}

type outputBudget struct {
	start   time.Time
	actions int
}

func (b *outputBudget) allow(now time.Time) bool {
	if now.Sub(b.start) >= time.Second {
		b.start = now
		b.actions = 0
	}
	b.actions++
	return b.actions <= 60
}
