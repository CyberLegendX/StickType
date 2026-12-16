package main

import (
	"encoding/binary"
	"encoding/json"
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
	TwoHold
	TwoLeft
	TwoRight
	TwoUp
	TwoDown
	PinchIn
	PinchOut
	ExtendedTap
	ExtendedLeft
	ExtendedRight
	ExtendedUp
	ExtendedDown
	gestureCount
)

var gestureNames = [gestureCount]string{"单指轻点", "单指长触", "双指轻点", "向左滑", "向右滑", "向上滑", "向下滑",
	"双指长触", "双指左滑", "双指右滑", "双指上滑", "双指下滑", "双指捏合", "双指张开",
	"扩展轻点", "扩展左滑", "扩展右滑", "扩展上滑", "扩展下滑"}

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
	Pointer                               [2]bool
	PointerSpeed                          int
	ScrollStep                            int
	Dwell                                 bool
	Enabled                               bool
	SwipePercent, SlopPercent, HoldMillis int
	Actions                               [2][gestureCount]string
}
type HapticSettings struct {
	Enabled bool
	Events  [feedbackCount]Pulse
}

func defaultTouch() TouchSettings {
	c := TouchSettings{Enabled: true, Pointer: [2]bool{false, true}, PointerSpeed: 100, ScrollStep: 6, Dwell: true, SwipePercent: 18, SlopPercent: 4, HoldMillis: 480}
	c.Actions[0] = [gestureCount]string{"Space", "Backspace", "Mode", "Minus", "Equals", "Up", "Down"}
	c.Actions[1] = [gestureCount]string{"MouseLeft", "MouseRight", "MouseRight", "Alt+Left", "Alt+Right", "WheelUp", "WheelDown"}
	for i := range c.Actions {
		copy(c.Actions[i][TwoHold:], []string{
			"MouseMiddle", "WheelLeft", "WheelRight", "WheelUp", "WheelDown", "ZoomOut", "ZoomIn",
			"Win+S", "Alt+Shift+Tab", "Alt+Tab", "Win+Tab", "Win+D",
		})
	}
	return c
}

// Read the original seven entries verbatim, including explicitly cleared bindings.
// Decode each row as a slice so JSON cannot zero out newly added defaults.
func (c *TouchSettings) UnmarshalJSON(data []byte) error {
	type plain TouchSettings
	defaults := defaultTouch()
	v := struct {
		*plain
		Actions [2][]string
		Pointer *[2]bool
	}{plain: (*plain)(&defaults)}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	if v.Pointer == nil {
		defaults.Pointer = [2]bool{}
	} else {
		defaults.Pointer = *v.Pointer
	}
	for i, row := range v.Actions {
		copy(defaults.Actions[i][:], row)
	}
	*c = defaults
	return nil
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
	if c.PointerSpeed < 20 || c.PointerSpeed > 300 || c.ScrollStep < 2 || c.ScrollStep > 25 {
		return fmt.Errorf("指针速度范围为 20–300%%，滚动步长为 2–25%%")
	}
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

const extendedButton = 1 << 4 // L1

type gestureTracker struct {
	started                                                          time.Time
	tracks                                                           [2]fingerTrack
	count                                                            int
	cancelled, moving, pairEnded, latched, extended, modified, fired bool
	pairStart, lastMovement                                          time.Time
	dwellBlocked                                                     bool
	baseX, baseY, baseSpan                                           float64
	axis                                                             int
	cursorX, cursorY                                                 int
}

func displacement(a, b contact) (float64, float64) {
	return float64(b.X-a.X) * 100 / 1919, float64(b.Y-a.Y) * 100 / 1079
}
func scrollAction(s string) bool {
	switch s {
	case "WheelUp", "WheelDown", "WheelLeft", "WheelRight", "ZoomIn", "ZoomOut":
		return true
	}
	return false
}

type touchResult struct {
	gesture int
	dx, dy  int
	first   bool
}

// Keep a stable identity even when the controller exchanges the two touch slots.
func (g *gestureTracker) update(points [2]contact, at time.Time) int {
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
		if i == len(g.tracks) || p.X > 1919 || p.Y > 1079 {
			g.cancelled = true
			continue
		}
		if i == g.count {
			g.tracks[i].start = p
			g.count++
		}
		f := &g.tracks[i]
		f.last = p
		dx, dy := displacement(f.start, p)
		f.travel = math.Max(f.travel, math.Hypot(dx, dy))
	}
	if active == 2 && g.count != 2 {
		g.cancelled = true
	}
	return active
}
func (g *gestureTracker) finish(at time.Time, c TouchSettings, pointer bool) int {
	if g.cancelled || g.moving || g.axis != 0 || g.count == 0 {
		return -1
	}
	hold := time.Duration(c.HoldMillis) * time.Millisecond
	f := g.tracks[0]
	if g.count == 2 {
		if g.pairStart.IsZero() || math.Max(f.travel, g.tracks[1].travel) > float64(c.SlopPercent) {
			return -1
		}
		if g.modified {
			return ExtendedTap
		}
		if at.Sub(g.pairStart) >= hold {
			return TwoHold
		}
		return TwoTapGesture
	}
	if f.travel <= float64(c.SlopPercent) {
		if at.Sub(g.started) >= hold {
			return HoldGesture
		}
		return TapGesture
	}
	if pointer {
		return -1
	}
	dx, dy := displacement(f.start, f.last)
	if math.Abs(dx) >= float64(c.SwipePercent) && math.Abs(dx) >= 1.25*math.Abs(dy) {
		if dx < 0 {
			return SwipeLeft
		}
		return SwipeRight
	}
	if math.Abs(dy) >= float64(c.SwipePercent) && math.Abs(dy) >= 1.25*math.Abs(dx) {
		if dy < 0 {
			return SwipeUp
		}
		return SwipeDown
	}
	return -1
}

