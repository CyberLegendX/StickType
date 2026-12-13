package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// No input content, foreground titles or device paths are recorded.
var diagnostics = make(chan string, 32)

func logEvent(event string) {
	select {
	case diagnostics <- time.Now().Format(time.RFC3339) + "  " + event:
	default:
	}
}
func writeDiagnostics() {
	dir := filepath.Dir(configFile())
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	path := filepath.Join(dir, "diagnostics.log")
	for line := range diagnostics {
		if st, err := os.Stat(path); err == nil && st.Size() >= 128*1024 {
			if os.Rename(path, path+".1") != nil {
				continue
			}
		}
		f, e := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if e == nil {
			fmt.Fprintln(f, line)
			f.Close()
		}
	}
}
