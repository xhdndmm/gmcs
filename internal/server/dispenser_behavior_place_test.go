//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 发射器放置/工具行为测试：剪刀剪羊与哞菇、船/矿车放置、烟花火箭发射，
// 以及不满足放置条件时的默认弹出回退。

// TestDispenserShearsSheepAndDropsWool 验证剪刀发射器剪前方成年羊：
// 羊进入 Sheared、掉落 1–3 个羊毛，剪刀留在槽位并损耗 1 点耐久。
func TestDispenserShearsSheepAndDropsWool(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ShearSheep")
	if !instance.mobsEnabled || !instance.itemsEnabled {
		t.Skip("mob or item system unavailable in this build")
	}

	baseX, floorY, baseZ := fluidBase(t, instance)
	shears, err := item.FromName("minecraft:shears", 1)
	if err != nil {
		t.Fatal(err)
	}
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, shears)

	sheep := instance.addMob(world.DimensionOverworld, mobSheep,
		float64(baseX+1)+0.5, float64(floorY), float64(baseZ)+0.5)
	sheep.Baby = false
	sheep.SheepColor = sheepColorWhite
	triggerDispenser(t, instance, baseX, floorY, baseZ)

	var wool int32
	instance.entityMu.Lock()
	for _, dropped := range instance.items {
		if name, ok := registry.ItemName(dropped.Stack.ItemID); ok && name == "minecraft:white_wool" {
			wool += dropped.Stack.Count
		}
	}
	instance.entityMu.Unlock()

	if !sheep.Sheared {
		t.Fatal("sheep was not marked sheared")
	}
	if wool < 1 || wool > 3 {
		t.Fatalf("wool drop count = %d, want 1..3", wool)
	}
	remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0)
	if remaining.Count != 1 || remaining.Damage != 1 {
		t.Fatalf("shears slot after shearing = %+v, want count=1 damage=1", remaining)
	}
}

// TestDispenserShearsMooshroomConvertsToCow 验证剪刀发射器剪成年哞菇：
// 哞菇被移除并转换为牛，掉落 5 个蘑菇，剪刀留在槽位并损耗耐久。
func TestDispenserShearsMooshroomConvertsToCow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ShearMoosh")
	if !instance.mobsEnabled || !instance.itemsEnabled {
		t.Skip("mob or item system unavailable in this build")
	}

	baseX, floorY, baseZ := fluidBase(t, instance)
	shears, err := item.FromName("minecraft:shears", 1)
	if err != nil {
		t.Fatal(err)
	}
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, shears)

	mooshroom := instance.addMob(world.DimensionOverworld, mobMooshroom,
		float64(baseX+1)+0.5, float64(floorY), float64(baseZ)+0.5)
	mooshroom.Baby = false
	triggerDispenser(t, instance, baseX, floorY, baseZ)

	var cows, mushrooms int
	instance.entityMu.Lock()
	_, stillMooshroom := instance.mobs[mooshroom.ID]
	for _, m := range instance.mobs {
		if m.Kind == mobCow {
			cows++
		}
	}
	for _, dropped := range instance.items {
		if name, ok := registry.ItemName(dropped.Stack.ItemID); ok && name == "minecraft:red_mushroom" {
			mushrooms += int(dropped.Stack.Count)
		}
	}
	instance.entityMu.Unlock()

	if stillMooshroom {
		t.Fatal("mooshroom was not removed after shearing")
	}
	if cows != 1 {
		t.Fatalf("cows after mooshroom shearing = %d, want 1", cows)
	}
	if mushrooms != 5 {
		t.Fatalf("mushroom drop count = %d, want 5", mushrooms)
	}
	remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0)
	if remaining.Count != 1 || remaining.Damage != 1 {
		t.Fatalf("shears slot after shearing = %+v, want count=1 damage=1", remaining)
	}
}

// TestDispenserShearsEjectsWithoutShearableTarget 验证前方没有可剪目标时
// 剪刀按默认弹出行为离开发射器。
func TestDispenserShearsEjectsWithoutShearableTarget(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ShearEject")
	if !instance.itemsEnabled {
		t.Skip("item system unavailable in this build")
	}

	baseX, floorY, baseZ := fluidBase(t, instance)
	shears, err := item.FromName("minecraft:shears", 1)
	if err != nil {
		t.Fatal(err)
	}
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, shears)
	triggerDispenser(t, instance, baseX, floorY, baseZ)

	if remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0); remaining.IsEmpty() || remaining.ItemID != shears.ItemID || remaining.Damage != 0 {
		t.Fatalf("shears slot without target = %+v, want intact shears retained in slot", remaining)
	}
	instance.entityMu.Lock()
	ejected := 0
	for _, dropped := range instance.items {
		if dropped.Stack.ItemID == shears.ItemID {
			ejected++
		}
	}
	instance.entityMu.Unlock()
	if ejected != 0 {
		t.Fatalf("ejected shears = %d, want 0", ejected)
	}
}

