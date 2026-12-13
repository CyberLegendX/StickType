package main

import (
	"fmt"
	"strconv"
)

type canvasSize struct{ width, height, scale int }

var layouts = map[uintptr]canvasSize{}

func scaled(n, scale int) int { return (n*scale + 50) / 100 }
func fitScale(w, h, wanted int) int {
	var area rect
	if u("SystemParametersInfoW", 48, 0, ptr(&area), 0) == 0 {
		return wanted
	}
	return min(wanted, max(40, (int(area.R-area.L)-24)*100/w), max(40, (int(area.B-area.T)-54)*100/h))
}
func resizePanel(hwnd uintptr, width, height int, style uintptr) {
	scale := fitScale(width, height, cfg.Display.Window)
	layouts[hwnd] = canvasSize{width, height, scale}
	r := rect{R: int32(scaled(width, scale)), B: int32(scaled(height, scale))}
	u("AdjustWindowRectEx", ptr(&r), style, 0, 0)
	w, h := int(r.R-r.L), int(r.B-r.T)
	var area rect
	u("SystemParametersInfoW", 48, 0, ptr(&area), 0)
	u("SetWindowPos", hwnd, 0, num((int(area.L+area.R)-w)/2), num((int(area.T+area.B)-h)/2), num(w), num(h), 0x14)
	u("SetLayeredWindowAttributes", hwnd, 0, num(cfg.Display.Opacity*255/100), 2)
}
func transform(dc uintptr, logical canvasSize, w, h int) {
	g("SetMapMode", dc, 8)
	g("SetWindowExtEx", dc, num(logical.width), num(logical.height), 0)
	g("SetViewportExtEx", dc, num(w), num(h), 0)
}

var displayFields [4]uintptr
var displayLabels = [4]string{"窗口大小", "窗口不透明度", "字母浮层大小", "浮层不透明度"}
var displayLimits = [4][2]int{{80, 160}, {50, 100}, {80, 220}, {20, 100}}
var previewDisplay *Display

func openDisplay() {
	if editing {
		return
	}
	editor = framed("StickTypeDisplay", "显示设置 · 双弦", 520, 452, mainWin, false)
	if editor == 0 {
		return
	}
	editing = true
	draft = cfg
	reset()
	rounded(editor)
	u("EnableWindow", mainWin, 0)
	d := cfg.Display
	for i, v := range []int{d.Window, d.Opacity, d.Overlay, d.Alpha} {
		y := 81 + i*66
		button(editor, "−", 400+2*i, 270, y, 47)
		displayFields[i] = edit(strconv.Itoa(v), 420+i, 324, y+4, 67)
		button(editor, "+", 401+2*i, 406, y, 47)
	}
	button(editor, "预览浮层", 430, 27, 388, 125)
	button(editor, "取消", 72, 262, 388, 91)
	button(editor, "保存并应用", 71, 362, 388, 132)
	show(editor, 5)
}
func readDisplay() (Display, error) {
	var v [4]int
	for i, h := range displayFields {
		val, err := readInt(h, displayLabels[i])
		if err != nil || val < displayLimits[i][0] || val > displayLimits[i][1] {
			return Display{}, fmt.Errorf("%s可设为 %d–%d%%", displayLabels[i], displayLimits[i][0], displayLimits[i][1])
		}
		v[i] = val
	}
	return Display{v[0], v[1], v[2], v[3]}, nil
}
func displayProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x10:
		closeEditor()
		return 0
	case 0x14:
		return 1
	case 0x2b:
		drawButton(l)
		return 1
	case 0xf:
		paint(h, func(dc uintptr, width, height int) {
			box(dc, 0, 0, width, height, 0, bg)
			draw(dc, "大小与透明度", 27, 13, 450, 43, 26, 700, ink, false)
			for i, t := range displayLabels {
				y := 81 + i*66
				draw(dc, t, 28, y-7, 240, 28, 18, 600, ink, false)
				draw(dc, fmt.Sprintf("%d–%d%%", displayLimits[i][0], displayLimits[i][1]), 28, y+21, 210, 24, 14, 400, muted, false)
				draw(dc, "%", 393, y, 14, 36, 13, 400, muted, true)
			}
			draw(dc, "窗口会按屏幕可用空间自动缩小。", 28, 342, 465, 28, 15, 400, muted, false)
		})
		return 0
	case 0x111:
		id := int(w & 65535)
		switch {
		case id >= 400 && id < 408:
			i := (id - 400) / 2
			v, _ := readInt(displayFields[i], "")
			step := 5
			if id%2 == 0 {
				step = -5
			}
			setText(displayFields[i], strconv.Itoa(max(displayLimits[i][0], min(displayLimits[i][1], v+step))))
		case id == 71 || id == 430:
			d, e := readDisplay()
			if e != nil {
				notice(h, e.Error())
				return 0
			}
			if id == 430 {
				hideOverlay()
				previewDisplay = &d
				displayOverlay()
				return 0
			}
			draft.Display = d
			if e := save(draft); e != nil {
				notice(h, e.Error())
				return 0
			}
			cfg = draft
			closeEditor()
			for _, id := range []int{11, 12, 13, 14, 15} {
				u("DestroyWindow", u("GetDlgItem", mainWin, num(id)))
			}
			resizePanel(mainWin, 740, 590, 0xca0000)
			initHome()
			updateControls()
		case id == 2 || id == 72:
			closeEditor()
		}
		return 0
	}
	return u("DefWindowProcW", h, m, w, l)
}
