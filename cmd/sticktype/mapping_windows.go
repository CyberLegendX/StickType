package main

import (
	"fmt"
	"strconv"
	"strings"
)

type choice struct{ title, action string }

var groups = []struct {
	title string
	items []choice
}{
	{"编辑", []choice{{"复制", "Ctrl+C"}, {"粘贴", "Ctrl+V"}, {"撤销", "Ctrl+Z"}, {"全选", "Ctrl+A"}, {"剪切", "Ctrl+X"}, {"重做", "Ctrl+Y"}, {"保存", "Ctrl+S"}, {"查找", "Ctrl+F"}}},
	{"输入", []choice{{"空格选词", "Space"}, {"退格", "Backspace"}, {"回车", "Enter"}, {"取消", "Escape"}, {"上一页 −", "Minus"}, {"下一页 =", "Equals"}, {"切输入法", "Win+Space"}, {"制表符", "Tab"}}},
	{"鼠标", []choice{{"左键", "MouseLeft"}, {"右键", "MouseRight"}, {"中键", "MouseMiddle"}, {"向上滚动", "WheelUp"}, {"向下滚动", "WheelDown"}, {"后退", "Alt+Left"}, {"前进", "Alt+Right"}}},
	{"系统", []choice{{"切换窗口", "Alt+Tab"}, {"全屏截图", "Win+PrintScreen"}, {"选区截图", "Win+Shift+S"}, {"显示桌面", "Win+D"}, {"文件管理器", "Win+E"}, {"任务视图", "Win+Tab"}, {"打字 / 鼠标", "Mode"}, {"切换纯手柄", nativeAction}}},
	{"导航", []choice{{"上", "Up"}, {"下", "Down"}, {"左", "Left"}, {"右", "Right"}, {"页首", "Home"}, {"页尾", "End"}, {"上翻页", "PageUp"}, {"下翻页", "PageDown"}}},
	{"触控", []choice{{"向左滚动", "WheelLeft"}, {"向右滚动", "WheelRight"}, {"放大", "ZoomIn"}, {"缩小", "ZoomOut"}, {"搜索", "Win+S"}, {"反向切换窗口", "Alt+Shift+Tab"}, {"左侧桌面", "Win+Ctrl+Left"}, {"右侧桌面", "Win+Ctrl+Right"}}},
}

var gesturePages = []struct {
	title string
	items []int
	hint  string
}{
	{"单指", []int{TapGesture, HoldGesture, SwipeLeft, SwipeRight, SwipeUp, SwipeDown}, "抬手时触发单指手势，可在「触控与振动」开启指针"},
	{"双指", []int{TwoTapGesture, TwoHold, TwoLeft, TwoRight, TwoUp, TwoDown, PinchIn, PinchOut}, "滚动和缩放可连续触发，快捷键每次滑动只触发一次"},
	{"扩展", []int{ExtendedTap, ExtendedLeft, ExtendedRight, ExtendedUp, ExtendedDown}, "按住 L1 再用双指轻点或滑动"},
}
var gesturePage int

type padKey struct {
	x, y, w, h int
	name       string
}

var keyDiagram = []padKey{
	{424, 233, 44, 44, "□"}, {473, 281, 44, 44, "×"}, {522, 233, 44, 44, "○"}, {473, 185, 44, 44, "△"},
	{83, 135, 90, 33, "L1"}, {449, 135, 90, 33, "R1"}, {88, 96, 80, 32, "L2"}, {454, 96, 80, 32, "R2"},
	{161, 181, 68, 31, "Create"}, {393, 181, 68, 31, "Options"},
	{184, 307, 63, 63, "L3"}, {375, 307, 63, 63, "R3"}, {285, 295, 52, 44, "PS"}, {235, 168, 152, 103, "触控板"}, {280, 349, 62, 29, "静音"},
	{105, 185, 44, 44, "↑"}, {154, 233, 44, 44, "→"}, {105, 281, 44, 44, "↓"}, {56, 233, 44, 44, "←"},
}
var editMode, selectionKind, primary, secondary, gesture, group int
var act, thresh, speed uintptr
var rings [4]uintptr
var mappingLoading, chooseFirst bool
var keyBlue = rgb(42, 87, 193)
var shell = rgb(208, 221, 221)
var panel = rgb(238, 244, 243)

