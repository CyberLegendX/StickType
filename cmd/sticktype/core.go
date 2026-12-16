package main

import (
	"fmt"
	"math"
	"math/bits"
	"sort"
	"strconv"
	"strings"
)

var buttons = []string{"□", "×", "○", "△", "L1", "R1", "L2", "R2", "Create", "Options", "L3", "R3", "PS", "触摸板", "静音", "↑", "→", "↓", "←"}

type Pad struct {
	Axes      [4]float64
	Buttons   uint32
	FullTouch bool
	Contacts  [2]contact
}

func decode(b []byte) (p Pad, ok bool) {
	var axis, btn int
	switch {
	case len(b) == 64 && b[0] == 1:
		axis, btn = 1, 8
	case len(b) >= 78 && b[0] == 0x31:
		axis, btn = 2, 9
	case (len(b) == 10 || len(b) == 78) && b[0] == 1:
		axis, btn = 1, 5
	default:
		return
	}
	for i := range p.Axes {
		p.Axes[i] = (float64(b[axis+i]) - 127.5) / 127.5
	}
	p.FullTouch = btn != 5
	if p.FullTouch {
		for i := range p.Contacts {
			k := axis + 32 + 4*i
			p.Contacts[i] = contact{b[k]&128 == 0, b[k] & 127, int(b[k+1]) | int(b[k+2]&15)<<8, int(b[k+2]>>4) | int(b[k+3])<<4}
		}
	}
	special := b[btn+2] & 7
	trigs := axis + 4
	if btn == 5 {
		special &= 3
		trigs = 8
	} // Simple Bluetooth reports pack a counter above the touchpad bit.
	p.Buttons = uint32(b[btn]>>4) | uint32(b[btn+1])<<4 | uint32(special)<<12
	for i := 0; i < 2; i++ {
		if b[trigs+i] >= 128 {
			p.Buttons |= 1 << (6 + i)
		}
	}
	hats := [9]uint32{1, 3, 2, 6, 4, 12, 8, 9, 0}
	h := b[btn] & 15
	if h < 8 {
		p.Buttons |= hats[h] << 15
	}
	return p, true
}

type Display struct{ Window, Opacity, Overlay, Alpha int }

var defaultDisplay = Display{100, 100, 140, 94}

type Config struct {
	Display          Display
	ShortcutRevision int
	Threshold        int
	Speed            int
	Layer            int
	Rings            [4]string
	Maps             [2]map[string]string
	Touch            TouchSettings
	Haptics          HapticSettings
}

func chord(idx ...int) string {
	var m uint32
	for _, i := range idx {
		m |= 1 << i
	}
	return strconv.Itoa(int(m))
}
func defaultConfig() Config {
	c := Config{Display: defaultDisplay, Touch: defaultTouch(), Haptics: defaultHaptics(), Threshold: 75, Speed: 1100, Layer: 4, Rings: [4]string{"aiueongs", "hztlryjx", "bdfkpqwc", "mv012345"}}
	for i := 0; i < 2; i++ {
		m := map[string]string{chord(9): "Mode", chord(1): "Space", chord(2): "Backspace", chord(3): "Enter", chord(0): "Escape", chord(15): "Up", chord(16): "Right", chord(17): "Down", chord(18): "Left", chord(5, 0): "Ctrl+C", chord(5, 1): "Ctrl+V", chord(5, 2): "Ctrl+Z", chord(5, 3): "Ctrl+A", chord(8): "Win+Space"}
		c.Maps[i] = m
	}
	for i, b := range []int{18, 15, 16, 17} {
		c.Maps[0][chord(5, b)] = strconv.Itoa(i + 2)
	}
	c.Maps[0][chord(6)] = "Minus"
	c.Maps[0][chord(7)] = "Equals"
	c.Maps[1][chord(7)] = "MouseLeft"
	c.Maps[1][chord(6)] = "MouseRight"
	c.Maps[1][chord(15)] = "WheelUp"
	c.Maps[1][chord(17)] = "WheelDown"
	c.upgradeShortcuts()
	return c
}

const nativeAction = "切换纯手柄"

