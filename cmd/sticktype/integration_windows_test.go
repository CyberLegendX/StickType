//go:build integration

package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func find(cl string) uintptr { return u("FindWindowW", ptr(str(cl)), 0) }
func TestExecutableControls(t *testing.T) {
	h := find("StickTypeHome")
	if h == 0 {
		t.Fatal("run release executable first")
	}
	item := func(p uintptr, id int) uintptr { return u("GetDlgItem", p, num(id)) }
	cmd := func(p uintptr, id int) { send(p, 0x111, num(id), item(p, id)) }
	if d := find("StickTypeSettings"); d != 0 {
		cmd(d, 72)
	}
	if readText(item(h, 11)) != "切换到鼠标" {
		t.Fatal("initial mode")
	}
	cmd(h, 11)
	if readText(item(h, 11)) != "切换到打字" {
		t.Fatal("mouse mode")
	}
	cmd(h, 11)
	cmd(h, 12)
	if readText(item(h, 12)) != "恢复键鼠" {
		t.Fatal("pause")
	}
	cmd(h, 12)
	cmd(h, 13)
	d := find("StickTypeSettings")
	if d == 0 {
		t.Fatal("editor")
	}
	cmd(d, 231)
	cmd(d, 211)
	cmd(d, 200)
	setText(item(d, 54), "Ctrl+Shift+S")
	cmd(d, 232)
	cmd(d, 220)
	setText(item(d, 54), "Ctrl+Shift+P")
	cmd(d, 241)
	cmd(d, 252)
	cmd(d, 262)
	cmd(d, 281)
	cmd(d, 227)
	cmd(d, 255)
	cmd(d, 266)
	cmd(d, 282)
	cmd(d, 224)
	cmd(d, 270)
	cmd(d, 230)
	cmd(d, 204)
	cmd(d, 253)
	cmd(d, 265)
	setText(item(d, 56), "81")
	cmd(d, 71)
	if find("StickTypeSettings") != 0 {
		t.Fatal("save failed")
	}
	b, e := os.ReadFile(filepath.Join(os.Getenv("LOCALAPPDATA"), "StickType", "settings.json"))
	var c Config
	if e != nil || json.Unmarshal(b, &c) != nil || c.Maps[0][chord(11, 0)] != "Ctrl+Shift+S" || c.Maps[1][chord(4)] != "Win+Tab" || c.Threshold != 81 {
		t.Fatalf("bad saved mapping %v %s", e, b)
	}
	cmd(h, 13)
	d = find("StickTypeSettings")
	var savedText [16]uint16
	send(item(d, 56), 0x0d, 16, ptr(&savedText[0]))
	if syscall.UTF16ToString(savedText[:]) != "81" {
		t.Fatal("roundtrip")
	}
	cmd(d, 72)
	cmd(h, 14)
	d = find("StickTypeTouch")
	if d == 0 {
		t.Fatal("touch editor")
	}

	send(item(d, 107), 0xf1, 1, 0)
	send(item(d, 108), 0xf1, 0, 0)
	send(item(d, 109), 0xf1, 0, 0)
	setText(item(d, 110), "137")
	setText(item(d, 111), "11")
	setText(item(d, 105), "32")

	setText(item(d, 130), "42")
	setText(item(d, 131), "71")
	setText(item(d, 132), "120")
	setText(item(d, 133), "3")
	cmd(d, 161)
	if find("StickTypeTouch") != 0 {
		t.Fatal("touch save failed")
	}
	b, e = os.ReadFile(configFile())
	var touchCfg Config
	if e != nil || json.Unmarshal(b, &touchCfg) != nil || touchCfg.Touch.Actions[0][0] != "Ctrl+Shift+P" || touchCfg.Touch.Actions[1][0] != "MouseMiddle" || touchCfg.Touch.SwipePercent != 32 || touchCfg.Haptics.Events[0] != (Pulse{42, 71, 120, 3}) || touchCfg.Threshold != 81 {
		t.Fatal("touch persistence", string(b))
	}
	tc := touchCfg.Touch
	if tc.Pointer != [2]bool{true, false} || tc.Dwell || tc.PointerSpeed != 137 || tc.ScrollStep != 11 ||
		tc.Actions[1][PinchOut] != "Win+Ctrl+Left" || tc.Actions[1][ExtendedDown] != "" || tc.Actions[0][ExtendedDown] != "Win+D" {
		t.Fatal("gesture pages or pointer options", tc)
	}
	cmd(h, 14)
	d = find("StickTypeTouch")
	setText(item(d, 130), "5")
	cmd(d, 160)
	after, _ := os.ReadFile(configFile())
	if string(after) != string(b) {
		t.Fatal("cancel persisted edits")
	}
	cmd(h, 15)
	d = find("StickTypeDisplay")
	if d == 0 {
		t.Fatal("display settings")
	}
	setText(item(d, 420), "110")
	setText(item(d, 421), "90")
	setText(item(d, 422), "150")
	setText(item(d, 423), "75")
	cmd(d, 430)
	var r rect
	u("GetWindowRect", find("StickTypeHint"), ptr(&r))
	if r.R-r.L != 600 || r.B-r.T != 297 {
		t.Fatal("preview dimensions", r)
	}
	cmd(d, 71)
	data, _ := os.ReadFile(configFile())
	if json.Unmarshal(data, &c) != nil || c.Display != (Display{110, 90, 150, 75}) {
		t.Fatal("display settings persistence")
	}
	cmd(h, 13)
	d = find("StickTypeSettings")
	if d == 0 {
		t.Fatal("resized home")
	}
	cmd(d, 72)
	send(h, 0x10, 0, 0)
}
func TestInjectedPinyinAndPointer(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	instance = call(kernel, "GetModuleHandleW", 0)
	register("StickTypeHintTest", overlayProc)
	target := window(0, "EDIT", "", 0x10c80000, 100, 100, 440, 250, 0, 0)
	if target == 0 {
		t.Fatal("target")
	}
	defer u("DestroyWindow", target)
	overlay = window(0x080800a8, "StickTypeHintTest", "", 0x80000000, 0, 0, 352, 158, 0, 0)
	defer u("DestroyWindow", overlay)
	u("SetForegroundWindow", target)
	u("SetFocus", target)
	pump := func() {
		var m msg
		for n := 0; n < 6; n++ {
			for u("PeekMessageW", ptr(&m), 0, 0, 0, 1) != 0 {
				u("TranslateMessage", ptr(&m))
				u("DispatchMessageW", ptr(&m))
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	cfg = defaultConfig()
	mode = 0
	reset()
	handlePad(Pad{})
	for _, ch := range "nihaob" {
		for j, r := range cfg.Rings {
			idx := strings.IndexRune(r, ch)
			if idx < 0 {
				continue
			}
			theta := float64(idx) * math.Pi / 4
			p := Pad{}
			if j >= 2 {
				p.Buttons = 1 << cfg.Layer
			}
			p.Axes[2*(j%2)] = math.Sin(theta)
			p.Axes[2*(j%2)+1] = -math.Cos(theta)
			handlePad(p)
			handlePad(p)
			handlePad(Pad{})
			pump()
			break
		}
	}
	if readText(target) != "nihaob" || u("GetForegroundWindow") != target {
		t.Fatal("unexpected text or focus", readText(target))
	}
	handlePad(Pad{Buttons: 1 << 2})
	handlePad(Pad{})
	pump()
	if readText(target) != "nihao" {
		t.Fatal("backspace", readText(target))
	}
	touch := Pad{FullTouch: true}
	touch.Contacts[0] = contact{true, 3, 700, 200}
	handlePad(touch)
	handlePad(Pad{FullTouch: true})
	pump()
	if readText(target) != "nihao " {
		t.Fatal("touch did not send space", readText(target))
	}
	touch.Buttons = 1 << 13
	handlePad(touch)
	handlePad(Pad{FullTouch: true})
	pump()
	if readText(target) != "nihao " {
		t.Fatal("mechanical click also tapped")
	}
	handlePad(Pad{Buttons: 1 << 9})
	handlePad(Pad{})
	if mode != 1 {
		t.Fatal("mode")
	}
	conn = 1
	var before, after point
	u("SetCursorPos", 400, 400)
	u("GetCursorPos", ptr(&before))
	touch.Buttons = 0
	mouseReports.push(touch)
	touch.Contacts[0].X += 75
	mouseReports.push(touch)
	mouseReports.push(Pad{FullTouch: true})
	tick()
	pump()
	u("GetCursorPos", ptr(&after))
	if after.X <= before.X || after.Y != before.Y {
		t.Fatal("touch pointer did not move", before, after)
	}
	cfg.Touch.Pointer[1] = false
	cfg.Touch.Actions[1][TwoDown] = "Q"
	before = after
	mouseReports.push(pairPad(0, 0, 0))
	mouseReports.push(pairPad(0, 300, 0))
	mouseReports.push(Pad{FullTouch: true})
	tick()
	pump()
	u("GetCursorPos", ptr(&after))
	if before != after || readText(target) != "nihao q" {
		t.Fatal("gesture-only mode", before, after, readText(target))
	}
	cfg.Touch = defaultTouch()
	cfg.Maps[1][chord(4)] = "W"
	cfg.Touch.Actions[1][ExtendedRight] = "E"
	reset()
	handlePad(Pad{})
	handlePad(Pad{Buttons: extendedButton})
	for _, dx := range []int{0, 270, 350} {
		pair := pairPad(dx, 0, 0)
		pair.Buttons = extendedButton
		handlePad(pair)
	}
	handlePad(Pad{FullTouch: true})
	pump()
	if readText(target) != "nihao qe" {
		t.Fatal("L1 chord triggered stray action", readText(target))
	}
	delete(cfg.Maps[1], chord(4))
	cfg.Touch = defaultTouch()
	reset()
	handlePad(Pad{})
	p := Pad{}
	p.Axes[2] = 1
	handlePad(p)
	lastTick = time.Now().Add(-25 * time.Millisecond)
	tick()
	pump()
	u("GetCursorPos", ptr(&after))
	if after.X <= before.X {
		t.Fatal("mouse did not move", before, after)
	}
	// Enter native mode during a drag, keep the sticks tilted, and release the toggle components separately.
	handlePad(Pad{Buttons: 1 << 7})
	pump()
	if clickRefs["MouseLeft"] != 1 {
		t.Fatal("drag did not start")
	}
	handlePad(Pad{Buttons: 1<<7 | 1<<8})
	handlePad(Pad{Buttons: 1<<7 | 3<<8})
	if !nativeMode || clickRefs["MouseLeft"] != 0 {
		t.Fatal("native transition left a drag active")
	}
	handlePad(Pad{Buttons: 3 << 8})
	handlePad(Pad{Buttons: 1 << 8})
	handlePad(Pad{})
	u("GetCursorPos", ptr(&before))
	textBefore := readText(target)
	touch.Buttons = 0
	handlePad(touch)
	handlePad(Pad{FullTouch: true})
	handlePad(Pad{Buttons: 1 << 1})
	handlePad(Pad{})
	handlePad(p)
	tick()
	pump()
	u("GetCursorPos", ptr(&after))
	if !nativeMode || readText(target) != textBefore || before != after || mode != 1 {
		t.Fatal("native mode emitted input", before, after)
	}
	p.Buttons = 1 << 9
	handlePad(p)
	p.Buttons = 3 << 8
	handlePad(p)
	handlePad(p)
	if nativeMode || mode != 1 || !waiting {
		t.Fatal("return or neutral guard failed")
	}
	p.Buttons = 0
	handlePad(p)
	tick()
	pump()
	u("GetCursorPos", ptr(&after))
	if after != before {
		t.Fatal("held stick moved pointer on return")
	}
	handlePad(Pad{})
	handlePad(p)
	lastTick = time.Now().Add(-25 * time.Millisecond)
	tick()
	pump()
	u("GetCursorPos", ptr(&after))
	if after.X <= before.X {
		t.Fatal("pointer did not resume")
	}
	// Copy a selection with R1, replace its contents and paste with R1 + cross.
	u("SetForegroundWindow", target)
	u("SetFocus", target)
	setText(target, "copy-me")
	send(target, 0xb1, 0, num(-1))
	handlePad(Pad{Buttons: 1 << 5})
	handlePad(Pad{})
	pump()
	setText(target, "")
	handlePad(Pad{Buttons: 1<<5 | 2})
	handlePad(Pad{})
	pump()
	if readText(target) != "copy-me" {
		t.Fatal("shortcut clipboard round trip", readText(target))
	}

}

func TestHIDWritePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hid-output")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	out := hidOutput{path: str(path), size: 64}
	if err := out.write(25, 75); err != nil {
		t.Fatal(err)
	}
	out.close()
	b, e := os.ReadFile(path)
	if e != nil || len(b) != 64 || b[0] != 2 || b[3] != 191 || b[4] != 64 {
		t.Fatalf("%v %x", e, b)
	}
}
func TestUpgradeExistingSettings(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	before := cfg
	defer func() { cfg = before }()
	old := defaultConfig()
	old.Threshold = 88
	delete(old.Maps[1], chord(7))
	data, _ := json.Marshal(old)
	var raw map[string]json.RawMessage
	json.Unmarshal(data, &raw)
	delete(raw, "Touch")
	delete(raw, "Haptics")
	delete(raw, "Display")
	data, _ = json.Marshal(raw)
	if err := os.MkdirAll(filepath.Dir(configFile()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configFile(), data, 0600); err != nil {
		t.Fatal(err)
	}
	load()
	if cfg.Display != defaultDisplay || cfg.Threshold != 88 || cfg.Maps[1][chord(7)] != "" || cfg.Touch != defaultTouch() || cfg.Haptics != defaultHaptics() {
		t.Fatal("old settings lost")
	}
	cfg.Touch.Actions[0][0] = ""
	cfg.Touch.Enabled = false
	cfg.Haptics.Enabled = false
	if err := save(cfg); err != nil {
		t.Fatal(err)
	}
	cfg = defaultConfig()
	load()
	if cfg.Touch.Actions[0][0] != "" || cfg.Touch.Enabled || cfg.Haptics.Enabled {
		t.Fatal("explicitly disabled settings overwritten")
	}
}

// Run in the isolated test desktop, which has no user hotkey registrations.
func TestWindowsShortcutDelivery(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cfg = defaultConfig()
	mode = 0
	nativeMode = false
	reset()
	handlePad(Pad{})
	for _, v := range []struct {
		button uint32
		vk     uintptr
	}{{1 << 8, 32}, {1 << 13, 44}} {
		const id = 1878
		if u("RegisterHotKey", 0, id, 8, v.vk) == 0 {
			t.Skip("system reserves hotkey on this desktop")
		}
		handlePad(Pad{Buttons: v.button})
		handlePad(Pad{})
		var m msg
		deadline := time.Now().Add(time.Second)
		for time.Now().Before(deadline) && u("PeekMessageW", ptr(&m), 0, 0x312, 0x312, 1) == 0 {
			time.Sleep(time.Millisecond)
		}
		u("UnregisterHotKey", 0, id)
		if m.M != 0x312 || m.W != id || m.L>>16 != v.vk {
			t.Fatalf("expected WM_HOTKEY for VK %d, got %#v", v.vk, m)
		}
	}
}

func TestMouseWatchdog(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cfg = defaultConfig()
	mode = 1
	nativeMode = false
	overlay = 0
	conn = 1
	reset()
	handlePad(Pad{})
	handlePad(Pad{Buttons: 1 << 7, Axes: [4]float64{0, 0, 1, 0}})
	if clickRefs["MouseLeft"] != 1 {
		t.Fatal("expected drag")
	}
	lastReport = time.Now().Add(-300 * time.Millisecond)
	tick()
	if !waiting || clickRefs["MouseLeft"] != 0 || latest != (Pad{}) {
		t.Fatal("stale input remained active")
	}
	handlePad(Pad{Axes: [4]float64{0, 0, 1, 0}})
	if !waiting {
		t.Fatal("resumed with tilted stick")
	}
	handlePad(Pad{})
	for i := 0; i < 40; i++ {
		mouseReports.push(Pad{Buttons: uint32(i % 2)})
	}
	tick()
	if !nativeMode {
		t.Fatal("overload did not suspend mapping")
	}
	nativeMode = false
	reset()
	mainProc(0, 0x312, 900, 0)
	if !nativeMode {
		t.Fatal("emergency stop")
	}
	nativeMode = false
	mode = 0
	reset()
}
