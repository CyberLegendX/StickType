package main

import (
	"fmt"
	"math/bits"
	"sort"
	"strconv"
	"strings"
	"unsafe"
)

var homeMode, homePause uintptr
var titles = [2]string{"双摇杆打字", "鼠标控制"}

func control(h uintptr, c, t string, id, x, y, w, height int, style uintptr) uintptr {
	scale := layouts[h].scale
	v := window(0, c, t, 0x50000000|style, scaled(x, scale), scaled(y, scale), scaled(w, scale), scaled(height, scale), h, uintptr(id))
	send(v, 0x30, font(scaled(16, scale), 400), 1)
	return v
}
func button(h uintptr, t string, id, x, y, w int) uintptr {
	return control(h, "BUTTON", t, id, x, y, w, 36, 0x1000b)
}
func initHome() {
	homeMode = button(mainWin, "", 11, 24, 526, 148)
	homePause = button(mainWin, "", 12, 182, 526, 113)
	button(mainWin, "触控与振动", 14, 420, 526, 144)
	button(mainWin, "显示设置", 15, 305, 526, 105)
	button(mainWin, "按键映射", 13, 574, 526, 142)
}
func updateControls() {
	setText(homeMode, []string{"切换到鼠标", "切换到打字"}[mode])
	s := "纯手柄"
	if nativeMode {
		s = "恢复键鼠"
	}
	setText(homePause, s)
	u("EnableWindow", homeMode, boolValue(!nativeMode))
	refresh(mainWin)
}
func drawButton(lp uintptr) {
	if lp == 0 {
		return
	}
	// Snapshot the borrowed DRAWITEMSTRUCT before any nested window messages.
	var d struct {
		Type, ID, Item, Action, State uint32
		H, DC                         uintptr
		R                             rect
		Data                          uintptr
	}
	call(kernel, "RtlMoveMemory", ptr(&d), lp, unsafe.Sizeof(d))
	w, h := int(d.R.R-d.R.L), int(d.R.B-d.R.T)
	scale := layouts[u("GetParent", d.H)].scale
	if scale == 0 {
		scale = 100
	}
	col, fg := light, accent
	if d.ID == 11 || d.ID == 161 || d.ID == 71 {
		col, fg = accent, white
	}
	if d.ID >= 200 && d.ID < 400 {
		drawMappingButton(d.DC, int(d.ID), readText(d.H), w, h, scale, d.State)
		return
	}
	if d.State&4 != 0 {
		col, fg = bg, muted
	}
	if d.State&1 != 0 {
		col, fg = muted, white
	}
	box(d.DC, 0, 0, w, h, 0, bg)
	box(d.DC, 0, 0, w-1, h-1, 14, col)
	draw(d.DC, readText(d.H), 0, 0, w, h, scaled(16, scale), 600, fg, true)
	if d.State&16 != 0 {
		r := rect{4, 4, int32(w - 4), int32(h - 4)}
		u("DrawFocusRect", d.DC, ptr(&r))
	}
}
func wheel(dc uintptr, x, y, r, side int, compact bool) {
	idx := side
	if alt {
		idx += 2
	}
	ring := cfg.Rings[idx]
	for n := 0; n < 8; n++ {
		px, py := polar(x, y, r, n)
		col, fg := light, ink
		if sticks[side].Sector == n {
			col, fg = accent, white
		}
		sz := 40
		if compact {
			sz = 35
		}
		box(dc, px-sz/2, py-sz/2, sz, sz, sz, col)
		draw(dc, strings.ToUpper(ring[n:n+1]), px-sz/2, py-sz/2, sz, sz, sz*55/100, 600, fg, true)
	}
	center := []string{"L", "R"}[side]
	size := 16
	col := muted
	if n := sticks[side].Sector; n >= 0 {
		center = strings.ToUpper(ring[n : n+1])
		size = 24
		col = accent
	}
	draw(dc, center, x-18, y-17, 36, 34, size, 700, col, true)
}
func drawOverlay(dc uintptr, w, h int) {
	if overlayNotice != "" {
		box(dc, 0, 0, w, h, 0, accent)
		draw(dc, overlayNotice, 0, 0, w, h, 18, 600, white, true)
		return
	}
	box(dc, 0, 0, w, h, 0, bg)
	layer := "主字母层"
	if alt {
		layer = "扩展字母层"
	}
	draw(dc, layer, 0, 3, w, 24, 15, 600, muted, true)
	wheel(dc, 99, 109, 64, 0, true)
	wheel(dc, w-99, 109, 64, 1, true)
}
func drawHome(dc uintptr, w, h int) {
	box(dc, 0, 0, w, h, 0, bg)
	box(dc, 28, 25, 47, 47, 16, accent)
	draw(dc, "弦", 28, 25, 47, 47, 21, 700, white, true)
	draw(dc, "双弦", 88, 20, 112, 36, 27, 700, ink, false)
	draw(dc, "DualSense 键鼠映射", 89, 53, 220, 21, 14, 400, muted, false)
	state := "等待手柄"
	if conn != 0 {
		state = "手柄已连接"
	}
	if nativeMode {
		state = "纯手柄模式"
	}
	box(dc, 579, 32, 137, 32, 32, light)
	draw(dc, state, 579, 32, 137, 32, 14, 600, accent, true)
	box(dc, 24, 92, 692, 310, 24, white)
	if nativeMode {
		draw(dc, "纯手柄输入", 50, 117, 565, 40, 24, 700, ink, false)
		draw(dc, "游戏直接读取 DualSense 按键、摇杆和触控板。", 50, 184, 565, 35, 18, 500, muted, false)
		draw(dc, "返回后继续使用“"+titles[mode]+"”。", 50, 230, 565, 30, 16, 500, muted, false)
		draw(dc, nativeHint(), 50, 290, 565, 33, 19, 600, accent, false)
		return
	}
	draw(dc, titles[mode], 49, 107, 250, 34, 21, 700, ink, false)
	if mode == 0 {
		layer := "主字母层"
		if alt {
			layer = "扩展字母层"
		}
		draw(dc, layer, 545, 112, 146, 24, 14, 600, accent, true)
		wheel(dc, 202, 252, 80, 0, false)
		wheel(dc, 538, 252, 80, 1, false)
		draw(dc, "左摇杆", 132, 362, 140, 26, 15, 600, muted, true)
		draw(dc, "右摇杆", 468, 362, 140, 26, 15, 600, muted, true)
	} else {
		draw(dc, "右摇杆", 53, 166, 120, 39, 25, 700, ink, false)
		draw(dc, "移动指针", 190, 170, 220, 33, 18, 500, muted, false)
		draw(dc, fmt.Sprintf("速度上限  %d 像素 / 秒", cfg.Speed), 53, 219, 480, 32, 16, 400, muted, false)
		draw(dc, mouseHint(), 53, 281, 570, 36, 16, 600, accent, false)
	}
	line := fmt.Sprintf("轻推预览  ·  推至 %d%% 出字  ·  回中后可再次输入", cfg.Threshold)
	if mode == 1 {
		line = "轻推微调指针，推得越远移动越快。"
	}
	sub := "按住 " + buttons[cfg.Layer] + " 切换字母层"
	if mode == 1 {
		sub = "在「自定义映射」中设置点击、滚轮和快捷键"
	}
	if conn == 0 {
		sub = "通过 USB 或蓝牙连接 DualSense 手柄"
	}
	if statusNote != "" {
		sub = statusNote
	}
	draw(dc, line, 30, 409, 685, 28, 16, 600, ink, false)
	draw(dc, sub, 30, 438, 685, 23, 14, 400, muted, false)
	draw(dc, shortcutsHint(), 30, 466, 685, 23, 14, 600, accent, false)
	draw(dc, nativeHint(), 30, 490, 380, 23, 15, 500, muted, false)
	if emergencyKey {
		draw(dc, "紧急停止   Ctrl + Alt + F11", 475, 490, 240, 23, 14, 600, accent, true)
	}
}
func boolValue(v bool) uintptr {
	if v {
		return 1
	}
	return 0
}
func easiestBinding(a string) string {
	var best uint32
	for k, v := range cfg.Maps[mode] {
		if !strings.EqualFold(a, v) {
			continue
		}
		n, _ := strconv.Atoi(k)
		b := uint32(n)
		if best == 0 || bits.OnesCount32(b) < bits.OnesCount32(best) || (bits.OnesCount32(b) == bits.OnesCount32(best) && b < best) {
			best = b
		}
	}
	return label(best)
}
func nativeHint() string {
	target := "纯手柄"
	if nativeMode {
		target = "键鼠映射"
	}
	if k := easiestBinding(nativeAction); k != "" {
		return k + "    切换到" + target
	}
	return "使用下方按钮切换到" + target
}
func shortcutsHint() string {
	var items []string
	for _, v := range [][2]string{{"Win+Space", "输入法"}, {"Ctrl+C", "复制"}, {"Win+PrintScreen", "全屏截图"}} {
		if k := easiestBinding(v[0]); k != "" {
			items = append(items, k+"  "+v[1])
		}
	}
	return strings.Join(items, "       ")
}
func mouseHint() string {
	v := []string{}
	for _, a := range []string{"MouseLeft", "MouseRight"} {
		ks := []int{}
		for k, s := range cfg.Maps[1] {
			if s == a {
				n, _ := strconv.Atoi(k)
				ks = append(ks, n)
			}
		}
		sort.Ints(ks)
		if len(ks) > 0 {
			v = append(v, label(uint32(ks[0]))+"  "+displayAction(a))
		}
	}
	return strings.Join(v, "      ")
}
func displayAction(a string) string {
	m := map[string]string{"Mode": "切换模式", "MouseLeft": "鼠标左键", "MouseRight": "鼠标右键", "MouseMiddle": "鼠标中键", "WheelUp": "滚轮向上", "WheelDown": "滚轮向下", "Space": "空格 / 首选词", "Backspace": "退格", "Enter": "回车", "Escape": "取消", "Minus": "− / 上一页", "Equals": "= / 下一页"}
	if s := m[a]; s != "" {
		return s
	}
	return a
}

var draft Config

func edit(t string, id, x, y, w int) uintptr {
	h := control(editor, "EDIT", t, id, x, y, w, 26, 0x810080)
	return h
}
func closeEditor() {
	editing = false
	previewDisplay = nil
	delete(layouts, editor)
	u("EnableWindow", mainWin, 1)
	u("DestroyWindow", editor)
	editor = 0
	u("SetForegroundWindow", mainWin)
	reset()
}
