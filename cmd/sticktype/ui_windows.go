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
	v := window(0, c, t, 0x50000000|style, x, y, w, height, h, uintptr(id))
	send(v, 0x30, font(15, 400), 1)
	return v
}
func button(h uintptr, t string, id, x, y, w int) uintptr {
	return control(h, "BUTTON", t, id, x, y, w, 36, 0x1000b)
}
func initHome() {
	homeMode = button(mainWin, "", 11, 28, 478, 162)
	homePause = button(mainWin, "", 12, 202, 478, 110)
	button(mainWin, "触控与振动", 14, 334, 478, 151)
	button(mainWin, "自定义映射", 13, 497, 478, 155)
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
	d := (*struct {
		Type, ID, Item, Action, State uint32
		H, DC                         uintptr
		R                             rect
		Data                          uintptr
	})(unsafe.Pointer(lp))
	w, h := int(d.R.R-d.R.L), int(d.R.B-d.R.T)
	col, fg := light, accent
	if d.ID == 11 || d.ID == 61 || d.ID == 71 {
		col, fg = accent, white
	}
	if d.State&1 != 0 {
		col, fg = muted, white
	}
	box(d.DC, 0, 0, w, h, 0, bg)
	box(d.DC, 0, 0, w-1, h-1, 14, col)
	draw(d.DC, readText(d.H), 0, 0, w, h, 15, 600, fg, true)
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
		sz := 32
		if compact {
			sz = 23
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
	draw(dc, layer, 0, 4, w, 24, 13, 600, muted, true)
	wheel(dc, 95, 88, 48, 0, true)
	wheel(dc, w-95, 88, 48, 1, true)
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
	box(dc, 521, 32, 131, 32, 32, light)
	draw(dc, state, 521, 32, 131, 32, 14, 600, accent, true)
	box(dc, 28, 92, 624, 266, 24, white)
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
		draw(dc, layer, 480, 112, 146, 24, 14, 600, accent, true)
		wheel(dc, 186, 232, 62, 0, false)
		wheel(dc, 494, 232, 62, 1, false)
		draw(dc, "左摇杆", 116, 319, 140, 26, 15, 600, muted, true)
		draw(dc, "右摇杆", 424, 319, 140, 26, 15, 600, muted, true)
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
	draw(dc, line, 30, 366, 625, 28, 16, 600, ink, false)
	draw(dc, sub, 30, 395, 625, 23, 14, 400, muted, false)
	draw(dc, shortcutsHint(), 30, 424, 625, 23, 14, 600, accent, false)
	draw(dc, nativeHint(), 30, 448, 625, 23, 14, 500, muted, false)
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
var edMode, list, b1, b2, act, layerKey, thresh, speed uintptr
var rows []int
var rings [4]uintptr

func combo(t []string, id, x, y, w int, edit bool) uintptr {
	style := uintptr(0x210103)
	if edit {
		style = 0x210102
	}
	h := control(editor, "COMBOBOX", "", id, x, y, w, 240, style)
	for _, v := range t {
		sendString(h, 0x143, v)
	}
	selectItem(h, 0)
	return h
}
func index(h uintptr) int         { return int(int32(send(h, 0x147, 0, 0))) }
func selectItem(h uintptr, n int) { send(h, 0x14e, num(n), 0) }
func edit(t string, id, x, y, w int) uintptr {
	h := control(editor, "EDIT", t, id, x, y, w, 26, 0x810080)
	return h
}
func openEditor() {
	if editing {
		return
	}
	draft = cfg
	for i, m := range cfg.Maps {
		draft.Maps[i] = map[string]string{}
		for k, v := range m {
			draft.Maps[i][k] = v
		}
	}
	editor = framed("StickTypeSettings", "自定义映射 · 双弦", 724, 564, mainWin, false)
	if editor == 0 {
		return
	}
	editing = true
	reset()
	rounded(editor)
	u("EnableWindow", mainWin, 0)
	edMode = combo(titles[:], 50, 24, 63, 270, false)
	selectItem(edMode, mode)
	list = control(editor, "LISTBOX", "", 51, 24, 99, 270, 322, 0xa10101)
	b1 = combo(buttons, 52, 316, 98, 168, false)
	b2 = combo(append([]string{"无"}, buttons...), 53, 502, 98, 192, false)
	act = combo([]string{"Space", "Backspace", "Enter", "Escape", "Ctrl+C", "Ctrl+V", "Ctrl+Z", "Ctrl+A", "Win+Space", "Win+PrintScreen", "Alt+Tab", "Win+Shift+S", nativeAction, "Mode", "MouseLeft", "MouseRight", "MouseMiddle", "WheelUp", "WheelDown", "Tab", "PageUp", "PageDown", "Minus", "Equals"}, 54, 316, 163, 378, true)
	button(editor, "写入映射", 61, 316, 231, 133)
	button(editor, "移除所选", 62, 462, 231, 133)
	layerKey = combo(buttons, 55, 316, 319, 108, false)
	selectItem(layerKey, cfg.Layer)
	thresh = edit(strconv.Itoa(cfg.Threshold), 56, 440, 319, 95)
	speed = edit(strconv.Itoa(cfg.Speed), 57, 555, 319, 140)
	for i, r := range cfg.Rings {
		rings[i] = edit(r, 80+i, 316+i%2*194, 390+i/2*42, 181)
	}
	button(editor, "保存并应用", 71, 547, 503, 148)
	button(editor, "取消", 72, 437, 503, 98)
	fillList()
	show(editor, 5)
	u("SetForegroundWindow", editor)
	u("SetFocus", edMode)
}
func fillList() {
	m := draft.Maps[index(edMode)]
	rows = nil
	for k := range m {
		n, _ := strconv.Atoi(k)
		rows = append(rows, n)
	}
	sort.Ints(rows)
	send(list, 0x184, 0, 0)
	for _, n := range rows {
		sendString(list, 0x180, label(uint32(n))+"   →   "+displayAction(m[strconv.Itoa(n)]))
	}
}
func loadRow() {
	i := int(int32(send(list, 0x188, 0, 0)))
	if i < 0 || i >= len(rows) {
		return
	}
	n := rows[i]
	found := false
	selectItem(b2, 0)
	for j := range buttons {
		if n&(1<<j) != 0 {
			if !found {
				selectItem(b1, j)
				found = true
			} else {
				selectItem(b2, j+1)
			}
		}
	}
	setText(act, draft.Maps[index(edMode)][strconv.Itoa(n)])
}
func closeEditor() {
	editing = false
	u("EnableWindow", mainWin, 1)
	u("DestroyWindow", editor)
	editor = 0
	u("SetForegroundWindow", mainWin)
	reset()
}
func editProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x10:
		closeEditor()
		return 0
	case 0x2b:
		drawButton(l)
		return 1
	case 0x14:
		return 1
	case 0xf:
		paint(h, func(dc uintptr, w, h int) {
			box(dc, 0, 0, w, h, 0, bg)
			draw(dc, "自定义映射", 24, 12, 400, 40, 25, 700, ink, false)
			draw(dc, "手柄按键", 316, 67, 170, 26, 14, 600, muted, false)
			draw(dc, "组合按键（可选）", 502, 67, 192, 26, 14, 600, muted, false)
			draw(dc, "输出动作或键盘快捷键", 316, 132, 376, 26, 14, 600, muted, false)
			draw(dc, "可选“切换纯手柄”，也可输入 Win+PrtSc 等快捷键", 316, 194, 380, 25, 13, 400, muted, false)
			draw(dc, "字母层按键", 316, 287, 120, 26, 14, 600, muted, false)
			draw(dc, "出字阈值 %", 440, 287, 111, 26, 14, 600, muted, false)
			draw(dc, "鼠标速度 px/s", 555, 287, 148, 26, 14, 600, muted, false)
			draw(dc, "字母圈 · 从正上方顺时针，各 8 个字符", 316, 357, 380, 26, 14, 600, muted, false)
			draw(dc, "上排为主层，下排为扩展层；左、右列对应两个摇杆。", 316, 462, 395, 25, 13, 400, muted, false)
			draw(dc, "选择映射即可查看或修改。", 24, 430, 282, 25, 14, 400, muted, false)
			draw(dc, "设置期间已暂停手柄输出", 24, 506, 300, 27, 14, 600, accent, false)
		})
		return 0
	case 0x111:
		id, code := w&65535, w>>16
		switch id {
		case 50:
			if code == 1 {
				fillList()
			}
		case 51:
			if code == 1 {
				loadRow()
			}
		case 61:
			a := strings.TrimSpace(readText(act))
			if e := validButtonAction(a); e != nil {
				notice(h, e.Error())
				return 0
			}
			i, j := index(b1), index(b2)-1
			if i == j {
				notice(h, "请选两个不同的手柄按键")
				return 0
			}
			k := chord(i)
			if j >= 0 {
				k = chord(i, j)
			}
			draft.Maps[index(edMode)][k] = a
			fillList()
		case 62:
			i := int(int32(send(list, 0x188, 0, 0)))
			if i >= 0 && i < len(rows) {
				delete(draft.Maps[index(edMode)], strconv.Itoa(rows[i]))
				fillList()
			}
		case 71:
			draft.Layer = index(layerKey)
			draft.Threshold, _ = strconv.Atoi(readText(thresh))
			draft.Speed, _ = strconv.Atoi(readText(speed))
			for i, v := range rings {
				draft.Rings[i] = strings.ToLower(strings.TrimSpace(readText(v)))
			}
			if e := save(draft); e != nil {
				notice(h, e.Error())
				return 0
			}
			cfg = draft
			statusNote = ""
			closeEditor()
		case 72, 2:
			closeEditor()
		}
		return 0
	}
	return u("DefWindowProcW", h, m, w, l)
}
