package main

import (
	"testing"
	"time"
)

func TestMouseStreamBurst(t *testing.T) {
	var s mouseStream
	now := time.Now()
	for i := 0; i < 100000; i++ {
		p := Pad{Axes: [4]float64{0, 0, float64(i) / 100000, 0}}
		if i >= 70000 && i < 70010 {
			p.Buttons = 1 << 7
		}
		s.push(p)
	}
	if s.overflow || s.count != 3 || s.frames[1].Buttons != 1<<7 || s.frames[2].Axes[2] != .99999 {
		t.Fatalf("lost button edges or motion: %+v", s)
	}
	var b outputBudget
	for i := 0; i < 60; i++ {
		if !b.allow(now) {
			t.Fatal("limit too early")
		}
	}
	if b.allow(now) || !b.allow(now.Add(time.Second)) {
		t.Fatal("bad action limit")
	}
}
