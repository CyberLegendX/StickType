package main

import (
	"math"
	"runtime"
	"syscall"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")
var dwm = syscall.NewLazyDLL("dwmapi.dll")
var procs = map[string]*syscall.LazyProc{}

func call(d *syscall.LazyDLL, n string, a ...uintptr) uintptr {
	p := procs[n]
	if p == nil {
		p = d.NewProc(n)
		procs[n] = p
	}
	v, _, _ := p.Call(a...)
	return v
}
func u(n string, a ...uintptr) uintptr { return call(user, n, a...) }
func g(n string, a ...uintptr) uintptr { return call(gdi, n, a...) }

// Retain syscall arguments across stack growth in the dynamic Win32 wrappers.
var nativeArgs [256]unsafe.Pointer
var argPos uint8

func ptr[T any](p *T) uintptr {
	v := unsafe.Pointer(p)
	nativeArgs[argPos] = v
	argPos++
	return uintptr(v)
}
func str(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func num(n int) uintptr    { return uintptr(n) }

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }
type msg struct {
	H       uintptr
	M       uint32
	W, L    uintptr
	Time    uint32
	P       point
	Private uint32
}
type wc struct {
	Size, Style                                               uint32
	Proc                                                      uintptr
	ClsExtra, WndExtra                                        int32
	Instance, Icon, Cursor, Background, Menu, Name, SmallIcon uintptr
}

var instance, mainWin, overlay, editor uintptr

func register(name string, cb func(uintptr, uintptr, uintptr, uintptr) uintptr) {
	s := str(name)
	w := wc{Proc: syscall.NewCallback(cb), Instance: instance, Cursor: u("LoadCursorW", 0, 32512), Name: ptr(s), Background: 6}
	w.Size = uint32(unsafe.Sizeof(w))
	if u("RegisterClassExW", ptr(&w)) == 0 {
		panic("RegisterClassEx")
	}
	runtime.KeepAlive(s)
}
func window(ex uintptr, class, title string, style uintptr, x, y, w, h int, parent, id uintptr) uintptr {
	c, t := str(class), str(title)
	v := u("CreateWindowExW", ex, ptr(c), ptr(t), style, num(x), num(y), num(w), num(h), parent, id, instance, 0)
	runtime.KeepAlive(c)
	runtime.KeepAlive(t)
	return v
}
func setText(h uintptr, s string) { p := str(s); u("SetWindowTextW", h, ptr(p)); runtime.KeepAlive(p) }
func readText(h uintptr) string {
	n := u("GetWindowTextLengthW", h)
	b := make([]uint16, n+1)
	u("GetWindowTextW", h, ptr(&b[0]), n+1)
	return syscall.UTF16ToString(b)
}
func send(h uintptr, m, w, l uintptr) uintptr { return u("SendMessageW", h, m, w, l) }
func refresh(h uintptr) {
	if h != 0 {
		u("InvalidateRect", h, 0, 0)
	}
}
func show(h uintptr, cmd int) { u("ShowWindow", h, num(cmd)) }
func rounded(h uintptr) {
	v := int32(2)
	p := dwm.NewProc("DwmSetWindowAttribute")
	if p.Find() == nil {
		p.Call(h, 33, ptr(&v), 4)
	}
}
func rgb(r, g, b int) uintptr { return uintptr(r | g<<8 | b<<16) }

var bg = rgb(243, 246, 243)
var ink = rgb(28, 46, 43)
var muted = rgb(81, 105, 97)
var accent = rgb(14, 103, 81)
var light = rgb(223, 240, 230)
var white = rgb(255, 255, 255)
var fonts = map[[2]int]uintptr{}

func font(size, weight int) uintptr {
	k := [2]int{size, weight}
	if f := fonts[k]; f != 0 {
		return f
	}
	family := "Microsoft YaHei UI"
	if syscall.NewLazyDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil {
		family = "Noto Sans CJK SC"
	}
	s := str(family)
	v := g("CreateFontW", num(-size), 0, 0, 0, num(weight), 0, 0, 0, 1, 0, 0, 5, 0, ptr(s))
	runtime.KeepAlive(s)
	fonts[k] = v
	return v
}
func box(dc uintptr, x, y, w, h, r int, color uintptr) {
	b := g("CreateSolidBrush", color)
	old := g("SelectObject", dc, b)
	pen := g("SelectObject", dc, g("GetStockObject", 8))
	g("RoundRect", dc, num(x), num(y), num(x+w+1), num(y+h+1), num(r), num(r))
	g("SelectObject", dc, pen)
	g("SelectObject", dc, old)
	g("DeleteObject", b)
}
func draw(dc uintptr, s string, x, y, w, h, size, weight int, color uintptr, center bool) {
	t := str(s)
	r := rect{int32(x), int32(y), int32(x + w), int32(y + h)}
	f := g("SelectObject", dc, font(size, weight))
	g("SetBkMode", dc, 1)
	g("SetTextColor", dc, color)
	flags := uintptr(0x824)
	if center {
		flags |= 1
	}
	u("DrawTextW", dc, ptr(t), num(-1), ptr(&r), flags)
	runtime.KeepAlive(t)
	g("SelectObject", dc, f)
}
func paint(h uintptr, fn func(uintptr, int, int)) {
	var ps [80]byte
	dc := u("BeginPaint", h, ptr(&ps[0]))
	var r rect
	u("GetClientRect", h, ptr(&r))
	mem := g("CreateCompatibleDC", dc)
	bm := g("CreateCompatibleBitmap", dc, uintptr(r.R), uintptr(r.B))
	old := g("SelectObject", mem, bm)
	if c, ok := layouts[h]; ok && r.R > 0 && r.B > 0 {
		state := g("SaveDC", mem)
		transform(mem, c, int(r.R), int(r.B))
		fn(mem, c.width, c.height)
		g("RestoreDC", mem, state)
	} else {
		fn(mem, int(r.R), int(r.B))
	}
	g("BitBlt", dc, 0, 0, uintptr(r.R), uintptr(r.B), mem, 0, 0, 0xCC0020)
	g("SelectObject", mem, old)
	g("DeleteObject", bm)
	g("DeleteDC", mem)
	u("EndPaint", h, ptr(&ps[0]))
}

type input struct {
	Kind, Pad uint32
	Data      [32]byte
}

func keyInput(v uint16, up bool) input {
	i := input{Kind: 1}
	*(*uint16)(unsafe.Pointer(&i.Data[0])) = v
	flags := uint32(0)
	if up {
		flags |= 2
	}
	if v == 44 {
		*(*uint16)(unsafe.Pointer(&i.Data[2])) = 0x37
	}
	if v == 44 || v == 91 || (v >= 33 && v <= 40) || v == 45 || v == 46 {
		flags |= 1
	}
	*(*uint32)(unsafe.Pointer(&i.Data[4])) = flags
	return i
}
func mouseInput(x, y, data int, flags uint32) input {
	var i input
	p := (*[4]int32)(unsafe.Pointer(&i.Data[0]))
	*p = [4]int32{int32(x), int32(y), int32(data), int32(flags)}
	return i
}
func inject(seq ...input) {
	if len(seq) > 0 {
		if u("SendInput", uintptr(len(seq)), ptr(&seq[0]), unsafe.Sizeof(seq[0])) != uintptr(len(seq)) {
			statusNote = "系统未接收输入，请检查目标窗口权限"
			refresh(mainWin)
		}
	}
}
func tap(s string) {
	keys, err := keycodes(s)
	if err != nil {
		return
	}
	var seq []input
	for _, v := range keys {
		seq = append(seq, keyInput(v, false))
	}
	for i := len(keys) - 1; i >= 0; i-- {
		seq = append(seq, keyInput(keys[i], true))
	}
	inject(seq...)
}

var clickRefs = map[string]int{}

func emit(e Event) {
	switch e.Action {
	case "MouseLeft", "MouseRight", "MouseMiddle":
		f := map[string]uint32{"MouseLeft": 2, "MouseRight": 8, "MouseMiddle": 32}[e.Action]
		if e.Down {
			clickRefs[e.Action]++
			if clickRefs[e.Action] == 1 {
				inject(mouseInput(0, 0, 0, f))
			}
		} else if clickRefs[e.Action] > 0 {
			clickRefs[e.Action]--
			if clickRefs[e.Action] == 0 {
				inject(mouseInput(0, 0, 0, f*2))
			}
		}
	case "WheelLeft", "WheelRight":
		if e.Down {
			d := 120
			if e.Action == "WheelLeft" {
				d = -120
			}
			inject(mouseInput(0, 0, d, 0x1000))
		}
	case "ZoomIn", "ZoomOut":
		if e.Down {
			d := 120
			if e.Action == "ZoomOut" {
				d = -120
			}
			wheel := mouseInput(0, 0, d, 0x800)
			if u("GetAsyncKeyState", 17)&0x8000 != 0 {
				inject(wheel)
			} else {
				inject(keyInput(17, false), wheel, keyInput(17, true))
			}
		}
	case "WheelUp", "WheelDown":
		if e.Down {
			d := 120
			if e.Action == "WheelDown" {
				d = -120
			}
			inject(mouseInput(0, 0, d, 0x800))
		}
	case "Mode":
		if e.Down {
			switchMode()
		}
	default:
		if e.Down {
			tap(e.Action)
		}
	}
}
func release() {
	for s, n := range clickRefs {
		if n > 0 {
			clickRefs[s] = 1
			emit(Event{s, false})
		}
	}
}
func polar(x, y, r, i int) (int, int) {
	a := float64(i) * math.Pi / 4
	return x + int(math.Round(float64(r)*math.Sin(a))), y - int(math.Round(float64(r)*math.Cos(a)))
}
