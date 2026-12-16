package main

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
)

func TestBothTouchSlotsAndTransports(t *testing.T) {
	for _, x := range []struct{ n, id, base int }{{64, 1, 33}, {78, 49, 34}} {
		b := make([]byte, x.n)
		b[0] = byte(x.id)
		copy(b[x.base:], []byte{0x35, 0x7f, 0x77, 0x43, 0xff, 0, 0, 0})
		p, ok := decode(b)
		if !ok || !p.FullTouch || p.Contacts[0] != (contact{true, 53, 1919, 1079}) || p.Contacts[1].Down {
			t.Fatal(x, p)
		}
	}
	for _, n := range []int{10, 78} {
		b := make([]byte, n)
		b[0] = 1
		p, _ := decode(b)
		if p.FullTouch {
			t.Fatal("simple report has no contacts")
		}
	}
}
func (g *gestureTracker) step(points [2]contact, click bool, at time.Time, c TouchSettings) int {
	p := Pad{Contacts: points}
	if click {
		p.Buttons = 1 << 13
	}
	return g.process(p, at, c, 0).gesture
}
func TestLiftGestures(t *testing.T) {
	a := contact{true, 1, 950, 500}
	b := contact{true, 2, 1200, 600}
	c := defaultTouch()
	for _, v := range []struct{ dx, dy, ms, want int }{{0, 0, 90, TapGesture}, {4, -3, 600, HoldGesture}, {500, 0, 180, SwipeRight}, {-400, 8, 200, SwipeLeft}, {0, 400, 250, SwipeDown}, {0, -300, 250, SwipeUp}, {300, 169, 150, -1}, {120, 0, 200, -1}} {
		var g gestureTracker
		n := time.Now()
		g.step([2]contact{a}, false, n, c)
		end := a
		end.X += v.dx
		end.Y += v.dy
		g.step([2]contact{end}, false, n, c)
		if got := g.step([2]contact{}, false, n.Add(time.Duration(v.ms)*time.Millisecond), c); got != v.want {
			t.Fatal(v, got)
		}
	}
	for _, click := range []bool{true, false} {
		var g gestureTracker
		n := time.Now()
		g.step([2]contact{a}, false, n, c)
		g.step([2]contact{a, b}, click, n, c)
		g.step([2]contact{{}, b}, false, n, c)
		want := TwoTapGesture
		if click {
			want = -1
		}
		if k := g.step([2]contact{}, false, n, c); k != want {
			t.Fatal(click, k)
		}
		if g.step([2]contact{}, false, n, c) != -1 {
			t.Fatal("repeated")
		}
	}
	var g gestureTracker
	n := time.Now()
	g.step([2]contact{a}, false, n, c)
	g.step([2]contact{b}, false, n, c)
	if g.step([2]contact{}, false, n, c) != -1 {
		t.Fatal("contact replacement")
	}
	c.SwipePercent = 45
	g.step([2]contact{a}, false, n, c)
	a.X += 500
	g.step([2]contact{a}, false, n, c)
	if g.step([2]contact{}, false, n, c) != -1 {
		t.Fatal("custom threshold")
	}
}
func TestDualSenseOutputReports(t *testing.T) {
	b := motorReport(true, 21, 20, 80)
	if len(b) != 78 || !bytes.Equal(b[:7], []byte{49, 80, 16, 3, 0, 204, 51}) || binary.LittleEndian.Uint32(b[74:]) != 0xa01265e6 {
		t.Fatalf("BT report %x", b)
	}
	b = motorReport(false, 10, 100, 0)
	if len(b) != 48 || !bytes.Equal(b[:5], []byte{2, 3, 0, 0, 255}) {
		t.Fatalf("USB report %x", b)
	}
}
func TestMotorTimingAndStop(t *testing.T) {
	writes := make(chan [2]int, 32)
	s := newMotorSession(func(l, r int) error { writes <- [2]int{l, r}; return nil }, func() {})
	want := func(l, r int) {
		t.Helper()
		select {
		case v := <-writes:
			if v != [2]int{l, r} {
				t.Fatal(v)
			}
		case <-time.After(time.Second):
			t.Fatal("timed out")
		}
	}
	s.send(motorRequest{Pulse: Pulse{20, 90, 20, 2}})
	want(20, 90)
	want(0, 0)
	want(20, 90)
	want(0, 0)
	s.send(motorRequest{Pulse: Pulse{5, 6, 500, 2}})
	want(5, 6)
	s.send(motorRequest{})
	want(0, 0)
	s.send(motorRequest{Pulse: Pulse{7, 8, 500, 1}})
	want(7, 8)
	close(s.quit)
	<-s.done
	want(0, 0)
}
