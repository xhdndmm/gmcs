//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestStartConsole(t *testing.T) {
	var out bytes.Buffer
	stopped := make(chan struct{})
	startConsole(strings.NewReader("help\nstop\n"), &out,
		func(line string) (string, bool) {
			if line == "stop" {
				return "stopping", true
			}
			return "help:" + line, false
		},
		func() { close(stopped) },
	)
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("console did not process stop")
	}
	if !strings.Contains(out.String(), "help:help") || !strings.Contains(out.String(), "stopping") {
		t.Fatalf("console output = %q", out.String())
	}
}