func mapItem(id int) uintptr { return u("GetDlgItem", editor, num(id)) }
func mapButton(id, x, y, w, h int, name string) {
	v := control(editor, "BUTTON", name, id, x, y, w, h, 0x1000b)
	scale := layouts[editor].scale
	r := scaled(15, scale)
	if id >= 200 && id < 219 && w == h {
		r = scaled(w, scale)
	}
	region := g("CreateRoundRectRgn", 0, 0, num(scaled(w, scale)+1), num(scaled(h, scale)+1), num(r), num(r))
	if region != 0 && u("SetWindowRgn", v, region, 0) == 0 {
		g("DeleteObject", region)
	}
}
func drawMappingButton(dc uintptr, id int, name string, w, h, scale int, state uint32) {
	col, fg := panel, ink
	size := 16
	active := false
	switch {
	case id >= 200 && id < 219:
		i := id - 200
		active = selectionKind != 2 && !chooseFirst && (primary == i || secondary == i)
		col = white
		if i < 4 || i >= 15 {
			size = 24
		}
		if i == 8 || i == 9 {
			size = 13
		}
		if selectionKind == 1 && !chooseFirst && i != primary && draft.Maps[editMode][chord(primary, i)] != "" {
			col = rgb(159, 232, 196)
			fg = accent
		}
	case id >= 220 && id < 228:
		items := gesturePages[gesturePage].items
		active = id-220 < len(items) && gesture == items[id-220]
	case id >= 280 && id < 280+len(gesturePages):
		active = gesturePage == id-280
	case id >= 230 && id < 233:
		active = selectionKind == id-230
	case id >= 240 && id < 242:
		active = editMode == id-240
	case id >= 250 && id < 250+len(groups):
		active = group == id-250
	case id >= 260 && id < 268:
		n := id - 260
		if n < len(groups[group].items) {
			active = groups[group].items[n].action == currentAction()
		}
	}
	if active {
		col, fg = accent, white
	}
	if state&1 != 0 {
		col, fg = ink, white
	}
	base := white
	radius := scaled(16, scale)
	switch {
	case id >= 200 && id < 219:
		i := id - 200
		switch {
		case i < 4 || i >= 15:
			base = rgb(183, 201, 202)
			radius = w
		case i == 10 || i == 11:
			base = muted
			radius = w
		case i == 12 || i == 14:
			base = ink
		case i == 13:
			base = keyBlue
		case i >= 4 && i <= 7:
			if !active && col == white {
				col = muted
				fg = white
			}
		default:
			base = shell
		}
	case id >= 230 && id <= 241 || id == 271:
		base = bg
	}
	if state&4 != 0 {
		col = bg
		fg = muted
	}
	box(dc, 0, 0, w, h, 0, base)
	box(dc, 0, 0, w-1, h-1, radius, col)
	draw(dc, name, 0, 0, w, h, scaled(size, scale), 600, fg, true)
	if state&16 != 0 {
		r := rect{5, 5, int32(w - 5), int32(h - 5)}
		u("DrawFocusRect", dc, ptr(&r))
	}
}
func drawController(dc uintptr) {
	// A closed cubic contour forms the grips and bridge.
	outline := []point{{122, 149}, {60, 152}, {41, 259}, {37, 362}, {33, 454}, {91, 452}, {129, 401}, {154, 366}, {150, 354}, {199, 357}, {258, 370}, {364, 370}, {423, 357}, {472, 354}, {468, 366}, {493, 401}, {531, 452}, {589, 454}, {585, 362}, {581, 259}, {562, 152}, {500, 149}, {410, 137}, {212, 137}, {122, 149}}
	brush := g("CreateSolidBrush", shell)
	old := g("SelectObject", dc, brush)
	g("BeginPath", dc)
	g("PolyBezier", dc, ptr(&outline[0]), num(len(outline)))
	g("CloseFigure", dc)
	g("EndPath", dc)
	g("FillPath", dc)
	g("SelectObject", dc, old)
	g("DeleteObject", brush)
	box(dc, 172, 286, 278, 100, 90, ink)
	box(dc, 227, 161, 168, 117, 27, keyBlue)
	for _, cx := range []int{127, 495} {
		box(dc, cx-77, 178, 154, 154, 154, rgb(183, 201, 202))
	}
	for _, cx := range []int{215, 406} {
		box(dc, cx-39, 300, 78, 78, 78, muted)
	}
}
func bindingKey() string {
	if selectionKind == 1 {
		if secondary < 0 {
			return ""
		}
		return chord(primary, secondary)
	}
	return chord(primary)
}
func currentAction() string {
	if selectionKind == 2 {
		return draft.Touch.Actions[editMode][gesture]
	}
	return draft.Maps[editMode][bindingKey()]
}
func actionTitle(a string) string {
	if a == "" {
		return "未绑定"
	}
	for _, cat := range groups {
		for _, v := range cat.items {
			if v.action == a {
				return v.title
			}
		}
	}
	return a
}
func updateAction(s string) {
	if selectionKind == 2 {
		draft.Touch.Actions[editMode][gesture] = s
		for i, k := range gesturePages[gesturePage].items {
			if k == gesture {
				setText(mapItem(220+i), gestureNames[k]+"  ·  "+actionTitle(s))
			}
		}
	} else if k := bindingKey(); k != "" {
		if s == "" {
			delete(draft.Maps[editMode], k)
		} else {
			draft.Maps[editMode][k] = s
		}
	}
	refresh(editor)
	for i := 0; i < 8; i++ {
		refresh(mapItem(260 + i))
	}
}
func renderChoices() {
	for i := range groups {
		refresh(mapItem(250 + i))
	}
	for i := 0; i < 8; i++ {
		h := mapItem(260 + i)
		if i >= len(groups[group].items) {
			show(h, 0)
			continue
		}
		item := groups[group].items[i]
		if selectionKind == 2 && item.action == nativeAction {
			show(h, 0)
			continue
		}
		setText(h, item.title)
		show(h, 5)
		u("EnableWindow", h, boolValue(selectionKind != 1 || secondary >= 0))
		refresh(h)
	}
}
func syncSelection() {
	a := currentAction()
	for i, cat := range groups {
		for _, v := range cat.items {
			if v.action == a {
				group = i
			}
		}
	}
	mappingLoading = true
	setText(act, a)
	mappingLoading = false
	enabled := boolValue(selectionKind != 1 || secondary >= 0)
	u("EnableWindow", act, enabled)
	u("EnableWindow", mapItem(270), enabled)
	for i := range keyDiagram {
		h := mapItem(200 + i)
		show(h, int(boolValue(selectionKind != 2))*5)
		refresh(h)
	}
	for i := range gesturePages {
		show(mapItem(280+i), int(boolValue(selectionKind == 2))*5)
		refresh(mapItem(280 + i))
	}
	items := gesturePages[gesturePage].items
	for i := 0; i < 8; i++ {
		h := mapItem(220 + i)
		if selectionKind != 2 || i >= len(items) {
			show(h, 0)
			continue
		}
		k := items[i]
		setText(h, gestureNames[k]+"  ·  "+actionTitle(draft.Touch.Actions[editMode][k]))
		show(h, 5)
		refresh(h)
	}
	for _, i := range []int{230, 231, 232, 240, 241} {
		refresh(mapItem(i))
	}
	renderChoices()
	refresh(editor)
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
	editor = framed("StickTypeSettings", "按键映射 · 双弦", 1060, 650, mainWin, false)
	if editor == 0 {
		return
	}
	editing = true
	reset()
	rounded(editor)
	u("EnableWindow", mainWin, 0)
	chooseFirst = false
	gesturePage = 0
	editMode, selectionKind, primary, secondary, gesture, group = mode, 0, 5, -1, 0, 0
	for i, s := range []string{"单键", "组合键", "手势"} {
		mapButton(230+i, 283+i*105, 21, 97, 39, s)
	}
	for i, s := range []string{"打字模式", "鼠标模式"} {
		mapButton(240+i, 761+i*140, 21, 133, 39, s)
	}
	for i, k := range keyDiagram {
		mapButton(200+i, k.x, k.y, k.w, k.h, k.name)
	}
	for i, page := range gesturePages {
		mapButton(280+i, 47+i*180, 96, 167, 39, page.title)
	}
	for i := 0; i < 8; i++ {
		mapButton(220+i, 47+(i%2)*270, 157+(i/2)*66, 257, 53, "")
	}
	for i, cat := range groups {
		mapButton(250+i, 640+i*65, 155, 58, 36, cat.title)
	}
	for i := 0; i < 8; i++ {
		mapButton(260+i, 640+(i%2)*195, 207+(i/2)*47, 187, 40, "")
	}
	act = edit("", 54, 640, 425, 274)
	mapButton(270, 926, 420, 95, 36, "清除")
	thresh = edit(strconv.Itoa(cfg.Threshold), 56, 35, 541, 92)
	speed = edit(strconv.Itoa(cfg.Speed), 57, 152, 541, 108)
	mapButton(271, 285, 537, 124, 35, "设为换层键")
	for i, r := range cfg.Rings {
		rings[i] = edit(r, 80+i, 605+i%2*215, 506+i/2*40, 198)
	}
	button(editor, "取消", 72, 780, 594, 103)
	button(editor, "保存并应用", 71, 895, 594, 145)
	syncSelection()
	show(editor, 5)
	u("SetForegroundWindow", editor)
}
func drawMapping(dc uintptr, w, h int) {
	box(dc, 0, 0, w, h, 0, bg)
	draw(dc, "按键映射", 23, 12, 253, 51, 28, 700, ink, false)
	box(dc, 18, 76, 586, 397, 24, white)
	box(dc, 618, 76, 424, 397, 24, white)
	name := buttons[primary]
	hint := "点击手柄上的按键，在右侧选择功能"
	if selectionKind == 2 {
		name = gestureNames[gesture]
		hint = gesturePages[gesturePage].hint
		if gesturePage == 0 && draft.Touch.Pointer[editMode] {
			hint = "单指移动指针已开启，四向滑动暂时停用，轻点和长触仍有效"
		}
		if gesturePage == 2 && draft.Touch.Dwell {
			hint += fmt.Sprintf("，也可双指停留 %d 毫秒后滑动", draft.Touch.HoldMillis)
		}
		if !draft.Touch.Enabled {
			hint = "手势已关闭，可在「触控与振动」中启用"
		}
	} else {
		drawController(dc)
		if selectionKind == 1 {
			hint = "已选 " + name + "，再点第二个键。浅绿色表示已有组合"
			if chooseFirst {
				name = "选择组合键"
				hint = "依次点选两个手柄按键"
			}
			if secondary >= 0 {
				name += " + " + buttons[secondary]
				hint = "点另一个键开始新组合"
			}
		}
	}
	draw(dc, hint, 29, 433, 563, 32, 16, 500, muted, true)
	draw(dc, name, 640, 87, 385, 34, 23, 700, ink, false)
	result := actionTitle(currentAction())
	if selectionKind == 1 && secondary < 0 {
		result = "等待选择第二个键"
		if chooseFirst {
			result = "等待选择第一个键"
		}
	}
	draw(dc, result, 640, 120, 380, 26, 16, 600, accent, false)
	draw(dc, "自定义快捷键  ·  如 Ctrl+Shift+S", 640, 392, 378, 27, 15, 500, muted, false)
	for i, t := range []string{"出字阈值 %", "鼠标速度", "换层键  " + buttons[draft.Layer]} {
		draw(dc, t, []int{35, 152, 285}[i], 501, 135, 30, 16, 600, ink, false)
	}
	draw(dc, "主层", 540, 505, 60, 28, 16, 600, muted, false)
	draw(dc, "扩展", 540, 545, 60, 28, 16, 600, muted, false)
	draw(dc, "左、右摇杆各 8 个字符，从正上方顺时针排列", 541, 476, 495, 25, 14, 400, muted, false)
	draw(dc, "设置期间暂停键鼠输出", 25, 594, 450, 35, 15, 500, muted, false)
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
		paint(h, drawMapping)
		return 0
	case 0x111:
		id := int(w & 65535)
		switch {
		case id == 54 && w>>16 == 0x300 && !mappingLoading:
			updateAction(strings.TrimSpace(readText(act)))
		case id >= 200 && id < 219:
			n := id - 200
			if selectionKind == 1 && !chooseFirst && secondary < 0 && primary != n {
				secondary = n
			} else {
				primary = n
				chooseFirst = false
				secondary = -1
			}
			syncSelection()
		case id >= 280 && id < 280+len(gesturePages):
			gesturePage = id - 280
			gesture = gesturePages[gesturePage].items[0]
			syncSelection()
		case id >= 220 && id < 220+len(gesturePages[gesturePage].items):
			gesture = gesturePages[gesturePage].items[id-220]
			syncSelection()
		case id >= 230 && id < 233:
			selectionKind = id - 230
			chooseFirst = selectionKind == 1
			secondary = -1
			syncSelection()
		case id == 240 || id == 241:
			editMode = id - 240
			syncSelection()
		case id >= 250 && id < 250+len(groups):
			group = id - 250
			renderChoices()
		case id >= 260 && id < 268:
			n := id - 260
			if n < len(groups[group].items) {
				updateAction(groups[group].items[n].action)
				syncSelection()
			}
		case id == 270:
			updateAction("")
			syncSelection()
		case id == 271:
			if selectionKind != 0 {
				notice(h, "先在“单键”中点选换层键")
				return 0
			}
			draft.Layer = primary
			refresh(h)
		case id == 71:
			draft.Threshold, _ = strconv.Atoi(readText(thresh))
			draft.Speed, _ = strconv.Atoi(readText(speed))
			for i, v := range rings {
				draft.Rings[i] = strings.ToLower(strings.TrimSpace(readText(v)))
			}
			if e := save(draft); e != nil {
				notice(h, fmt.Sprintf("请检查映射设置。%v", e))
				return 0
			}
			cfg = draft
			statusNote = ""
			closeEditor()
		case id == 72 || id == 2:
			closeEditor()
		}
		return 0
	}
	return u("DefWindowProcW", h, m, w, l)
}
