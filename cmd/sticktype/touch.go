package main

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"math"
	"time"
)

type contact struct {
	Down bool
	ID   byte
	X, Y int
}

const (
	TapGesture = iota
	HoldGesture
	TwoTapGesture
	SwipeLeft
	SwipeRight
	SwipeUp
	SwipeDown
	gestureCount
)

var gestureNames = [gestureCount]string{"单指轻点", "单指长触", "双指轻点", "向左滑", "向右滑", "向上滑", "向下滑"}

const (
	LetterFeedback = iota
	ModeFeedback
	GestureFeedback
	ButtonFeedback
	feedbackCount
)

var feedbackNames = [feedbackCount]string{"摇杆出字", "切换模式", "触控手势", "按键动作"}

type Pulse struct{ Left, Right, Millis, Count int }
type TouchSettings struct {
	Enabled                               bool
	SwipePercent, SlopPercent, HoldMillis int
	Actions                               [2][gestureCount]string
}
type HapticSettings struct {
	Enabled bool
	Events  [feedbackCount]Pulse
}

func defaultTouch() TouchSettings {
	return TouchSettings{true, 18, 4, 480, [2][gestureCount]string{{"Space", "Backspace", "Mode", "Minus", "Equals", "Up", "Down"}, {"MouseLeft", "MouseRight", "MouseMiddle", "Alt+Left", "Alt+Right", "WheelUp", "WheelDown"}}}
}
func defaultHaptics() HapticSettings {
	return HapticSettings{true, [feedbackCount]Pulse{{12, 28, 45, 1}, {45, 32, 75, 2}, {18, 40, 55, 1}, {0, 0, 40, 1}}}
}
func (p Pulse) validate() error {
	if p.Left < 0 || p.Left > 100 || p.Right < 0 || p.Right > 100 || p.Millis < 15 || p.Millis > 500 || p.Count < 1 || p.Count > 3 {
		return fmt.Errorf("左右强度范围为 0–100%%，每次时长为 15–500 毫秒，次数为 1–3")
	}
	return nil
}
func (c TouchSettings) validate() error {
	if c.SlopPercent < 1 || c.SlopPercent > 10 || c.SwipePercent < 5 || c.SwipePercent > 60 || c.SwipePercent <= c.SlopPercent {
		return fmt.Errorf("轻点容差为 1–10%%，滑动距离为 5–60%%，且须大于容差")
	}
	if c.HoldMillis < 180 || c.HoldMillis > 1500 {
		return fmt.Errorf("长触时间范围为 180–1500 毫秒")
	}
	for i, mode := range c.Actions {
		for j, a := range mode {
			if a != "" {
				if e := validAction(a); e != nil {
					return fmt.Errorf("%s的%s映射：%w", []string{"打字模式", "鼠标模式"}[i], gestureNames[j], e)
				}
			}
		}
	}
	return nil
}

type fingerTrack struct {
	start, last contact
	travel      float64
}
type gestureTracker struct {
	started                 time.Time
	tracks                  [2]fingerTrack
	count                   int
	simultaneous, cancelled bool
}

func displacement(a, b contact) (float64, float64) {
	return float64(b.X-a.X) * 100 / 1919, float64(b.Y-a.Y) * 100 / 1079
}

// Recognize at lift-off so mechanical clicks and multi-finger contacts win over a pending tap.
func (g *gestureTracker) step(points [2]contact, click bool, at time.Time, c TouchSettings) int {
	active := 0
	for _, p := range points {
		if !p.Down {
			continue
		}
		active++
		if g.count == 0 {
			g.started = at
		}
		i := 0
		for i < g.count && g.tracks[i].start.ID != p.ID {
			i++
		}
		if i == len(g.tracks) {
			g.cancelled = true
			continue
		}
		if i == g.count {
			g.tracks[i].start = p
			g.count++
		}
		tr := &g.tracks[i]
		tr.last = p
		dx, dy := displacement(tr.start, p)
		tr.travel = math.Max(tr.travel, math.Hypot(dx, dy))
	}
	if active == 2 {
		g.simultaneous = true
	}
	if g.count == 0 {
		return -1
	}
	g.cancelled = g.cancelled || click
	if active > 0 {
		return -1
	}
	result := -1
	if !g.cancelled {
		held := at.Sub(g.started) >= time.Duration(c.HoldMillis)*time.Millisecond
		f := g.tracks[0]
		dx, dy := displacement(f.start, f.last)
		switch {
		case g.count == 2:
			if g.simultaneous && !held && math.Max(f.travel, g.tracks[1].travel) <= float64(c.SlopPercent) {
				result = TwoTapGesture
			}
		case f.travel <= float64(c.SlopPercent):
			result = TapGesture
			if held {
				result = HoldGesture
			}
		case math.Abs(dx) >= float64(c.SwipePercent) && math.Abs(dx) >= 1.25*math.Abs(dy):
			result = SwipeRight
			if dx < 0 {
				result = SwipeLeft
			}
		case math.Abs(dy) >= float64(c.SwipePercent) && math.Abs(dy) >= 1.25*math.Abs(dx):
			result = SwipeDown
			if dy < 0 {
				result = SwipeUp
			}
		}
	}
	*g = gestureTracker{}
	return result
}

// Standard DualSense compatible vibration output. Only the two motor controls are selected.
func motorReport(bt bool, seq byte, left, right int) []byte {
	n, offset := 48, 1
	if bt {
		n, offset = 78, 3
	}
	b := make([]byte, n)
	b[0] = 2
	if bt {
		b[0], b[1], b[2] = 0x31, (seq&15)<<4, 0x10
	}
	b[offset] = 3
	b[offset+2], b[offset+3] = byte((right*255+50)/100), byte((left*255+50)/100)
	if bt {
		crc := crc32.Update(0, crc32.IEEETable, []byte{0xa2})
		binary.LittleEndian.PutUint32(b[74:], crc32.Update(crc, crc32.IEEETable, b[:74]))
	}
	return b
}
