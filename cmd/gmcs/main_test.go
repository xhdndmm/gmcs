//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import "testing"

func TestIsLoopbackAddress(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:6060", "[::1]:6060", "localhost:6060"} {
		if !isLoopbackAddress(addr) {
			t.Fatalf("%q 应判定为回环地址", addr)
		}
	}
	for _, addr := range []string{"0.0.0.0:6060", ":6060", "192.0.2.1:6060", "example.com:6060", "bad"} {
		if isLoopbackAddress(addr) {
			t.Fatalf("%q 不应判定为回环地址", addr)
		}
	}
}

func TestPprofRequiresLoopback(t *testing.T) {
	// 这里只验证地址判定；实际监听前由 run 拒绝非回环地址。
	if !isLoopbackAddress("127.0.0.1:6060") || !isLoopbackAddress("localhost:6060") {
		t.Fatal("loopback addresses should be accepted")
	}
	if isLoopbackAddress("0.0.0.0:6060") || isLoopbackAddress(":6060") {
		t.Fatal("wildcard addresses must be rejected")
	}
}
