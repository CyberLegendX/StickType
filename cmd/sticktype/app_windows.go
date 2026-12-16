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
var touchDX, touchDY int
var mouseReports mouseStream
var actions outputBudget
var lastReport time.Time
var emergencyKey bool
var lastStall time.Time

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
	c := Config{Display: defaultDisplay, Touch: defaultTouch(), Haptics: defaultHaptics()}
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
	touchDX, touchDY = 0, 0
	tracker = gestureTracker{}
	mouseReports = mouseStream{}
	actions = outputBudget{}
	lastReport = time.Time{}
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
	if !nativeMode {
		for i, b := range resolverState.bindings {
			// Delay an L1 shortcut until release so a two-finger chord can consume it.
			// Preserve immediate mouse buttons for dragging, and the native-mode escape.
			l1Shortcut := cfg.Touch.Enabled && b.mask == extendedButton &&
				b.act != "MouseLeft" && b.act != "MouseRight" && b.act != "MouseMiddle" && b.act != nativeAction
			if l1Shortcut || mode == 0 && b.mask == 1<<cfg.Layer {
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
		detachMotor(false)
		title = "已切换到纯手柄"
	}
	updateControls()
	logEvent(title)
	showOverlay(title)
}
func switchMode() {
	if nativeMode {
		return
	}
	mode = 1 - mode
	logEvent(titles[mode])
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
	if count > 64 {
		suspendMapping("手柄报告批次过大")
		return
	}
	// WM_INPUT carries the time the report entered the system message queue.
	age := uint32(call(kernel, "GetTickCount")) - uint32(u("GetMessageTime"))
	if age > 250 && age < 1<<31 {
		expireInput(time.Now())
		return
	}
	for i := uint64(0); i < count; i++ {
		if p, ok := decode(rawBuf[32+i*width : 32+(i+1)*width]); ok {
			if conn == 0 {
				conn = device
				reset()
			}
			report := rawBuf[32+i*width : 32+(i+1)*width]
			if !nativeMode && (motor == nil || fullTouch != p.FullTouch || !p.FullTouch) {
				routeDevice(device, len(report) != 64, p.FullTouch)
			}
			if editing {
				continue
			}
			now := time.Now()
			if !nativeMode {
				expireInput(now)
				lastReport = now
			}
			if !nativeMode && mode == 1 {
				if waiting {
					if !atRest(p) {
						continue
					}
					waiting = false
				}
				mouseReports.push(p)
			} else {
				handlePad(p)
			}
		}
	}
}
func suspendMapping(reason string) {
	if nativeMode || editing {
		return
	}
	logEvent(reason)
	toggleNative()
	showOverlay(reason + " · 已暂停")
}
func expireInput(now time.Time) {
	if lastReport.IsZero() || now.Sub(lastReport) <= reportTimeout {
		return
	}
	if !waiting && !atRest(latest) && now.Sub(lastStall) > time.Second {
		logEvent("输入中断，停止输出并等待回中")
		lastStall = now
	}
	reset()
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
	previous := latest
	latest = p
	if p == previous {
		return
	}
	var events []Event
	if p.Buttons != previous.Buttons {
		events = resolverState.step(p.Buttons)
	}
	for _, evt := range events {
		if evt.Down && evt.Action == nativeAction {
			toggleNative()
			return
		}
	}
	for _, evt := range events {
		if evt.Down && !actions.allow(time.Now()) {
			suspendMapping("按键触发过快")
			return
		}
		emit(evt)
		if evt.Down && evt.Action != "Mode" {
			playFeedback(ButtonFeedback)
		}
		if waiting {
			waiting = !atRest(p)
			return
		}
	}
	if p.FullTouch && (cfg.Touch.Enabled || cfg.Touch.Pointer[mode]) {
		result := tracker.process(p, time.Now(), cfg.Touch, mode)
		if tracker.modified {
			resolverState.used |= extendedButton
		}
		touchDX += result.dx
		touchDY += result.dy
		if k := result.gesture; k >= 0 {
			if a := cfg.Touch.Actions[mode][k]; a != "" {
				if !actions.allow(time.Now()) {
					suspendMapping("手势触发过快")
					return
				}
				emit(Event{a, true})
				emit(Event{a, false})
				if a != "Mode" && result.first {
					playFeedback(GestureFeedback)
				}
				if waiting {
					return
				}
			}
		}
	} else {
		tracker = gestureTracker{}
		touchDX, touchDY = 0, 0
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
			if !actions.allow(time.Now()) {
				suspendMapping("出字触发过快")
				return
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
	expireInput(now)
	if mouseReports.overflow {
		suspendMapping("手柄信号异常")
		return
	}
	if mouseReports.count > 0 {
		batch := mouseReports
		mouseReports.count = 0
		for _, p := range batch.frames[:batch.count] {
			handlePad(p)
			if nativeMode || mode != 1 || editing {
				break
			}
		}
	}
	dt := min(now.Sub(lastTick).Seconds(), .025)
	lastTick = now
	if visible && now.After(hideAt) && sticks[0].Sector < 0 && sticks[1].Sector < 0 {
		hideOverlay()
	}
	if waiting || nativeMode || editing || conn == 0 {
		return
	}
	if touchDX != 0 || touchDY != 0 {
		inject(mouseInput(max(-240, min(240, touchDX)), max(-240, min(240, touchDY)), 0, 1))
		touchDX, touchDY = 0, 0
	}
	if mode != 1 {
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
		display := cfg.Display
		if previewDisplay != nil {
			display = *previewDisplay
		}
		height := 198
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
		scale := min(display.Overlay, int(r.R-r.L)*100/400, max(40, int(r.B-r.T-24)*100/height))
		layouts[overlay] = canvasSize{400, height, scale}
		height = scaled(height, scale)
		width := scaled(400, scale)
		u("SetLayeredWindowAttributes", overlay, 0, num(display.Alpha*255/100), 2)
		region := g("CreateRoundRectRgn", 0, 0, num(width+1), num(height+1), 24, 24)
		if region != 0 && u("SetWindowRgn", overlay, region, 0) == 0 {
			g("DeleteObject", region)
		}
		u("SetWindowPos", overlay, num(-1), num((int(r.L)+int(r.R)-width)/2), num(int(r.B)-height-24), num(width), num(height), 0x50)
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
	case 0x312:
		if w == 900 && !nativeMode {
			suspendMapping("键盘紧急停止")
		}
		return 0
	case 0xff:
		readRaw(l)
	case 0xfe:
		if w == 2 {
			delete(devices, l)
			if l == conn {
				logEvent("手柄断开")
				detachMotor(false)
				conn = 0
				reset()
				detect()
				refresh(h)
			}
		} else if w == 1 && conn == 0 && known(l) {
			conn = l
			logEvent("手柄连接")
			reset()
		}
		return 0
	case 0x113:
		if time.Since(lastTick) >= 15*time.Millisecond {
			tick()
		}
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
		case 15:
			openDisplay()
		}
		return 0
	case 0x2b:
		drawButton(l)
		return 1
	case 2:
		release()
		detachMotor(true)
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
	go writeDiagnostics()
	logEvent("StickType v0.3.0 启动")
	instance = call(kernel, "GetModuleHandleW", 0)
	register("StickTypeHome", mainProc)
	register("StickTypeHint", overlayProc)
	register("StickTypeSettings", editProc)
	register("StickTypeDisplay", displayProc)
	register("StickTypeTouch", touchProc)
	mainWin = framed("StickTypeHome", "双弦 · DualSense 键鼠映射", 740, 590, 0, true)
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
	emergencyKey = u("RegisterHotKey", mainWin, 900, 0x4003, 0x7a) != 0
	refresh(mainWin)
	if !emergencyKey {
		statusNote = "Ctrl + Alt + F11 已被占用，请用手柄切换纯手柄模式"
		refresh(mainWin)
	}
	lastTick = time.Now()
	u("SetTimer", mainWin, 1, 16, 0)
	var message msg
	for {
		v := int32(u("GetMessageW", ptr(&message), 0, 0, 0))
		if v <= 0 {
			break
		}
		// Dispatch raw input directly. Dialog navigation is only relevant for keyboard messages.
		// WM_TIMER is low priority. Service the bounded mouse queue during continuous HID traffic too.
		if message.M == 0xff && (mode == 1 || cfg.Touch.Pointer[mode]) && !nativeMode && !editing && time.Since(lastTick) >= 16*time.Millisecond {
			tick()
		}
		if message.M < 0x100 || message.M > 0x109 {
			u("DispatchMessageW", ptr(&message))
			continue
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
	hwnd := window(0x80000, c, t, style|0x2000000, 0, 0, w, h, parent, 0)
	if hwnd != 0 {
		resizePanel(hwnd, w, h, style)
	}
	return hwnd
}