func (c *Config) upgradeShortcuts() {
	if c.ShortcutRevision != 0 {
		return
	}
	for mode, m := range c.Maps {
		if m == nil {
			continue
		}
		assign := func(action string, inputs ...int) bool {
			key := chord(inputs...)
			if _, occupied := m[key]; occupied {
				return false
			}
			if mode == 0 && len(inputs) == 1 && inputs[0] == c.Layer {
				return false
			}
			// Adding a prefix to an existing mouse button would turn a held drag into a click.
			if len(inputs) > 1 {
				for _, i := range inputs {
					switch m[chord(i)] {
					case "MouseLeft", "MouseRight", "MouseMiddle":
						return false
					}
				}
			}
			m[key] = action
			return true
		}
		assign("Ctrl+C", 5)
		assign("Win+PrintScreen", 13)
		assign("Alt+Tab", 8, 1)
		assign("Win+Shift+S", 8, 3)
		for _, v := range []struct {
			action string
			second int
		}{{"Win+Space", 0}, {"Win+PrintScreen", 11}} {
			present := false
			for _, a := range m {
				if strings.EqualFold(a, v.action) {
					present = true
					break
				}
			}
			if !present {
				assign(v.action, 8, v.second)
			}
		}
		if assign(nativeAction, 8, 9) || assign(nativeAction, 10, 11) {
			continue
		}
		// Scan other physical button pairs if the usual system and stick chords are taken.
		assigned := false
		for first := 0; first < 13 && !assigned; first++ {
			for second := first + 1; second <= 13; second++ {
				if assign(nativeAction, first, second) {
					assigned = true
					break
				}
			}
		}

	}
	c.ShortcutRevision = 1
}
func validButtonAction(s string) error {
	if s == nativeAction {
		return nil
	}
	return validAction(s)
}

var names = map[string]uint16{"PRINT": 44, "PRTSC": 44, "PRTSCN": 44, "PRINTSCREEN": 44, "CTRL": 17, "SHIFT": 16, "ALT": 18, "WIN": 91, "ENTER": 13, "SPACE": 32, "BACKSPACE": 8, "TAB": 9, "ESCAPE": 27, "DELETE": 46, "HOME": 36, "END": 35, "PAGEUP": 33, "PAGEDOWN": 34, "LEFT": 37, "UP": 38, "RIGHT": 39, "DOWN": 40, "INSERT": 45, "CAPSLOCK": 20, "MINUS": 189, "EQUALS": 187, "COMMA": 188, "PERIOD": 190, "SLASH": 191, "SEMICOLON": 186, "QUOTE": 222, "LBRACKET": 219, "RBRACKET": 221, "BACKSLASH": 220, "GRAVE": 192}

func keycodes(s string) ([]uint16, error) {
	var keys []uint16
	for _, k := range strings.Split(strings.ToUpper(s), "+") {
		k = strings.TrimSpace(k)
		v := names[k]
		if len(k) == 1 && ((k[0] >= 'A' && k[0] <= 'Z') || (k[0] >= '0' && k[0] <= '9')) {
			v = uint16(k[0])
		}
		if strings.HasPrefix(k, "F") {
			n, _ := strconv.Atoi(k[1:])
			if n >= 1 && n <= 24 {
				v = uint16(111 + n)
			}
		}
		if v == 0 {
			return nil, fmt.Errorf("无法识别按键 %q", k)
		}
		for _, old := range keys {
			if old == v {
				return nil, fmt.Errorf("组合中有重复的按键")
			}
		}
		keys = append(keys, v)
	}
	return keys, nil
}
func validAction(s string) error {
	switch s {
	case "Mode", "MouseLeft", "MouseRight", "MouseMiddle", "WheelUp", "WheelDown", "WheelLeft", "WheelRight", "ZoomIn", "ZoomOut":
		return nil
	}
	_, err := keycodes(s)
	return err
}
func (c Config) validate() error {
	d := c.Display
	if d.Window < 80 || d.Window > 160 || d.Opacity < 50 || d.Opacity > 100 || d.Overlay < 80 || d.Overlay > 220 || d.Alpha < 20 || d.Alpha > 100 {
		return fmt.Errorf("显示参数超出范围")
	}
	if e := c.Touch.validate(); e != nil {
		return e
	}
	for _, p := range c.Haptics.Events {
		if e := p.validate(); e != nil {
			return e
		}
	}
	if c.Threshold < 45 || c.Threshold > 98 || c.Speed < 100 || c.Speed > 4000 || c.Layer < 0 || c.Layer >= len(buttons) {
		return fmt.Errorf("阈值范围为 45–98，鼠标速度范围为 100–4000")
	}
	for _, r := range c.Rings {
		if len(r) != 8 {
			return fmt.Errorf("每圈需要 8 个字母或数字")
		}
		for _, ch := range r {
			if !(ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9') {
				return fmt.Errorf("字母圈仅支持 a–z 和 0–9")
			}
		}
	}
	for _, m := range c.Maps {
		if m == nil {
			return fmt.Errorf("缺少映射表")
		}
		for k, a := range m {
			n, e := strconv.Atoi(k)
			if e != nil || n <= 0 || n >= 1<<len(buttons) || strconv.Itoa(n) != k {
				return fmt.Errorf("无效的手柄组合")
			}
			if e := validButtonAction(a); e != nil {
				return e
			}
		}
	}
	return nil
}