// TestDispenserPlacesMinecartOnRail 验证矿车发射器在前方铁轨上按原版位置
// 生成矿车并消耗一个矿车物品。
func TestDispenserPlacesMinecartOnRail(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "DispMinecart")

	baseX, floorY, baseZ := fluidBase(t, instance)
	placeState(t, instance, baseX+1, floorY, baseZ, "minecraft:rail",
		map[string]string{"shape": "east_west", "waterlogged": "false"})
	minecart, err := item.FromName("minecraft:minecart", 1)
	if err != nil {
		t.Fatal(err)
	}
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, minecart)
	triggerDispenser(t, instance, baseX, floorY, baseZ)

	var placed *vehicle
	instance.entityMu.Lock()
	for _, candidate := range instance.vehicles {
		placed = candidate
	}
	instance.entityMu.Unlock()
	if placed == nil || placed.Kind != vehicleMinecart {
		t.Fatalf("vehicle after minecart dispense = %+v, want minecart", placed)
	}
	if placed.X != float64(baseX)+1.5+0.125 || placed.Y != float64(floorY)+0.1 || placed.Z != float64(baseZ)+0.5 {
		t.Fatalf("minecart position = (%v,%v,%v), want (%v,%v,%v)",
			placed.X, placed.Y, placed.Z, float64(baseX)+1.625, float64(floorY)+0.1, float64(baseZ)+0.5)
	}
	if remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0); !remaining.IsEmpty() {
		t.Fatalf("minecart slot after placement = %+v, want empty", remaining)
	}
}

// TestDispenserPlacesBoatOnWater 验证船发射器在前方水面按原版位置/朝向
// 生成船并消耗一个船物品。
func TestDispenserPlacesBoatOnWater(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "DispBoat")

	baseX, floorY, baseZ := fluidBase(t, instance)
	placeFluidSourceForTest(t, instance, baseX+1, floorY, baseZ, waterBlockName)
	boat, err := item.FromName("minecraft:oak_boat", 1)
	if err != nil {
		t.Fatal(err)
	}
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, boat)
	triggerDispenser(t, instance, baseX, floorY, baseZ)

	var placed *vehicle
	instance.entityMu.Lock()
	for _, candidate := range instance.vehicles {
		placed = candidate
	}
	instance.entityMu.Unlock()
	if placed == nil || placed.Kind != vehicleBoat {
		t.Fatalf("vehicle after boat dispense = %+v, want boat", placed)
	}
	if placed.X != float64(baseX)+0.5+1.25 || placed.Y != float64(floorY)+1.5 || placed.Z != float64(baseZ)+0.5 {
		t.Fatalf("boat position = (%v,%v,%v), want (%v,%v,%v)",
			placed.X, placed.Y, placed.Z, float64(baseX)+1.75, float64(floorY)+1.5, float64(baseZ)+0.5)
	}
	if placed.Yaw != 270 {
		t.Fatalf("boat yaw = %v, want 270 (east)", placed.Yaw)
	}
	if remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0); !remaining.IsEmpty() {
		t.Fatalf("boat slot after placement = %+v, want empty", remaining)
	}
}

// TestDispenserEjectsMinecartWithoutRail 验证前方没有铁轨时矿车回退为
// 默认弹出，而不是生成载具。
func TestDispenserEjectsMinecartWithoutRail(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "CartEject")
	if !instance.itemsEnabled {
		t.Skip("item system unavailable in this build")
	}

	baseX, floorY, baseZ := fluidBase(t, instance)
	minecart, err := item.FromName("minecraft:minecart", 1)
	if err != nil {
		t.Fatal(err)
	}
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, minecart)
	triggerDispenser(t, instance, baseX, floorY, baseZ)

	instance.entityMu.Lock()
	vehicles := len(instance.vehicles)
	ejected := 0
	for _, dropped := range instance.items {
		if dropped.Stack.ItemID == minecart.ItemID {
			ejected++
		}
	}
	instance.entityMu.Unlock()
	if vehicles != 0 {
		t.Fatalf("vehicles after invalid minecart placement = %d, want 0", vehicles)
	}
	if ejected != 1 {
		t.Fatalf("ejected minecart = %d, want 1", ejected)
	}
	if remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0); !remaining.IsEmpty() {
		t.Fatalf("minecart slot after eject = %+v, want empty", remaining)
	}
}

