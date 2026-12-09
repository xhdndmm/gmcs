//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 音符盒计划刻时序测试：原版 NoteBlock.neighborChanged 在上电沿只同步
// powered 并 scheduleTick(pos, this, 1)，真正播放来自 NoteBlock.tick。
// 客户端实际听到的音效未在本机验证（无客户端），这里只断言服务端广播的
// Sound Effect 包次数与时机。

// noteBlockRig 是一次音符盒测试的场地：方块、world、以及记录服务端广播的
// 内存缓冲。
type noteBlockRig struct {
	instance *Server
	w        *world.World
	pos      [3]int
	sounds   *lockedBytesBuffer
	soundID  int32
}

// newNoteBlockSoundListener 注册一个已加入且站在音符盒旁的会话，把服务器广播
// 写入内存缓冲。音符盒音效走 writeToNearbyPlayers，没有已加入玩家时包会被丢弃，
// 因此必须用这种方式才能在无客户端时确定性计数。
func newNoteBlockSoundListener(t *testing.T, instance *Server, pos [3]int) *lockedBytesBuffer {
	t.Helper()
	buf := &lockedBytesBuffer{}
	player := &session{server: instance, writer: buf, name: "NoteBlockListener", uuid: [16]byte{9}}
	player.joined.Store(true)
	player.pose.Store(&playerPose{
		x: float64(pos[0]) + 0.5, y: float64(pos[1]), z: float64(pos[2]) + 0.5,
		dim: world.DimensionOverworld,
	})
	instance.mu.Lock()
	instance.players[[16]byte{9}] = player
	instance.mu.Unlock()
	return buf
}

// noteBlockSoundIDs 解析缓冲中全部 Sound Effect 包的音效 ID（按发送顺序）。
func noteBlockSoundIDs(t *testing.T, buf *lockedBytesBuffer) []int32 {
	t.Helper()
	var ids []int32
	reader := bytes.NewReader(buf.Bytes())
	for {
		packet, err := protocol.ReadPacketWithCompression(reader, compressionThreshold)
		if err != nil {
			if !errors.Is(err, io.EOF) {
				t.Fatalf("解析缓冲数据包：%v", err)
			}
			return ids
		}
		id, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatalf("解析包 ID：%v", err)
		}
		if id == protocol.PlayPacketIDSoundEffect {
			ids = append(ids, decodeSoundEffectID(t, packet))
		}
	}
}

// newNoteBlockRig 放置 note=3 的 harp 音符盒，并挂上音效记录会话。
func newNoteBlockRig(t *testing.T) *noteBlockRig {
	t.Helper()
	instance := newHopperTestServer(t)
	gameWorld := instance.testWorld()
	pos := [3]int{24, 90, 24}
	state, ok := registry.BlockStateWithProps(noteBlockName, map[string]string{
		"instrument": "harp", "note": "3", "powered": "false",
	})
	if !ok {
		t.Fatal("缺少音符盒方块状态")
	}
	if !gameWorld.SetBlock(pos[0], pos[1], pos[2], state) {
		t.Fatal("SetBlock(note_block) failed")
	}
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.note_block.harp")
	if !ok {
		t.Fatal("音效表缺少 minecraft:block.note_block.harp")
	}
	return &noteBlockRig{
		instance: instance,
		w:        gameWorld,
		pos:      pos,
		sounds:   newNoteBlockSoundListener(t, instance, pos),
		soundID:  soundID,
	}
}

// powerOn 放置红石块并触发一次邻居变化（正常上电沿）。
func (rig *noteBlockRig) powerOn(t *testing.T) {
	t.Helper()
	source := registry.BlockStateIDs["minecraft:redstone_block"]
	rig.w.SetBlock(rig.pos[0]+1, rig.pos[1], rig.pos[2], source)
	rig.instance.refreshNoteBlock(rig.w, rig.pos, rig.w.BlockAt(rig.pos[0], rig.pos[1], rig.pos[2]))
}

// powerOff 移除红石块并触发一次邻居变化（正常断电沿）。
func (rig *noteBlockRig) powerOff(t *testing.T) {
	t.Helper()
	rig.w.SetBlock(rig.pos[0]+1, rig.pos[1], rig.pos[2], world.AirBlock)
	rig.instance.refreshNoteBlock(rig.w, rig.pos, rig.w.BlockAt(rig.pos[0], rig.pos[1], rig.pos[2]))
}

