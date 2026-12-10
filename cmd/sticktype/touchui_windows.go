package main

import (
	"fmt"
	"strconv"
	"strings"
)

var touchMode, touchOn, motorOn, swipeEdit, slopEdit, holdEdit uintptr
var gestureEdits [gestureCount]uintptr
var pulseEdits [feedbackCount][4]uintptr
var shownMode int
var outputStatus string
var actionOptions = []string{"停用", "空格 / 首选词", "退格", "回车", "取消", "鼠标左键", "鼠标右键", "鼠标中键", "滚轮向上", "滚轮向下", "切换模式", "− / 上一页", "= / 下一页", "Up", "Down", "Left", "Right", "Ctrl+C", "Ctrl+V", "Ctrl+Z", "Alt+Left", "Alt+Right", "PageUp", "PageDown", "Win+Space", "Win+PrintScreen", "Win+Shift+S"}
var optionValues = []string{"", "Space", "Backspace", "Enter", "Escape", "MouseLeft", "MouseRight", "MouseMiddle", "WheelUp", "WheelDown", "Mode", "Minus", "Equals", "Up", "Down", "Left", "Right", "Ctrl+C", "Ctrl+V", "Ctrl+Z", "Alt+Left", "Alt+Right", "PageUp", "PageDown", "Win+Space", "Win+PrintScreen", "Win+Shift+S"}

