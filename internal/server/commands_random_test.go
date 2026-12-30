//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"
)

func TestRandomCommand(t *testing.T) {
	instance, player, buf := newBossBarCommandTest(t)
	instance.handleCommand(player, "/random value 5 5")
	if !bytes.Contains(buf.Bytes(), []byte("5")) {
		t.Fatalf("random value output = %q", buf.Bytes())
	}
	buf.Reset()
	instance.handleCommand(player, "/random roll 1")
	if !bytes.Contains(buf.Bytes(), []byte("1")) {
		t.Fatalf("random roll output = %q", buf.Bytes())
	}
	buf.Reset()
	instance.handleCommand(player, "/random value 10 1")
	if !bytes.Contains(buf.Bytes(), []byte("无效")) {
		t.Fatalf("invalid random range output = %q", buf.Bytes())
	}
}

func TestRandomNamedSequenceAndReset(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	addExecuteStoreObjective(t, instance, player, "rnd")

	// 1. 同一命名序列 reset 相同种子后应产生完全一致的序列。
	instance.handleCommand(player, "/random reset demo:loot 12345 false true")
	seqA := make([]int32, 4)
	for i := range seqA {
		instance.handleCommand(player, "/execute store result score Builder rnd run random value 1..1000 demo:loot")
		seqA[i] = instance.scoreboardScore("Builder", "rnd")
		if seqA[i] < 1 || seqA[i] > 1000 {
			t.Fatalf("random value out of range: %d", seqA[i])
		}
	}

	instance.handleCommand(player, "/random reset demo:loot 12345 false true")
	for i, want := range seqA {
		instance.handleCommand(player, "/execute store result score Builder rnd run random value 1..1000 demo:loot")
		if got := instance.scoreboardScore("Builder", "rnd"); got != want {
			t.Fatalf("reset 后第 %d 次结果 = %d, want %d", i, got, want)
		}
	}

	// 2. /random roll min..max 命名序列也返回正确结果。
	instance.handleCommand(player, "/random reset demo:loot 12345 false true")
	instance.handleCommand(player, "/execute store result score Builder rnd run random roll 1..1000 demo:loot")
	if got := instance.scoreboardScore("Builder", "rnd"); got != seqA[0] {
		t.Fatalf("roll 1..1000 首个结果 = %d, want %d", got, seqA[0])
	}

	// 3. /random reset * 清理所有序列并更新默认盐值。
	res := instance.executeCommandWithResult(player, player, commandSourceForSession(player), "/random reset * 77 false false")
	if !res.success || res.result < 1 {
		t.Fatalf("random reset * = %+v, want success with count>=1", res)
	}
}