type Stick struct {
	Latched bool
	Sector  int
	Radius  float64
}

func (s *Stick) step(x, y, threshold float64) bool {
	s.Radius = math.Hypot(x, y)
	if s.Radius < 0.20 {
		s.Latched = false
		s.Sector = -1
		return false
	}
	s.Sector = int(math.Floor(math.Atan2(x, -y)/(math.Pi/4)+8.5)) % 8
	if !s.Latched && s.Radius >= threshold {
		s.Latched = true
		return true
	}
	return false
}

type binding struct {
	mask   uint32
	act    string
	prefix bool
}
type resolver struct {
	bindings   []binding
	prev, used uint32
	held       map[uint32]string
}

func (r *resolver) setup(m map[string]string) {
	*r = resolver{held: map[uint32]string{}}
	for k, a := range m {
		n, _ := strconv.Atoi(k)
		r.bindings = append(r.bindings, binding{uint32(n), a, false})
	}
	sort.Slice(r.bindings, func(i, j int) bool {
		a, b := r.bindings[i].mask, r.bindings[j].mask
		if bits.OnesCount32(a) == bits.OnesCount32(b) {
			return a < b
		}
		return bits.OnesCount32(a) > bits.OnesCount32(b)
	})
	for i, b := range r.bindings {
		for _, q := range r.bindings {
			if q.mask != b.mask && q.mask&b.mask == b.mask {
				r.bindings[i].prefix = true
				break
			}
		}
	}
}

type Event struct {
	Action string
	Down   bool
}

func (r *resolver) step(now uint32) []Event {
	var out []Event
	for mask, a := range r.held {
		if now&mask != mask {
			out = append(out, Event{a, false})
			delete(r.held, mask)
		}
	}
	released := r.prev &^ now
	pressed := now &^ r.prev
	// Resolve delayed prefixes at release. More-specific chords consume their component taps.
	var usedRelease uint32
	for _, b := range r.bindings {
		if b.prefix && released&b.mask != 0 && r.prev&b.mask == b.mask && r.used&b.mask != b.mask && usedRelease&b.mask == 0 {
			out = append(out, Event{b.act, true}, Event{b.act, false})
			r.used |= b.mask
			usedRelease |= b.mask
		}
	}
	r.used &= now
	var consumed uint32
	for _, b := range r.bindings {
		if b.prefix || b.mask&pressed == 0 || now&b.mask != b.mask || consumed&b.mask != 0 {
			continue
		}
		out = append(out, Event{b.act, true})
		r.held[b.mask] = b.act
		r.used |= b.mask
		consumed |= b.mask
	}
	r.prev = now
	return out
}
func label(mask uint32) string {
	var v []string
	for i, s := range buttons {
		if mask&(1<<i) != 0 {
			v = append(v, s)
		}
	}
	return strings.Join(v, " + ")
}
