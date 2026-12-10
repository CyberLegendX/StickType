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
	selectItem(item(d, 52), 11)
	selectItem(item(d, 53), 1)
	setText(item(d, 54), "Ctrl+Shift+S")
	cmd(d, 61)
	setText(item(d, 56), "81")
	cmd(d, 71)
	if find("StickTypeSettings") != 0 {
		t.Fatal("save failed")
	}
	b, e := os.ReadFile(filepath.Join(os.Getenv("LOCALAPPDATA"), "StickType", "settings.json"))
	var c Config
	if e != nil || json.Unmarshal(b, &c) != nil || c.Maps[0][chord(11, 0)] != "Ctrl+Shift+S" || c.Threshold != 81 {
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
	setText(item(d, 110), "Ctrl+Shift+P")
	setText(item(d, 105), "32")
	selectItem(item(d, 102), 1)
	send(d, 0x111, 102|(1<<16), item(d, 102))
	setText(item(d, 110), "MouseMiddle")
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
	cmd(h, 14)
	d = find("StickTypeTouch")
	setText(item(d, 130), "5")
	cmd(d, 160)
	after, _ := os.ReadFile(configFile())
	if string(after) != string(b) {
		t.Fatal("cancel persisted edits")
	}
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
	data, _ = json.Marshal(raw)
	if err := os.MkdirAll(filepath.Dir(configFile()), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configFile(), data, 0600); err != nil {
		t.Fatal(err)
	}
	load()
	if cfg.Threshold != 88 || cfg.Maps[1][chord(7)] != "" || cfg.Touch != defaultTouch() || cfg.Haptics != defaultHaptics() {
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
