package main

import (
	"sync/atomic"
	"time"
)

type motorRequest struct {
	Pulse
	probe bool
}
type motorSession struct {
	requests   chan motorRequest
	quit, done chan struct{}
	lastError  atomic.Pointer[string]
}

func newMotorSession(write func(int, int) error, closeDevice func()) *motorSession {
	s := &motorSession{requests: make(chan motorRequest, 1), quit: make(chan struct{}), done: make(chan struct{})}
	go s.run(write, closeDevice)
	return s
}

// Only the UI thread publishes. A newer feedback event replaces any queued pulse.
func (s *motorSession) send(r motorRequest) {
	// A Bluetooth negotiation probe can wait for the next report. It must never displace a stop.
	if r.probe {
		select {
		case s.requests <- r:
		default:
		}
		return
	}
	select {
	case <-s.requests:
	default:
	}
	s.requests <- r
}
func (s *motorSession) run(write func(int, int) error, closeDevice func()) {
	defer close(s.done)
	defer closeDevice()
	set := func(l, r int) bool {
		err := write(l, r)
		if err == nil {
			s.lastError.Store(nil)
			return true
		}
		msg := err.Error()
		s.lastError.Store(&msg)
		return false
	}
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	var next <-chan time.Time
	var playing bool
	failures := 0
	var p Pulse
	arm := func(d time.Duration) { timer.Reset(d); next = timer.C }
	stop := func() {
		next = nil
		if !playing {
			return
		}
		if set(0, 0) {
			playing = false
			if p.Count > 0 {
				arm(65 * time.Millisecond)
			}
			return
		}
		p.Count = 0
		failures++
		if failures < 3 {
			arm(200 * time.Millisecond)
		} else {
			playing = false
		}
	}
	start := func() {
		playing = true
		if !set(p.Left, p.Right) {
			p.Count = 0
			stop()
			return
		}
		p.Count--
		arm(time.Duration(p.Millis) * time.Millisecond)
	}
	for {
		select {
		case <-s.quit:
			if playing {
				set(0, 0)
			}
			return
		case r := <-s.requests:
			if r.probe {
				if !playing {
					set(0, 0)
				}
				continue
			}
			if r.Count <= 0 || r.Left+r.Right == 0 {
				p.Count = 0
				stop()
				continue
			}
			failures = 0
			p = r.Pulse
			start()
		case <-next:
			if playing {
				stop()
			} else {
				start()
			}
		}
	}
}