// TestDispenserEjectsBoatWithoutWater 验证前方没有水时船回退为默认弹出。
func TestDispenserEjectsBoatWithoutWater(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BoatEject")
	if !instance.itemsEnabled {
		t.Skip("item system unavailable in this build")
	}

	baseX, floorY, baseZ := fluidBase(t, instance)
	boat, err := item.FromName("minecraft:oak_boat", 1)
	if err != nil {
		t.Fatal(err)
	}
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, boat)
	triggerDispenser(t, instance, baseX, floorY, baseZ)

	instance.entityMu.Lock()
	vehicles := len(instance.vehicles)
	ejected := 0
	for _, dropped := range instance.items {
		if dropped.Stack.ItemID == boat.ItemID {
			ejected++
		}
	}
	instance.entityMu.Unlock()
	if vehicles != 0 {
		t.Fatalf("vehicles after invalid boat placement = %d, want 0", vehicles)
	}
	if ejected != 1 {
		t.Fatalf("ejected boat = %d, want 1", ejected)
	}
	if remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0); !remaining.IsEmpty() {
		t.Fatalf("boat slot after eject = %+v, want empty", remaining)
	}
}

// TestDispenserLaunchesFireworkRocket 验证烟花火箭发射器生成烟花投射物：
// 速度为朝向单位向量 × 0.5（带三角抖动）、寿命为 10×(flight+1) 加两次
// nextInt 抖动、爆炸配置保留，并消耗一个火箭。
func TestDispenserLaunchesFireworkRocket(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "DispFirework")
	if !instance.arrowsEnabled || instance.fireworkRocketTypeID == 0 || instance.fireworkRocketItemID == 0 {
		t.Skip("firework rocket entity unavailable in this build")
	}

	baseX, floorY, baseZ := fluidBase(t, instance)
	firework, err := item.FromName("minecraft:firework_rocket", 2)
	if err != nil {
		t.Fatal(err)
	}
	firework = firework.WithFireworks(item.FireworkRocket{
		Flight:     2,
		Explosions: []item.FireworkExplosion{{Shape: 1, Colors: []int32{0xFF0000}}},
	})
	placeDispenserForTest(t, instance, baseX, floorY, baseZ, dispenserBlockName, "east")
	setDispenserSlot(t, instance, baseX, floorY, baseZ, dispenserBlockName, 0, firework)
	triggerDispenser(t, instance, baseX, floorY, baseZ)

	instance.entityMu.Lock()
	var rocket *arrowEntity
	for _, candidate := range instance.arrows {
		if candidate.Firework {
			rocket = candidate
		}
	}
	instance.entityMu.Unlock()
	if rocket == nil || rocket.TypeID != instance.fireworkRocketTypeID {
		t.Fatalf("firework rocket entity = %+v, want firework type %d", rocket, instance.fireworkRocketTypeID)
	}
	if rocket.VelX < 0.45 || rocket.VelX > 0.55 || rocket.VelY < -0.02 || rocket.VelY > 0.02 ||
		rocket.VelZ < -0.02 || rocket.VelZ > 0.02 {
		t.Fatalf("firework velocity = (%v,%v,%v), want ~ (0.5,0,0)", rocket.VelX, rocket.VelY, rocket.VelZ)
	}
	if want := float64(baseX) + 0.5 + 0.5000099999997474; rocket.X != want {
		t.Fatalf("firework x = %v, want %v", rocket.X, want)
	}
	if rocket.FireworkLife < 30 || rocket.FireworkLife > 42 {
		t.Fatalf("firework life = %d, want 30..42 for flight=2", rocket.FireworkLife)
	}
	if len(rocket.FireworkExplosions) != 1 {
		t.Fatalf("firework explosions = %d, want 1", len(rocket.FireworkExplosions))
	}
	if remaining := dispenserSlot(t, instance, baseX, floorY, baseZ, 0); remaining.Count != 1 {
		t.Fatalf("firework slot count = %d, want 1 after consuming one rocket", remaining.Count)
	}
}
