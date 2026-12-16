package main

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var hidDLL = syscall.NewLazyDLL("hid.dll")
var hidCaps = hidDLL.NewProc("HidP_GetCaps")
var newIOEvent = kernel.NewProc("CreateEventW")
var resultIO = kernel.NewProc("GetOverlappedResult")

type hidOutput struct {
	path          *uint16
	bt            bool
	size          int
	seq           byte
	handle, event syscall.Handle
}

func (o *hidOutput) close() {
	if o.handle != 0 {
		syscall.CloseHandle(o.handle)
		o.handle = 0
	}
	if o.event != 0 {
		syscall.CloseHandle(o.event)
		o.event = 0
	}
}
func (o *hidOutput) write(left, right int) error {
	if o.handle == 0 {
		h, e := syscall.CreateFile(o.path, syscall.GENERIC_WRITE, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_OVERLAPPED, 0)
		if e != nil {
			return fmt.Errorf("手柄输出打开失败（%v）", e)
		}
		o.handle = h
		event, _, err := newIOEvent.Call(0, 1, 0, 0)
		if event == 0 {
			o.close()
			return err
		}
		o.event = syscall.Handle(event)
	}
	data := motorReport(o.bt, o.seq, left, right)
	o.seq++
	// Windows HID requires the maximum output report size advertised by this collection.
	if o.size > len(data) {
		data = append(data, make([]byte, o.size-len(data))...)
	}
	ov := &syscall.Overlapped{HEvent: o.event}
	var pin runtime.Pinner
	pin.Pin(ov)
	pin.Pin(&data[0])
	defer pin.Unpin()
	var n uint32
	err := syscall.WriteFile(o.handle, data, &n, ov)
	if err == syscall.ERROR_IO_PENDING {
		state, _ := syscall.WaitForSingleObject(o.event, 250)
		if state != syscall.WAIT_OBJECT_0 {
			syscall.CancelIoEx(o.handle, ov)
		}
		ok, _, e := resultIO.Call(uintptr(o.handle), uintptr(unsafe.Pointer(ov)), uintptr(unsafe.Pointer(&n)), 1)
		if ok != 0 {
			err = nil
		} else {
			err = e
		}
	}
	if err != nil || n != uint32(len(data)) {
		logEvent("振动报告写入失败")
		o.close()
		return fmt.Errorf("振动报告写入失败（%d/%d，%v）", n, len(data), err)
	}
	return nil
}

var motor *motorSession
var nextProbe time.Time
var fullTouch bool
var ioNote string
var probes int

func outputFromRaw(dev uintptr, bt bool) (*hidOutput, error) {
	var n uint32
	u("GetRawInputDeviceInfoW", dev, 0x20000007, 0, ptr(&n))
	if n < 2 || n > 32768 {
		return nil, fmt.Errorf("无法读取手柄设备路径")
	}
	path := make([]uint16, n+1)
	if uint32(u("GetRawInputDeviceInfoW", dev, 0x20000007, ptr(&path[0]), ptr(&n))) == 0xffffffff {
		return nil, fmt.Errorf("无法读取手柄设备路径")
	}
	o := &hidOutput{path: &path[0], bt: bt}
	n = 0
	u("GetRawInputDeviceInfoW", dev, 0x20000005, 0, ptr(&n))
	if n > 0 && n <= 65536 {
		p := make([]byte, n)
		if uint32(u("GetRawInputDeviceInfoW", dev, 0x20000005, ptr(&p[0]), ptr(&n))) != 0xffffffff {
			var caps [32]uint16
			code, _, _ := hidCaps.Call(ptr(&p[0]), ptr(&caps[0]))
			if uint32(code) == 0x110000 {
				o.size = int(caps[3])
			}
		}
	}
	return o, nil
}
func routeDevice(dev uintptr, bt, full bool) {
	if nativeMode {
		return
	}
	fullTouch = full
	now := time.Now()
	if motor == nil && !now.Before(nextProbe) {
		o, err := outputFromRaw(dev, bt)
		if err != nil {
			ioNote = err.Error()
			nextProbe = now.Add(3 * time.Second)
			return
		}
		motor = newMotorSession(o.write, o.close)
		ioNote = ""
	}
	if bt && !full && probes < 3 && motor != nil && (cfg.Touch.Enabled || cfg.Touch.Pointer[mode] || cfg.Haptics.Enabled) && !nativeMode && !now.Before(nextProbe) {
		probes++
		motor.send(motorRequest{probe: true})
		nextProbe = now.Add(3 * time.Second)
	}
}
func detachMotor(wait bool) {
	if motor != nil {
		close(motor.quit)
		if wait {
			select {
			case <-motor.done:
			case <-time.After(time.Second):
			}
		}
		motor = nil
	}
	probes = 0
	fullTouch = false
	ioNote = ""
	nextProbe = time.Time{}
}
func playFeedback(kind int) {
	if !cfg.Haptics.Enabled || nativeMode || editing || motor == nil {
		return
	}
	p := cfg.Haptics.Events[kind]
	if p.Left+p.Right > 0 {
		motor.send(motorRequest{Pulse: p})
	}
}
func hardwareState() string {
	if nativeMode {
		return "纯手柄模式 · 恢复键鼠映射后可试振"
	}
	if conn == 0 {
		return "等待 DualSense 连接"
	}
	if ioNote != "" {
		return ioNote
	}
	if motor != nil {
		if s := motor.lastError.Load(); s != nil {
			return *s
		}
	}
	if fullTouch {
		return "已收到触控报告"
	}
	return "等候完整触控报告，可尝试 USB 连接"
}
