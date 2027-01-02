//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// gmcsload 是 gmcs 的简易负载压测客户端：模拟若干离线模式客户端完成
// 握手 → 登录 → 配置 → 进入世界，随后持续移动并回复 Keep Alive /
// Chunk Batch Received，用于观测服务器在并发连接下的表现。
//
// 说明：
//   - 仅支持离线模式（不实现加密/正版验证）；
//   - 报告的是客户端侧观测值（进入世界耗时、收包量与流量），
//     服务器侧 CPU/内存请配合 `pprof_address` 与系统工具观测；
//   - 单机 loopback 压测不代表真实网络环境。
//   - 默认（-random-move=true）按客户端序号均匀分布出发方向并在半径内
//     随机换向，适合观察玩家分散探索时的区块流式发送。
//   - 可选的输入/视角/跳跃/挥手/攻击/聊天/命令/死亡重生行为用于覆盖更多
//     真实客户端路径；默认保持“登录 + 移动”的轻量基线。
//
// 用法：
//
//	go run ./cmd/gmcsload -addr 127.0.0.1:25565 -players 50 -duration 20s
//	go run ./cmd/gmcsload -random-move -move-radius 128 -players 20
//	go run ./cmd/gmcsload -sprint -jump-interval 2s -attack-interval 1s \
//	  -chat-interval 5s -command-interval 10s -players 20 -duration 1m
package main

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"slices"
	"time"

	"gmcs/internal/protocol"
)

// readStringAt 读取 offset 处的 length-prefixed 字符串。
func readStringAt(data []byte, offset int) (string, int, error) {
	if offset < 0 || offset >= len(data) {
		return "", offset, fmt.Errorf("字符串偏移越界：%d", offset)
	}
	length, size, err := protocol.DecodeVarInt(data[offset:])
	if err != nil {
		return "", offset, err
	}
	offset += size
	if length < 0 || int64(length) > int64(len(data)-offset) {
		return "", offset, fmt.Errorf("字符串长度越界：%d", length)
	}
	return string(data[offset : offset+int(length)]), offset + int(length), nil
}

// packetName 返回常见 clientbound 包的可读名字（未知 ID 显示为 0x..）。
func packetName(id int32) string {
	switch id {
	case protocol.PlayPacketIDChunkData:
		return "ChunkData"
	case protocol.PlayPacketIDChunkBatchStart:
		return "ChunkBatchStart"
	case protocol.PlayPacketIDChunkBatchFinished:
		return "ChunkBatchFinished"
	case protocol.PlayPacketIDKeepAlive:
		return "KeepAlive"
	case protocol.PlayPacketIDSynchronizePlayerPos:
		return "SyncPlayerPos"
	case protocol.PlayPacketIDEntityPositionSync:
		return "EntityPositionSync"
	case protocol.PlayPacketIDEntityHeadRotation:
		return "EntityHeadRotation"
	case protocol.PlayPacketIDAddEntity:
		return "AddEntity"
	case protocol.PlayPacketIDPlayerInfoUpdate:
		return "PlayerInfoUpdate"
	case protocol.PlayPacketIDLogin:
		return "Login"
	default:
		return fmt.Sprintf("0x%X", id)
	}
}

// report 汇总并打印压测结果。
func report(results []clientResult, elapsed time.Duration, requested int) {
	var (
		joined   int
		failed   int
		disconns int
		packets  int64
		bytes    int64
		deaths   int64
		respawns int64
		attacks  int64
		chats    int64
		commands int64
		joins    = make([]time.Duration, 0, len(results))
		byID     = make(map[int32]int64, 16)
		bytesID  = make(map[int32]int64, 16)
	)
	for i := range results {
		r := &results[i]
		packets += r.packets
		bytes += r.bytes
		deaths += r.deaths
		respawns += r.respawns
		attacks += r.attacks
		chats += r.chats
		commands += r.commands
		for id, count := range r.packetsByID {
			if count > 0 {
				byID[int32(id)] += count
				bytesID[int32(id)] += r.bytesByIDFast[id]
			}
		}
		for id, count := range r.byID {
			byID[id] += count
		}
		for id, count := range r.bytesByID {
			bytesID[id] += count
		}
		switch {
		case r.err != nil:
			failed++
		default:
			joined++
			if r.disconnect != "" {
				disconns++
			}
		}
		if r.joinTime > 0 {
			joins = append(joins, r.joinTime)
		}
	}
	slices.Sort(joins)

	fmt.Printf("压测完成：请求 %d 个客户端，成功进入世界 %d，失败 %d，运行 %s\n",
		requested, joined, failed, elapsed.Round(time.Millisecond))
	if len(joins) > 0 {
		var sum time.Duration
		for _, d := range joins {
			sum += d
		}
		fmt.Printf("进入世界耗时：最短 %s，平均 %s，p95 %s，最长 %s\n",
			joins[0].Round(time.Millisecond),
			(sum / time.Duration(len(joins))).Round(time.Millisecond),
			joins[min(len(joins)-1, int(math.Ceil(float64(len(joins))*0.95))-1)].Round(time.Millisecond),
			joins[len(joins)-1].Round(time.Millisecond))
	}
	if joined > 0 {
		elapsedSec := elapsed.Seconds()
		if elapsedSec <= 0 {
			elapsedSec = 1e-9
		}
		fmt.Printf("收包：合计 %d 个（平均每个客户端 %.1f 个），流量 %.2f MiB（平均 %.1f KiB/s/客户端）\n",
			packets, float64(packets)/float64(joined), float64(bytes)/(1<<20),
			float64(bytes)/1024/elapsedSec/float64(joined))
	}
	// 包类型分布（按数量取前若干）：便于判断流量构成（区块 / 实体同步 / 其他）。
	type idCount struct {
		id    int32
		count int64
	}
	counts := make([]idCount, 0, len(byID))
	for id, count := range byID {
		counts = append(counts, idCount{id, count})
	}
	slices.SortFunc(counts, func(a, b idCount) int { return cmp.Compare(b.count, a.count) })
	if len(counts) > 0 {
		fmt.Printf("包类型分布（前 5，按数量）：")
		for i, entry := range counts {
			if i == 5 {
				break
			}
			if i > 0 {
				fmt.Printf("、")
			}
			pctPackets := 0.0
			if packets > 0 {
				pctPackets = 100 * float64(entry.count) / float64(packets)
			}
			pctBytes := 0.0
			if bytes > 0 {
				pctBytes = 100 * float64(bytesID[entry.id]) / float64(bytes)
			}
			fmt.Printf("%s=%d (%.1f%% 包 / %.1f%% 字节)", packetName(entry.id), entry.count,
				pctPackets, pctBytes)
		}
		fmt.Println()
	}
	if deaths+attacks+chats+commands > 0 {
		fmt.Printf("模拟行为：死亡 %d、重生 %d、攻击 %d、聊天 %d、命令 %d\n",
			deaths, respawns, attacks, chats, commands)
	}
	if disconns > 0 {
		fmt.Printf("被服务器断开：%d\n", disconns)
	}
	for _, r := range results {
		if r.err != nil {
			fmt.Printf("  客户端 %s 错误：%v\n", r.name, r.err)
		} else if r.disconnect != "" {
			fmt.Printf("  客户端 %s 被断开：%s\n", r.name, r.disconnect)
		}
	}
	if failed > 0 {
		os.Exit(1)
	}
}
