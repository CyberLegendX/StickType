package main

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestLayouts(t *testing.T) {
	c := defaultConfig()
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	for _, ch := range "abcdefghijklmnopqrstuvwxyz" {
		if strings.Count(strings.Join(c.Rings[:], ""), string(ch)) != 1 {
			t.Fatal(ch)
		}
	}
}
func TestReports(t *testing.T) {
	for _, v := range []struct{ size, id, offset, buttons int }{{64, 1, 1, 8}, {10, 1, 1, 5}, {78, 1, 1, 5}, {78, 49, 2, 9}} {
		b := make([]byte, v.size)
		b[0] = byte(v.id)
		copy(b[v.offset:], []byte{128, 0, 255, 128})
		b[v.buttons] = 0x21
		b[v.buttons+1] = 0x21
		b[v.buttons+2] = 4
		p, ok := decode(b)
		want := uint32(1<<1 | 1<<4 | 1<<9 | 3<<15)
		if v.buttons != 5 {
			want |= 1 << 14
		}
		if !ok || p.Buttons != want || p.Axes[1] != -1 || p.Axes[2] != 1 {
			t.Fatal(v, p, want)
		}
		b[v.buttons] = 8
		b[v.buttons+1] = 0
		b[v.buttons+2] = 0
		idx := v.offset + 4
		if v.buttons == 5 {
			idx = 8
		}
		b[idx+1] = 200
		p, _ = decode(b)
		if p.Buttons != 1<<7 {
			t.Fatal("analog trigger", p)
		}
	}
	for i := 0; i < 10; i++ {
		if _, ok := decode(make([]byte, i)); ok {
			t.Fatal(i)
		}
	}
}
func TestThreshold(t *testing.T) {
	var s Stick
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi / 4
		x, y := math.Sin(a), -math.Cos(a)
		s.step(0, 0, .75)
		if s.step(x*.4, y*.4, .75) || s.Sector != i {
			t.Fatal(i)
		}
		if !s.step(x, y, .75) || s.step(x, y, .75) || s.step(y, x, .75) {
			t.Fatal(i)
		}
	}
}
func TestHotkeys(t *testing.T) {
	var r resolver
	r.setup(defaultConfig().Maps[0])
	var got []string
	for _, mask := range []uint32{2, 34, 32, 36, 32, 0, 2, 0} {
		for _, e := range r.step(mask) {
			if e.Down {
				got = append(got, e.Action)
			}
		}
	}
	if !reflect.DeepEqual(got, []string{"Ctrl+V", "Ctrl+Z", "Space"}) {
		t.Fatal(got)
	}
}

func TestQuickShortcutsInBothModes(t *testing.T) {
	for _, m := range defaultConfig().Maps {
		var r resolver
		r.setup(m)
		for _, s := range []struct {
			inputs []uint32
			want   string
		}{
			{[]uint32{1 << 8, 0}, "Win+Space"}, {[]uint32{1 << 5, 0}, "Ctrl+C"}, {[]uint32{1 << 13, 1 << 13, 0}, "Win+PrintScreen"},
			{[]uint32{1 << 9, 3 << 8, 3 << 8, 1 << 8, 0}, nativeAction},
			{[]uint32{1 << 8, 3 << 8, 1 << 9, 0}, nativeAction},
			{[]uint32{1 << 5, 1<<5 | 2, 1 << 5, 0}, "Ctrl+V"}, {[]uint32{1 << 8, 1<<8 | 2, 2, 0}, "Alt+Tab"},
		} {
			var got []string
			for _, b := range s.inputs {
				for _, evt := range r.step(b) {
					if evt.Down {
						got = append(got, evt.Action)
					}
				}
			}
			if !reflect.DeepEqual(got, []string{s.want}) {
				t.Fatal(s, got)
			}
		}
	}
	for _, s := range []string{"Win+Print", "Win+PrtSc", "Win+PrintScreen", "win+prtscn"} {
		keys, e := keycodes(s)
		if e != nil || !reflect.DeepEqual(keys, []uint16{91, 44}) {
			t.Fatal(s, keys, e)
		}
	}
}
func TestShortcutMigration(t *testing.T) {
	c := defaultConfig()
	c.ShortcutRevision = 0
	for _, m := range c.Maps {
		delete(m, chord(5))
		delete(m, chord(13))
		m[chord(8, 9)] = "Ctrl+F"
	}
	c.Maps[1][chord(13)] = "Ctrl+S"
	c.upgradeShortcuts()
	if c.Maps[0][chord(5)] != "Ctrl+C" || c.Maps[0][chord(13)] != "Win+PrintScreen" || c.Maps[1][chord(13)] != "Ctrl+S" || c.Maps[1][chord(8, 9)] != "Ctrl+F" || c.Maps[1][chord(10, 11)] != nativeAction {
		t.Fatal(c.Maps)
	}
	delete(c.Maps[1], chord(5))
	c.upgradeShortcuts()
	if _, assigned := c.Maps[1][chord(5)]; assigned {
		t.Fatal("deleted shortcut returned")
	}
}
