package gmcs

import (
	"testing"
)

func BenchmarkOptR802_EventBusEmitMove(b *testing.B) {
	bus := NewEventBus()
	for i := 0; i < 4; i++ {
		bus.OnPlayerMove(func(e *PlayerMoveEvent) {
			if e.ToX < -1e9 {
				e.Cancel()
			}
		})
	}
	ev := &PlayerMoveEvent{PlayerName: "Steve", Dimension: DimensionOverworld, ToX: 12.5, ToY: 64, ToZ: -3.2}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !bus.EmitPlayerMove(ev) {
			b.Fatal("unexpected cancel")
		}
	}
}

func BenchmarkOptR802_EventBusEmitEmpty(b *testing.B) {
	bus := NewEventBus()
	ev := &ChunkEvent{Dimension: DimensionOverworld, ChunkX: 1, ChunkZ: -2}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bus.EmitChunkLoad(ev)
	}
}

func BenchmarkOptR802_CommandDispatchHit(b *testing.B) {
	reg := NewCommandRegistry()
	reg.Register("ping", func(sender string, args []string) string {
		return "pong"
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, ok := reg.Dispatch("Steve", "/ping")
		if !ok || out != "pong" {
			b.Fatal("unexpected dispatch result")
		}
	}
}

func BenchmarkOptR802_CommandDispatchMiss(b *testing.B) {
	reg := NewCommandRegistry()
	reg.Register("ping", func(sender string, args []string) string {
		return "pong"
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, ok := reg.Dispatch("Steve", "/unknown arg1 arg2 arg3"); ok {
			b.Fatal("unexpected hit")
		}
	}
}

func BenchmarkOptR802_SchedulerTickEmpty(b *testing.B) {
	s := NewScheduler()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Tick(int64(i))
	}
}

func BenchmarkOptR802_SchedulerTickSingleDue(b *testing.B) {
	s := NewScheduler()
	count := 0
	s.EveryTicks(0, 1, func(tick int64) {
		count++
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Tick(int64(i))
	}
}