// wantPowered 断言方块 powered 属性。
func (rig *noteBlockRig) wantPowered(t *testing.T, want string) {
	t.Helper()
	if _, props := blockProps(t, rig.instance, rig.pos[0], rig.pos[1], rig.pos[2]); props["powered"] != want {
		t.Fatalf("powered=%q, want %q", props["powered"], want)
	}
}

// wantSounds 断言已广播的音效次数（全部应为音符盒 harp 音效）。
func (rig *noteBlockRig) wantSounds(t *testing.T, want int) {
	t.Helper()
	ids := noteBlockSoundIDs(t, rig.sounds)
	if len(ids) != want {
		t.Fatalf("音效包 %d 个, want %d", len(ids), want)
	}
	for _, id := range ids {
		if id != rig.soundID {
			t.Fatalf("音效 ID = %d, want %d", id, rig.soundID)
		}
	}
}

// TestNoteBlockPoweredEdgeSchedulesPlayback 验证上电沿只同步 powered 并安排
// 一个 1 tick 的计划刻，播放发生在本 tick 之后且只发生一次。
func TestNoteBlockPoweredEdgeSchedulesPlayback(t *testing.T) {
	rig := newNoteBlockRig(t)
	rig.powerOn(t)
	rig.wantPowered(t, "true")
	// 播放不能发生在邻居变化当帧。
	rig.wantSounds(t, 0)
	if !rig.instance.hasRedstoneTick(world.DimensionOverworld, rig.pos) {
		t.Fatal("上电沿没有安排计划刻")
	}

	// 同一 tick 内重复邻居更新：powered 不再变化，不重复调度。
	current := rig.w.BlockAt(rig.pos[0], rig.pos[1], rig.pos[2])
	rig.instance.refreshNoteBlock(rig.w, rig.pos, current)
	rig.instance.refreshNoteBlock(rig.w, rig.pos, current)
	rig.wantSounds(t, 0)
	if !rig.instance.hasRedstoneTick(world.DimensionOverworld, rig.pos) {
		t.Fatal("重复邻居更新丢失了计划刻")
	}

	// 计划刻到点：播放一次。
	rig.instance.tickRedstone()
	rig.wantSounds(t, 1)
	if rig.instance.hasRedstoneTick(world.DimensionOverworld, rig.pos) {
		t.Fatal("计划刻到期后仍有挂起计划刻")
	}

	// 没有遗留的重复计划刻：继续 tick 不会再次播放。
	for i := 0; i < 3; i++ {
		rig.instance.tickRedstone()
	}
	rig.wantSounds(t, 1)
}

// TestNoteBlockPowerCycleReplaysAfterTick 验证断电不播放，断电后再上电可以
// 再播放一次，且同样发生在计划刻到点之后。
func TestNoteBlockPowerCycleReplaysAfterTick(t *testing.T) {
	rig := newNoteBlockRig(t)
	rig.powerOn(t)
	rig.instance.tickRedstone()
	rig.wantSounds(t, 1)

	rig.powerOff(t)
	rig.wantPowered(t, "false")
	if rig.instance.hasRedstoneTick(world.DimensionOverworld, rig.pos) {
		t.Fatal("断电沿不应安排计划刻")
	}
	for i := 0; i < 3; i++ {
		rig.instance.tickRedstone()
	}
	rig.wantSounds(t, 1)

	rig.powerOn(t)
	rig.wantPowered(t, "true")
	rig.wantSounds(t, 1)
	rig.instance.tickRedstone()
	rig.wantSounds(t, 2)
}

// TestNoteBlockPowerRemovedBeforeTickSilences 验证计划刻到点前断电：上电沿
// 调度的计划刻照常结算，但断电状态已复位时不播放（NoteBlock.tick 的 powered 判定）。
func TestNoteBlockPowerRemovedBeforeTickSilences(t *testing.T) {
	rig := newNoteBlockRig(t)
	rig.powerOn(t)
	rig.powerOff(t)
	if !rig.instance.hasRedstoneTick(world.DimensionOverworld, rig.pos) {
		t.Fatal("断电不应撤销已调度的计划刻")
	}
	rig.instance.tickRedstone()
	rig.wantSounds(t, 0)
}
