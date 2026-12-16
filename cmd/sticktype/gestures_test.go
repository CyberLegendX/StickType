package main

import (
	"encoding/json"
	"testing"
	"time"
)

func pairPad(dx, dy, spread int) Pad {
	return Pad{FullTouch: true, Contacts: [2]contact{
		{true, 3, 640 + dx - spread, 500 + dy},
		{true, 9, 1200 + dx + spread, 500 + dy},
	}}
}

func TestPairMovement(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct{ dx, dy, spread, want, extended int }{
		{-280, 0, 0, TwoLeft, ExtendedLeft}, {280, 0, 0, TwoRight, ExtendedRight},
		{0, -280, 0, TwoUp, ExtendedUp}, {0, 280, 0, TwoDown, ExtendedDown},
		{0, 0, -100, PinchIn, -1}, {0, 0, 100, PinchOut, -1},
	} {
		for _, style := range []string{"plain", "modifier", "dwell", "disabled-dwell"} {
			c := defaultTouch()
			g := gestureTracker{}
			p := pairPad(0, 0, 0)
			delta := 100 * time.Millisecond
			want := tc.want
			switch style {
			case "modifier":
				p.Buttons = 1 << 4
				want = tc.extended
			case "dwell":
				delta = time.Second
				want = tc.extended
			case "disabled-dwell":
				c.Dwell = false
				delta = time.Second
			}
			g.process(p, now, c, 1)
			q := pairPad(tc.dx, tc.dy, tc.spread)
			q.Contacts[0], q.Contacts[1] = q.Contacts[1], q.Contacts[0]
			r := g.process(q, now.Add(delta), c, 1)
			if r.gesture != want || r.dx != 0 || r.dy != 0 || r.first != (want >= 0) {
				t.Fatal(style, tc, r)
			}
			q.Contacts[0] = contact{}
			if r = g.process(q, now.Add(delta), c, 1); r != (touchResult{gesture: -1}) {
				t.Fatal("stray pointer", r)
			}
			if r = g.process(Pad{}, now.Add(delta), c, 1); r.gesture != -1 {
				t.Fatal("stray tap", r)
			}
		}
	}
}

func TestDualTaps(t *testing.T) {
	now := time.Now()
	c := defaultTouch()
	for _, tc := range []struct {
		btn            uint32
		duration, want int
	}{
		{0, 50, TwoTapGesture}, {0, 650, TwoHold}, {1 << 4, 50, ExtendedTap}, {1 << 13, 50, -1},
	} {
		g := gestureTracker{}
		p := pairPad(0, 0, 0)
		p.Buttons = tc.btn
		g.process(p, now, c, 1)
		end := now.Add(time.Duration(tc.duration) * time.Millisecond)
		g.process(p, end, c, 1)
		if got := g.process(Pad{}, end, c, 1).gesture; got != tc.want {
			t.Fatal(tc, got)
		}
	}
}
func TestGestureRepeatAndRemapping(t *testing.T) {
	c := defaultTouch()
	now := time.Now()
	for _, action := range []string{"WheelDown", "Ctrl+C", ""} {
		g := gestureTracker{}
		c.Actions[0][TwoDown] = action
		g.process(pairPad(0, 0, 0), now, c, 0)
		for i, dy := range []int{200, 300, 440} {
			r := g.process(pairPad(0, dy, 0), now.Add(time.Duration(i*20)*time.Millisecond), c, 0)
			if (r.gesture == TwoDown) != (i == 0 || i == 2 && action == "WheelDown") || r.first != (i == 0) {
				t.Fatal(i, action, r)
			}
		}
	}
}
func TestIndependentTouchPointer(t *testing.T) {
	now := time.Now()
	for _, enabled := range []bool{false, true} {
		for _, pointer := range []bool{false, true} {
			c := defaultTouch()
			c.Pointer[0], c.Enabled, c.PointerSpeed = pointer, enabled, 150
			g := gestureTracker{}
			p := pairPad(0, 0, 0)
			p.Contacts[1] = contact{}
			g.process(p, now, c, 0)
			p.Contacts[0].X += 400
			r := g.process(p, now, c, 0)
			if pointer && r.dx != 600 || !pointer && r.dx != 0 {
				t.Fatal(pointer, enabled, r)
			}
			r = g.process(Pad{}, now, c, 0)
			if (r.gesture == SwipeRight) != (enabled && !pointer) || r.gesture != -1 && r.gesture != SwipeRight {
				t.Fatal(pointer, enabled, r)
			}
			g.process(pairPad(0, 0, 0), now, c, 0)
			r = g.process(pairPad(0, -100, 0), now, c, 0)
			if (r.gesture == TwoUp) != enabled || r.dx != 0 || r.dy != 0 {
				t.Fatal(enabled, r)
			}
		}
	}
}
func TestTouchSettingsUpgrade(t *testing.T) {
	var cfg TouchSettings
	if err := json.Unmarshal([]byte(`{"Actions":[["","Ctrl+F","Enter","Tab","","Up","Down"],["Space","A","MouseMiddle"]],"Enabled":false,"HoldMillis":750}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Pointer != [2]bool{} || cfg.Enabled || cfg.HoldMillis != 750 || cfg.Actions[0][0] != "" || cfg.Actions[0][1] != "Ctrl+F" || cfg.Actions[1][2] != "MouseMiddle" || cfg.Actions[1][PinchOut] != "ZoomIn" || cfg.validate() != nil {
		t.Fatal(cfg)
	}
	cfg.Pointer = [2]bool{true, false}
	cfg.Actions[1][ExtendedDown] = ""
	b, err := json.Marshal(cfg)
	var loaded TouchSettings
	if err != nil || json.Unmarshal(b, &loaded) != nil || loaded != cfg {
		t.Fatal(loaded, err)
	}
}
func TestTouchCoalescing(t *testing.T) {
	var s mouseStream
	for i := 0; i < 1000; i++ {
		s.push(pairPad(0, i/3, 0))
	}
	s.push(Pad{FullTouch: true})
	if s.count != 3 || s.frames[0] != pairPad(0, 0, 0) || s.frames[1] != pairPad(0, 333, 0) || s.overflow {
		t.Fatal("lost short swipe", s.count)
	}
}
