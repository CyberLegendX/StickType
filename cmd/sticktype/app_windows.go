package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

var cfg = defaultConfig()
var mode int
var nativeMode, waiting, alt, editing bool
var conn uintptr
var devices = map[uintptr]bool{}
var resolverState resolver
var returnButtons uint32
var sticks [2]Stick
var latest Pad
var fracX, fracY float64
var lastTick time.Time
var hideAt time.Time
var visible bool
var overlayNotice string
var statusNote string
var tracker gestureTracker

func configFile() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "StickType", "settings.json")
}
func save(c Config) error {
	if e := c.validate(); e != nil {
		return e
	}
	p := configFile()
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), "settings-*.tmp")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(name, p)
}
func load() {
	b, e := os.ReadFile(configFile())
	if os.IsNotExist(e) {
		return
	}
	// Older configurations have neither section. Keep existing button maps intact.
	c := Config{Touch: defaultTouch(), Haptics: defaultHaptics()}
	if e == nil && json.Unmarshal(b, &c) == nil {
		c.upgradeShortcuts()
		if c.validate() == nil {
			cfg = c
			return
		}
	}
	statusNote = "设置读取失败，本次使用默认布局"
}
func reset() {
	tracker = gestureTracker{}
	if motor != nil {
		motor.send(motorRequest{})
	}
	release()
	bindings := cfg.Maps[mode]
	returnButtons = 0
	if nativeMode {
		bindings = make(map[string]string)
		for k, a := range cfg.Maps[mode] {
			if a == nativeAction {
				bindings[k] = a
				n, _ := strconv.Atoi(k)
				returnButtons |= uint32(n)
			}
		}
	}
	resolverState.setup(bindings)
	if !nativeMode && mode == 0 {
		for i, b := range resolverState.bindings {
			if b.mask == 1<<cfg.Layer {
				resolverState.bindings[i].prefix = true
			}
		}
	}
	waiting = true
	latest = Pad{}
	alt = false
	sticks = [2]Stick{{Sector: -1}, {Sector: -1}}
	fracX, fracY = 0, 0
	hideOverlay()
	refresh(mainWin)
}
func toggleNative() {
	nativeMode = !nativeMode
	reset()
	title := "已恢复 · " + titles[mode]
	if nativeMode {
		detachMotor(true)
		title = "已切换到纯手柄"
	}
	updateControls()
	showOverlay(title)
}
func switchMode() {
	if nativeMode {
		return
	}
	mode = 1 - mode
	reset()
	playFeedback(ModeFeedback)
	updateControls()
	if mode == 0 && !nativeMode && !editing {
		displayOverlay()
	}
}

type rawDevice struct {
	Page, Usage uint16
	Flags       uint32
	Target      uintptr
}

func known(h uintptr) bool {
	v, found := devices[h]
	if found {
		return v
	}
	data := [8]uint32{32}
	sz := uint32(32)
	ret := u("GetRawInputDeviceInfoW", h, 0x2000000b, ptr(&data[0]), ptr(&sz))
	// A composite HID device can expose other top-level collections with the same VID/PID.
	gamepad := data[5] == 0x00050001 || data[5] == 0x00040001
	v = ret != 0xffffffff && data[1] == 2 && data[2] == 0x54c && data[3] == 0xce6 && gamepad
	devices[h] = v
	return v
}
func detect() {
	type item struct {
		H    uintptr
		Type uint32
		Pad  uint32
	}
	var n uint32
	u("GetRawInputDeviceList", 0, ptr(&n), 16)
	if n == 0 || n > 4096 {
		return
	}
	items := make([]item, n)
	got := u("GetRawInputDeviceList", ptr(&items[0]), ptr(&n), 16)
	if got > uintptr(len(items)) {
		return
	}
	for _, d := range items[:got] {
		if d.Type == 2 && known(d.H) {
			conn = d.H
			break
		}
	}
}

var rawBuf [65536]byte