func (g *gestureTracker) pair(at time.Time, c TouchSettings, mode int, modifier bool) int {
	a, b := g.tracks[0].last, g.tracks[1].last
	x, y := float64(a.X+b.X)/2, float64(a.Y+b.Y)/2
	span := math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y))
	if g.pairStart.IsZero() {
		g.pairStart = at
		g.baseX, g.baseY, g.baseSpan = x, y, span
		g.extended, g.modified = modifier, modifier
		return -1
	}
	if g.latched {
		return -1
	}
	dx, dy, ds := x-g.baseX, y-g.baseY, span-g.baseSpan
	if g.axis == 0 {
		if modifier {
			g.extended, g.modified = true, true
		}
		if c.Dwell && !g.dwellBlocked && at.Sub(g.pairStart) >= time.Duration(c.HoldMillis)*time.Millisecond {
			g.extended = true
		}
		if math.Max(g.tracks[0].travel, g.tracks[1].travel) > float64(c.SlopPercent) {
			g.dwellBlocked = true
		}
		// A large scroll step must not raise the activation threshold for a shortcut.
		minPan := float64(min(c.SwipePercent, c.ScrollStep)) * 10.79
		// Commit to one axis for the stroke. A moving midpoint distinguishes a pan from a pinch.
		switch {
		case !g.extended && math.Abs(ds) > 1.5*math.Hypot(dx, dy) && math.Abs(ds) >= float64(c.ScrollStep)*10.79:
			g.axis = 3
		case math.Abs(dx) >= 1.2*math.Abs(dy) && math.Abs(dx) >= minPan:
			g.axis = 1
		case math.Abs(dy) >= 1.2*math.Abs(dx) && math.Abs(dy) >= minPan:
			g.axis = 2
		default:
			return -1
		}
	}
	distance, negative, positive := dx, TwoLeft, TwoRight
	switch g.axis {
	case 2:
		distance, negative, positive = dy, TwoUp, TwoDown
	case 3:
		distance, negative, positive = ds, PinchIn, PinchOut
	}
	if g.extended {
		negative += ExtendedLeft - TwoLeft
		positive += ExtendedLeft - TwoLeft
	}
	k := positive
	if distance < 0 {
		k = negative
	}
	repeating := scrollAction(c.Actions[mode][k])
	threshold := float64(c.ScrollStep) * 10.79
	if !repeating && g.axis != 3 {
		threshold = float64(c.SwipePercent) * 10.79
	}
	if math.Abs(distance) < threshold {
		return -1
	}
	if repeating && at.Sub(g.lastMovement) < 35*time.Millisecond {
		return -1
	}
	g.lastMovement = at
	if !repeating {
		g.latched = true
	}
	switch g.axis {
	case 1:
		g.baseX = x
	case 2:
		g.baseY = y
	case 3:
		g.baseSpan = span
	}
	return k
}

func (g *gestureTracker) process(p Pad, at time.Time, c TouchSettings, mode int) touchResult {
	result := touchResult{gesture: -1}
	pointer := c.Pointer[mode]
	active := g.update(p.Contacts, at)
	g.cancelled = g.cancelled || p.Buttons&(1<<13) != 0
	if active == 0 {
		if c.Enabled {
			result.gesture = g.finish(at, c, pointer)
			result.first = result.gesture >= 0
		}
		*g = gestureTracker{}
		return result
	}
	if g.cancelled {
		return result
	}
	if g.count == 2 {
		if active == 1 {
			g.pairEnded = true
		} else if g.pairEnded {
			// A second landing before both contacts lift is not a two-finger tap.
			g.cancelled = true
		}
		if !c.Enabled || g.pairEnded {
			return result
		}
		result.gesture = g.pair(at, c, mode, p.Buttons&extendedButton != 0)
		if result.gesture >= 0 {
			result.first = !g.fired
			g.fired = true
		}
		return result
	}
	if !pointer {
		return result
	}
	f := g.tracks[0]
	dx, dy := f.last.X-f.start.X, f.last.Y-f.start.Y
	if !g.moving {
		// Reject landing jitter, then use relative motion until all contacts lift.
		if math.Hypot(float64(dx), float64(dy)) < 12 {
			return result
		}
		g.moving = true
	}
	x, y := dx*c.PointerSpeed/100, dy*c.PointerSpeed/100
	result.dx, result.dy = x-g.cursorX, y-g.cursorY
	g.cursorX, g.cursorY = x, y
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