func actionValue(s string) string {
	s = strings.TrimSpace(s)
	for i, v := range actionOptions {
		if s == v {
			return optionValues[i]
		}
	}
	return s
}
func check(t string, id, x, y, w int, b bool) uintptr {
	v := control(editor, "BUTTON", t, id, x, y, w, 26, 0x10003)
	if b {
		send(v, 0xf1, 1, 0)
	}
	return v
}
func checked(h uintptr) bool { return send(h, 0xf0, 0, 0) == 1 }
func loadGestureFields() {
	for i, a := range draft.Touch.Actions[shownMode] {
		s := a
		for j, v := range optionValues {
			if a == v {
				s = actionOptions[j]
				break
			}
		}
		setText(gestureEdits[i], s)
	}
}
func storeGestureFields() {
	for i, h := range gestureEdits {
		draft.Touch.Actions[shownMode][i] = actionValue(readText(h))
	}
}
func openTouchEditor() {
	if editing {
		return
	}
	editor = framed("StickTypeTouch", "触控与振动 · 双弦", 806, 554, mainWin, false)
	if editor == 0 {
		return
	}
	editing = true
	draft = cfg
	reset()
	rounded(editor)
	u("EnableWindow", mainWin, 0)
	touchOn = check("启用触控手势", 100, 32, 63, 153, cfg.Touch.Enabled)
	motorOn = check("启用振动反馈", 101, 418, 63, 170, cfg.Haptics.Enabled)
	touchMode = combo(titles[:], 102, 186, 62, 184, false)
	shownMode = mode
	selectItem(touchMode, mode)
	for i := range gestureEdits {
		gestureEdits[i] = combo(actionOptions, 110+i, 139, 113+i*35, 231, true)
	}
	loadGestureFields()
	for i, p := range cfg.Haptics.Events {
		for j, v := range []int{p.Left, p.Right, p.Millis, p.Count} {
			pulseEdits[i][j] = edit(strconv.Itoa(v), 130+i*4+j, 493+j*54, 155+i*51, 48)
		}
		button(editor, "试振", 150+i, 711, 150+i*51, 58)
	}
	slopEdit = edit(strconv.Itoa(cfg.Touch.SlopPercent), 104, 33, 423, 95)
	swipeEdit = edit(strconv.Itoa(cfg.Touch.SwipePercent), 105, 148, 423, 95)
	holdEdit = edit(strconv.Itoa(cfg.Touch.HoldMillis), 106, 262, 423, 108)
	button(editor, "取消", 160, 561, 496, 83)
	button(editor, "保存并应用", 161, 655, 496, 127)
	outputStatus = hardwareState()
	u("SetTimer", editor, 2, 400, 0)
	show(editor, 5)
	u("SetFocus", touchMode)
}
func readInt(h uintptr, label string) (int, error) {
	v, e := strconv.Atoi(strings.TrimSpace(readText(h)))
	if e != nil {
		return 0, fmt.Errorf("%s需要填写整数", label)
	}
	return v, nil
}
func readPulse(i int) (Pulse, error) {
	var p Pulse
	for j, f := range []*int{&p.Left, &p.Right, &p.Millis, &p.Count} {
		v, e := readInt(pulseEdits[i][j], feedbackNames[i])
		if e != nil {
			return p, e
		}
		*f = v
	}
	return p, p.validate()
}
func storeTouch() error {
	storeGestureFields()
	draft.Touch.Enabled = checked(touchOn)
	draft.Haptics.Enabled = checked(motorOn)
	var e error
	if draft.Touch.SlopPercent, e = readInt(slopEdit, "轻点容差"); e != nil {
		return e
	}
	if draft.Touch.SwipePercent, e = readInt(swipeEdit, "滑动距离"); e != nil {
		return e
	}
	if draft.Touch.HoldMillis, e = readInt(holdEdit, "长触时间"); e != nil {
		return e
	}
	for i := range pulseEdits {
		p, e := readPulse(i)
		if e != nil {
			return fmt.Errorf("%s：%w", feedbackNames[i], e)
		}
		draft.Haptics.Events[i] = p
	}
	return save(draft)
}
func drawTouch(dc uintptr, w, h int) {
	box(dc, 0, 0, w, h, 0, bg)
	draw(dc, "触控与振动", 24, 10, 400, 42, 26, 700, ink, false)
	box(dc, 18, 98, 371, 380, 20, white)
	box(dc, 402, 98, 385, 380, 20, white)
	for i, name := range gestureNames {
		draw(dc, name, 33, 111+i*35, 102, 27, 15, 500, ink, false)
	}
	draw(dc, "抬手触发。可选动作，也可输入 Ctrl+S 等快捷键。", 33, 358, 350, 24, 13, 400, muted, false)
	for i, name := range []string{"轻点容差 %", "滑动距离 %", "长触时间 ms"} {
		draw(dc, name, 33+i*115, 393, 110, 24, 14, 600, muted, false)
	}
	for j, name := range []string{"左 %", "右 %", "毫秒", "次数"} {
		draw(dc, name, 493+j*54, 112, 49, 26, 14, 600, muted, true)
	}
	for i, name := range feedbackNames {
		draw(dc, name, 416, 154+i*51, 76, 28, 15, 500, ink, false)
	}
	draw(dc, "左右强度均为 0，可关闭该事件的反馈。", 418, 369, 350, 24, 14, 400, muted, false)
	draw(dc, "每次 15–500 毫秒，可连续振动 1–3 次。", 418, 399, 350, 24, 14, 400, muted, false)
	draw(dc, outputStatus, 26, 496, 522, 35, 14, 500, muted, false)
}
func touchProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x10:
		closeEditor()
		return 0
	case 0xf:
		paint(h, drawTouch)
		return 0
	case 0x14:
		return 1
	case 0x2b:
		drawButton(l)
		return 1
	case 0x113:
		s := hardwareState()
		if outputStatus != s {
			outputStatus = s
			refresh(h)
		}
		return 0
	case 0x111:
		id := int(w & 65535)
		switch {
		case id == 102 && w>>16 == 1:
			storeGestureFields()
			shownMode = index(touchMode)
			loadGestureFields()
		case id >= 150 && id < 150+feedbackCount:
			p, e := readPulse(id - 150)
			if e != nil {
				notice(h, e.Error())
				return 0
			}
			if motor == nil {
				notice(h, hardwareState())
				return 0
			}
			motor.send(motorRequest{Pulse: p})
		case id == 161:
			if e := storeTouch(); e != nil {
				notice(h, e.Error())
				return 0
			}
			cfg = draft
			closeEditor()
		case id == 160 || id == 2:
			closeEditor()
		}
		return 0
	}
	return u("DefWindowProcW", h, m, w, l)
}