func readRaw(h uintptr) {
	size := uint32(len(rawBuf))
	n := u("GetRawInputData", h, 0x10000003, ptr(&rawBuf[0]), ptr(&size), 24)
	if n < 32 || n > uintptr(len(rawBuf)) || *(*uint32)(unsafe.Pointer(&rawBuf[0])) != 2 {
		return
	}
	device := *(*uintptr)(unsafe.Pointer(&rawBuf[8]))
	if conn != 0 && device != conn || !known(device) {
		return
	}
	width := uint64(*(*uint32)(unsafe.Pointer(&rawBuf[24])))
	count := uint64(*(*uint32)(unsafe.Pointer(&rawBuf[28])))
	if width == 0 || count > (uint64(n)-32)/width {
		return
	}
	for i := uint64(0); i < count; i++ {
		if p, ok := decode(rawBuf[32+i*width : 32+(i+1)*width]); ok {
			if conn == 0 {
				conn = device
				reset()
			}
			report := rawBuf[32+i*width : 32+(i+1)*width]
			routeDevice(device, len(report) != 64, p.FullTouch)
			handlePad(p)
		}
	}
}
func atRest(p Pad) bool {
	if p.Buttons != 0 || p.Contacts[0].Down || p.Contacts[1].Down {
		return false
	}
	for _, axis := range p.Axes {
		if math.Abs(axis) > .18 {
			return false
		}
	}
	return true
}
func handlePad(p Pad) {
	if editing {
		return
	}
	if nativeMode {
		if waiting {
			if p.Buttons&returnButtons != 0 {
				return
			}
			waiting = false
		}
		for _, e := range resolverState.step(p.Buttons & returnButtons) {
			if e.Down {
				toggleNative()
				return
			}
		}
		return
	}
	if waiting {
		if !atRest(p) {
			return
		}
		waiting = false
	}
	latest = p
	events := resolverState.step(p.Buttons)
	for _, evt := range events {
		if evt.Down && evt.Action == nativeAction {
			toggleNative()
			return
		}
	}
	for _, evt := range events {
		emit(evt)
		if evt.Down && evt.Action != "Mode" {
			playFeedback(ButtonFeedback)
		}
		if waiting {
			waiting = !atRest(p)
			return
		}
	}
	if cfg.Touch.Enabled && p.FullTouch {
		k := tracker.step(p.Contacts, p.Buttons&(1<<13) != 0, time.Now(), cfg.Touch)
		if k >= 0 {
			if a := cfg.Touch.Actions[mode][k]; a != "" {
				emit(Event{a, true})
				emit(Event{a, false})
				if a != "Mode" {
					playFeedback(GestureFeedback)
				}
				if waiting {
					return
				}
			}
		}
	} else {
		tracker = gestureTracker{}
	}
	if mode != 0 {
		return
	}
	nextAlt := p.Buttons&(1<<cfg.Layer) != 0
	changed := alt != nextAlt
	alt = nextAlt
	for i := range sticks {
		s := &sticks[i]
		prev, lock := s.Sector, s.Latched
		if s.step(p.Axes[i*2], p.Axes[i*2+1], float64(cfg.Threshold)/100) {
			row := i
			if alt {
				row += 2
				resolverState.used |= 1 << cfg.Layer
			}
			tap(cfg.Rings[row][s.Sector : s.Sector+1])
			playFeedback(LetterFeedback)
		}
		changed = changed || prev != s.Sector || lock != s.Latched
	}
	if changed {
		displayOverlay()
		refresh(mainWin)
	}
	if sticks[0].Sector >= 0 || sticks[1].Sector >= 0 {
		hideAt = time.Now().Add(900 * time.Millisecond)
	}
}
func tick() {
	now := time.Now()
	dt := min(now.Sub(lastTick).Seconds(), .04)
	lastTick = now
	if visible && now.After(hideAt) && sticks[0].Sector < 0 && sticks[1].Sector < 0 {
		hideOverlay()
	}
	if mode != 1 || waiting || nativeMode || editing || conn == 0 {
		return
	}
	x, y := latest.Axes[2], latest.Axes[3]
	r := math.Hypot(x, y)
	if r <= .16 {
		fracX, fracY = 0, 0
		return
	}
	scale := math.Pow((min(r, 1)-.16)/.84, 1.65) * float64(cfg.Speed) * dt / r
	fracX += x * scale
	fracY += y * scale
	dx, dy := int(fracX), int(fracY)
	if dx != 0 || dy != 0 {
		fracX -= float64(dx)
		fracY -= float64(dy)
		inject(mouseInput(dx, dy, 0, 1))
	}
}
func displayOverlay() { showOverlay("") }
func showOverlay(message string) {
	if overlay == 0 {
		return
	}
	if !visible || message != overlayNotice {
		overlayNotice = message
		height := 158
		if message != "" {
			height = 54
		}
		var mi struct {
			Size          uint32
			Monitor, Work rect
			Flags         uint32
		}
		mi.Size = 40
		monitor := u("MonitorFromWindow", u("GetForegroundWindow"), 2)
		u("GetMonitorInfoW", monitor, ptr(&mi))
		r := mi.Work
		region := g("CreateRoundRectRgn", 0, 0, 353, num(height+1), 24, 24)
		if region != 0 && u("SetWindowRgn", overlay, region, 0) == 0 {
			g("DeleteObject", region)
		}
		u("SetWindowPos", overlay, num(-1), num((int(r.L)+int(r.R)-352)/2), num(int(r.B)-height-24), 352, num(height), 0x50)
		visible = true
	}
	hideAt = time.Now().Add(1200 * time.Millisecond)
	refresh(overlay)
}
func hideOverlay() {
	if visible {
		show(overlay, 0)
		visible = false
	}
}
func mainProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0xff:
		readRaw(l)
	case 0xfe:
		if w == 2 {
			delete(devices, l)
			if l == conn {
				detachMotor(false)
				conn = 0
				reset()
				detect()
				refresh(h)
			}
		} else if w == 1 && conn == 0 && known(l) {
			conn = l
			reset()
		}
		return 0
	case 0x113:
		tick()
		return 0
	case 0xf:
		paint(h, drawHome)
		return 0
	case 0x14:
		return 1
	case 0x111:
		switch w & 65535 {
		case 11:
			switchMode()
		case 12:
			toggleNative()
		case 13:
			openEditor()
		case 14:
			openTouchEditor()
		}
		return 0
	case 0x2b:
		drawButton(l)
		return 1
	case 2:
		detachMotor(true)
		release()
		u("PostQuitMessage", 0)
		return 0
	}
	return u("DefWindowProcW", h, m, w, l)
}
func overlayProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x84:
		return num(-1)
	case 0x21:
		return 3
	case 0x14:
		return 1
	case 0xf:
		paint(h, drawOverlay)
		return 0
	}
	return u("DefWindowProcW", h, m, w, l)
}
func notice(h uintptr, s string) {
	t, n := str(s), str("双弦 · StickType")
	u("MessageBoxW", h, ptr(t), ptr(n), 0x40)
}
func main() {
	runtime.LockOSThread()
	name := str("Local\\StickType_DualSense")
	mh, _, err := kernel.NewProc("CreateMutexW").Call(0, 0, ptr(name))
	if mh == 0 {
		return
	}
	defer call(kernel, "CloseHandle", mh)
	if err == syscall.Errno(183) {
		h := u("FindWindowW", ptr(str("StickTypeHome")), 0)
		if h != 0 {
			show(h, 9)
			u("SetForegroundWindow", h)
		}
		return
	}
	load()
	instance = call(kernel, "GetModuleHandleW", 0)
	register("StickTypeHome", mainProc)
	register("StickTypeHint", overlayProc)
	register("StickTypeSettings", editProc)
	register("StickTypeTouch", touchProc)
	mainWin = framed("StickTypeHome", "双弦 · DualSense 键鼠映射", 680, 539, 0, true)
	if mainWin == 0 {
		notice(0, "窗口创建失败")
		return
	}
	rounded(mainWin)
	initHome()
	overlay = window(0x080800a8, "StickTypeHint", "字母预览", 0x80000000, 0, 0, 352, 158, 0, 0)
	u("SetLayeredWindowAttributes", overlay, 0, 245, 2)
	rounded(overlay)
	ds := [2]rawDevice{{1, 5, 0x2100, mainWin}, {1, 4, 0x2100, mainWin}}
	if u("RegisterRawInputDevices", ptr(&ds[0]), 2, unsafe.Sizeof(ds[0])) == 0 {
		statusNote = "手柄输入注册失败，请重新启动"
	} else {
		detect()
	}
	reset()
	updateControls()
	show(mainWin, 5)
	u("UpdateWindow", mainWin)
	lastTick = time.Now()
	u("SetTimer", mainWin, 1, 16, 0)
	var message msg
	for {
		v := int32(u("GetMessageW", ptr(&message), 0, 0, 0))
		if v <= 0 {
			break
		}
		d := mainWin
		if editing {
			d = editor
		}
		if u("IsDialogMessageW", d, ptr(&message)) != 0 {
			continue
		}
		u("TranslateMessage", ptr(&message))
		u("DispatchMessageW", ptr(&message))
	}
}
func framed(c, t string, w, h int, parent uintptr, minimize bool) uintptr {
	style := uintptr(0xc80000)
	if minimize {
		style |= 0x20000
	}
	r := rect{R: int32(w), B: int32(h)}
	u("AdjustWindowRectEx", ptr(&r), style, 0, 0)
	width, height := int(r.R-r.L), int(r.B-r.T)
	x := (int(u("GetSystemMetrics", 0)) - width) / 2
	y := (int(u("GetSystemMetrics", 1)) - height) / 2
	return window(0, c, t, style, x, max(0, y), width, height, parent, 0)
}
