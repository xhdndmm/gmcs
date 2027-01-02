//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strings"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
	"gmcs/internal/world/vanilla"
)

type mobInteractIDCache struct {
	saddle            int32
	lead              int32
	nameTag           int32
	shears            int32
	bowl              int32
	cod               int32
	salmon            int32
	amethystShard     int32
	bucket            int32
	goldIngot         int32
	pandaSpawnEgg     int32
	redMushroom       int32
	goldenApple       int32
	wolfArmor         int32
	ironGolemRepair   int32
	bucketFillSound   int32
	bucketFillOK      bool
	shearsSnipSound   int32
	shearsSnipOK      bool
	mooshroomShear    int32
	mooshroomShearOK  bool
	zvCureSound       int32
	zvCureOK          bool
	zvConvertedSound  int32
	zvConvertedOK     bool
	happyVillagerPart int32
	happyVillagerOK   bool
	eatSounds         [mobKindCount]int32
	eatSoundOK        [mobKindCount]bool
}

var mobInteractIDs = sync.OnceValue(func() mobInteractIDCache {
	var c mobInteractIDCache
	c.saddle = registry.ItemIDs["minecraft:saddle"]
	c.lead = registry.ItemIDs["minecraft:lead"]
	c.nameTag = registry.ItemIDs["minecraft:name_tag"]
	c.shears = registry.ItemIDs["minecraft:shears"]
	c.bowl = registry.ItemIDs["minecraft:bowl"]
	c.cod = registry.ItemIDs["minecraft:cod"]
	c.salmon = registry.ItemIDs["minecraft:salmon"]
	c.amethystShard = registry.ItemIDs["minecraft:amethyst_shard"]
	c.bucket = registry.ItemIDs["minecraft:bucket"]
	c.goldIngot = registry.ItemIDs["minecraft:gold_ingot"]
	c.pandaSpawnEgg = registry.ItemIDs["minecraft:panda_spawn_egg"]
	c.redMushroom = registry.ItemIDs["minecraft:red_mushroom"]
	c.goldenApple = registry.ItemIDs["minecraft:golden_apple"]
	c.wolfArmor = registry.ItemIDs[wolfArmorItemName]
	c.ironGolemRepair = registry.ItemIDs[ironGolemRepairItem]
	c.bucketFillSound, c.bucketFillOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:item.bucket.fill")
	c.shearsSnipSound, c.shearsSnipOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:item.shears.snip")
	c.mooshroomShear, c.mooshroomShearOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.mooshroom.shear")
	c.zvCureSound, c.zvCureOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.zombie_villager.cure")
	c.zvConvertedSound, c.zvConvertedOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.zombie_villager.converted")
	c.happyVillagerPart, c.happyVillagerOK = registry.StaticEntryID("minecraft:particle_type", "minecraft:happy_villager")
	genericEat, genericEatOK := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.generic.eat")
	for i := range mobKinds {
		name := mobKinds[i].name
		if name == "" {
			continue
		}
		id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity."+name+".eat")
		if !ok {
			id, ok = genericEat, genericEatOK
		}
		c.eatSounds[i] = id
		c.eatSoundOK[i] = ok
	}
	return c
})

func isItemID(stack item.Stack, id int32) bool {
	return id != 0 && !stack.IsEmpty() && stack.ItemID == id
}

// 生物交互：喂食、求偶、繁殖与挤奶。
//
// 对照来源：1.21.11 服务端反编译的 Animal.mobInteract（食物标签命中后
// 幼年加速成长/成年进入求偶）、Animal.spawnChildFromBreeding（双亲求偶
// 状态下接触后生成幼年个体、双方进入冷却）与 Cow.mobInteract（桶挤奶）。
//
// gmcs 用 AgeTicks（正数，剩余成长 tick）表示幼年，原版用负 Age；
// 喂食一次减少当前剩余成长的 10%（原版 getSpeedUpSecondsWhenFeeding）。
// 求偶状态通过实体事件 18（爱心粒子）同步给附近玩家；不额外占用元数据索引。

// mobFoodTag 返回该生物接受的食物物品标签；非可喂养生物返回空。
var mobFoodTagTable = [mobKindCount]string{
	mobCow:           "minecraft:cow_food",
	mobPig:           "minecraft:pig_food",
	mobSheep:         "minecraft:sheep_food",
	mobChicken:       "minecraft:chicken_food",
	mobRabbit:        "minecraft:rabbit_food",
	mobMooshroom:     "minecraft:cow_food",
	mobCat:           "minecraft:cat_food",
	mobOcelot:        "minecraft:cat_food",
	mobHorse:         "minecraft:horse_food",
	mobDonkey:        "minecraft:horse_food",
	mobMule:          "minecraft:horse_food",
	mobSkeletonHorse: "minecraft:horse_food",
	mobZombieHorse:   "minecraft:horse_food",
	mobCamel:         "minecraft:camel_food",
	// CamelHusk overrides isFood with the camel_husk_food tag; 1.21.11's
	// tag contains only minecraft:rabbit_foot.
	mobCamelHusk: "minecraft:camel_husk_food",
	mobArmadillo: "minecraft:armadillo_food",
	mobAxolotl:   "minecraft:axolotl_food",
	mobSniffer:   "minecraft:sniffer_food",
	mobTurtle:    "minecraft:turtle_food",
	mobNautilus:  "minecraft:nautilus_food",
	// 反编译 cwk.j：HappyGhast.isFood 使用 HAPPY_GHAST_FOOD 标签。
	mobHappyGhast: "minecraft:happy_ghast_food",
}

func mobFoodTag(kind mobKind) string {
	if kind >= mobKindCount {
		return ""
	}
	return mobFoodTagTable[kind]
}

// mobBodyEquipmentAllowed 报告物品是否能装备到该生物的 body 槽。
//
// 对照 1.21.11 的装备数据：马铠只适用于 minecraft:can_wear_horse_armor
// 实体标签中的 horse 与 zombie_horse（驴/骡/骆驼不能穿马铠）；羊驼/商队
// 羊驼的地毯来自 minecraft:wool_carpets 物品标签，因此苔藓地毯等非羊毛
// 地毯物品不会被误当作羊驼地毯。僵尸鹦鹉螺的 body 槽接受
// minecraft:can_wear_nautilus_armor 实体标签对应的五种鹦鹉螺铠甲。
func r1201OutOfMobInteractRange(px, py, pz, mx, my, mz, maxHoriz, maxVert float64) bool {
	if math.Abs(py-my) > maxVert {
		return true
	}
	dx, dz := px-mx, pz-mz
	if math.Abs(dx) > maxHoriz || math.Abs(dz) > maxHoriz {
		return true
	}
	return dx*dx+dz*dz > maxHoriz*maxHoriz
}

type r1508MobArmorCache struct {
	horseArmor    map[int32]bool
	nautilusArmor map[int32]bool
}

var r1508MobArmorIDs = sync.OnceValue(func() r1508MobArmorCache {
	c := r1508MobArmorCache{
		horseArmor:    make(map[int32]bool, 8),
		nautilusArmor: make(map[int32]bool, 8),
	}
	for _, name := range registry.ItemNames() {
		if strings.HasSuffix(name, "_horse_armor") {
			if id, ok := registry.ItemIDs[name]; ok {
				c.horseArmor[id] = true
			}
		} else if strings.HasSuffix(name, "_nautilus_armor") {
			if id, ok := registry.ItemIDs[name]; ok {
				c.nautilusArmor[id] = true
			}
		}
	}
	return c
})

func mobBodyEquipmentAllowed(kind mobKind, stack item.Stack) bool {
	if stack.IsEmpty() {
		return false
	}
	switch kind {
	case mobWolf:
		return stack.ItemID == mobInteractIDs().wolfArmor
	case mobLlama, mobTraderLlama:
		return registry.ItemInTag("minecraft:wool_carpets", stack.ItemID)
	case mobHappyGhast:
		// 1.21.11 HappyGhast.canUseSlot(BODY) 接受 #minecraft:harnesses
		// 物品标签（16 种颜色的挽具），不是 SADDLE 槽。
		return registry.ItemInTag("minecraft:harnesses", stack.ItemID)
	case mobHorse, mobZombieHorse:
		return r1508MobArmorIDs().horseArmor[stack.ItemID]
	case mobNautilus, mobZombieNautilus:
		return r1508MobArmorIDs().nautilusArmor[stack.ItemID]
	}
	return false
}

// mobAcceptsBodyEquipment 报告生物当前是否接受这件 body 装备。
// 对照 1.21.11 的 Wolf.mobInteract：狼铠要求已剔服、属于该玩家且 body 槽为空
// （成年由调用方保证）；马/羊驼等沿用既有的“可反复覆盖”简化。
// AbstractNautilus.canUseSlot 要求 body/saddle 槽的拥有者已驯服且非幼年，
// 因此野生僵尸鹦鹉螺不会穿鹦鹉螺铠甲。
func mobAcceptsBodyEquipment(m *mob, player *session) bool {
	if m.Kind == mobNautilus || m.Kind == mobZombieNautilus {
		return m.Tamed && !m.Baby
	}
	if m.Kind == mobHappyGhast {
		// HappyGhast.canUseSlot：活着的成年个体才能使用 BODY 槽。
		return !m.Baby
	}
	if m.Kind != mobWolf {
		return true
	}
	return m.Tamed && m.Owner == player.name && m.Equipment[protocol.EquipmentBody].IsEmpty()
}

// tryPigInteraction 处理给可骑乘生物上鞍或骑乘。猪有专门的 Saddle 元数据；
// 马/驴/骡/骆驼/骷髅马/僵尸马共用同一套简化骑乘路径；快乐恶魂使用 BODY
// 槽的挽具，而不是 Saddle。
// 返回 true 表示本次交互已被消费，不再走食物/繁殖逻辑。
func (s *Server) tryPigInteraction(player *session, targetID int32) bool {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	if player.sneaking || player.mountedVehicle.Load() != 0 {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	slot := player.selectedHotbarSlot()
	held := player.inventory.Get(slot)
	s.entityMu.Lock()
	m := s.mobs[targetID]
	if m == nil || m.Dead || !isRideableMob(m.Kind) || m.Dim != player.dimensionID() ||
		r1201OutOfMobInteractRange(px, py, pz, m.X, m.Y, m.Z, playerEntityInteractionRange(player), 3) {
		s.entityMu.Unlock()
		return false
	}
	// CamelHusk.interact 在调用 super 前执行 setPersistenceRequired；gmcs 的
	// 骑乘交互入口对应这个右键动作，因此任何有效交互都应清除自然反弃用。
	if m.Kind == mobCamelHusk {
		m.PersistenceRequired = true
		if len(m.MobPassengers) > 0 {
			s.entityMu.Unlock()
			return false
		}
	}
	// 食物优先于骑乘（原版 Animal/AbstractHorse.mobInteract 先处理喂食）；
	// 返回 false 交给 handleInteract 的食物/繁殖分支。
	if mobAcceptsFood(m.Kind, held) {
		s.entityMu.Unlock()
		return false
	}
	// body 装备（马铠/羊驼地毯/狼铠/快乐恶魂挽具）优先于骑乘：否则已上鞍
	// 的马或羊驼会直接骑上去，装备永远无法通过右键穿上。
	if mobBodyEquipmentAllowed(m.Kind, held) && mobAcceptsBodyEquipment(m, player) {
		s.entityMu.Unlock()
		return false
	}
	// 1.21.11 AbstractNautilus.canUseSlot 只允许已驯服的成年个体使用鞍槽；
	// 未驯服时手持鞍右键不能直接上鞍，必须先喂 pufferfish 驯服。
	if m.Kind == mobNautilus && (!m.Tamed || m.Baby) {
		s.entityMu.Unlock()
		return false
	}
	if m.Kind == mobHappyGhast {
		// 挽具走 BODY 装备槽（handleInteract 的 body 装备分支）；未装备
		// 挽具或幼年个体不能进入骑乘分支。
		if !f24GhastRideable(m) {
			s.entityMu.Unlock()
			return false
		}
	} else if !m.Saddle && mobRequiresSaddle(m.Kind) {
		if !isItemID(held, mobInteractIDs().saddle) {
			s.entityMu.Unlock()
			return false
		}
		m.Saddle = true
		if m.Kind == mobNautilus || m.Kind == mobZombieNautilus {
			m.SaddleHomeSet = true
			m.SaddleHomeX, m.SaddleHomeY, m.SaddleHomeZ = m.X, m.Y, m.Z
		}
		// gmcs 没有独立的马驯服小游戏；给可骑乘的 AbstractHorse 上鞍即视为
		// 已驯服，使箱子驴/骡与羊驼的箱子交互可达（原版由驯服流程设置）。
		switch m.Kind {
		case mobHorse, mobDonkey, mobMule, mobCamel, mobCamelHusk:
			m.Tamed = true
		}
		id, kind, dim, x, z := m.ID, m.Kind, m.Dim, m.X, m.Z
		s.entityMu.Unlock()
		if player.gameModeID() != uint8(config.GameModeCreative) {
			cur := player.inventory.Get(slot)
			if isItemID(cur, mobInteractIDs().saddle) && cur.Count > 0 {
				cur.Count--
				if cur.Count <= 0 {
					cur = item.Empty()
				}
				player.inventory.Set(slot, cur)
				player.syncInventorySlot(slot)
			}
		}
		// 猪鞍与鹦鹉螺鞍都走 EquipmentSlot.SADDLE（协议槽 7）的 Set Equipment
		// 包（1.21.11 的鞍不再是实体元数据；猪索引 17 是 DATA_BOOST_TIME）。
		// 快乐恶魂挽具由 body 装备分支发送 Set Equipment。
		if kind == mobPig || kind == mobNautilus || kind == mobZombieNautilus {
			if packet := mobSaddleEquipmentPacket(id); packet != nil {
				s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
			}
		}
		return true
	}
	// AbstractNautilus.mobInteract 只在 isTame() 时调用 doPlayerRide；野生
	// 僵尸鹦鹉螺必须先通过 minecraft:nautilus_taming_items 驯服，不能像
	// 羊驼那样靠首次骑乘直接驯服。
	if m.Kind == mobZombieNautilus && !m.Tamed {
		s.entityMu.Unlock()
		return false
	}
	// 羊驼/商队羊驼没有鞍槽：驯服后可直接骑乘；其他生物必须已上鞍。
	// 快乐恶魂的“鞍”是 BODY 槽挽具，已在上面检查。
	if m.Kind != mobHappyGhast {
		if !mobRequiresSaddle(m.Kind) {
			if !m.Tamed {
				// 原版羊驼通过反复骑乘驯服；gmcs 简化为首次骑乘即驯服。
				m.Tamed = true
			}
		} else if !m.Saddle {
			s.entityMu.Unlock()
			return false
		}
	}
	seatIndex := m.passengerCount()
	if seatIndex >= mobMaxPassengers(m.Kind) || !m.addPassenger(player) {
		s.entityMu.Unlock()
		return false
	}
	player.mountedVehicle.Store(m.ID)
	player.vehicleInput.Store(0)
	player.resetMovementState()
	id, dim := m.ID, m.Dim
	x, y, z := mobSeatPosition(m, seatIndex)
	yaw := m.Yaw
	packet := protocol.EncodeSetPassengers(id, mobPassengerIDs(m))
	s.entityMu.Unlock()
	player.setPlayerPosition(x, y, z, yaw, player.pitchOrZero())
	player.tryWrite(packet)
	s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	return true
}

// handleInteract 处理 Interact 包的交互动作（非攻击）。
func (s *Server) handleInteract(player *session, details protocol.InteractDetails) {
	if s == nil || player == nil || player.isDead() || details.Action == protocol.InteractActionAttack {
		return
	}
	if player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if s.tryUseInteraction(player, details) {
		return
	}
	// 盔甲架：按点击槽位/物品装备槽交换装备（原版 ArmorStand.interactAt）。
	if s.tryArmorStandInteraction(player, details) {
		return
	}
	// 已驯服的狼：主人手持剪刀右键取下狼铠（原版 Entity.attemptToShearEquipment）。
	if s.tryTransferLeashToMob(player, details) {
		return
	}
	if s.tryShearWolfArmor(player, details) || s.tryShearMobSaddle(player, details) {
		return
	}
	// 已驯服的鹦鹉：主人空手右键放到左/右肩。
	// 原版 1.21.11 的肩乘由 LandOnOwnersShoulderGoal 自动触发，右键只会
	// 切换坐下；gmcs 按本批需求提供右键上肩，潜行右键仍走坐下切换。
	if s.tryMountParrot(player, details) {
		return
	}
	// 已驯服猫/狼/鹦鹉：空手右键切换坐下/站起（原版 TamableAnimal）。
	if s.tryToggleTamedSitting(player, details) {
		return
	}
	// 箱子驴/骡/羊驼：已装备箱子时打开骑乘容器窗口；未装备时手持箱子
	// 可装备。必须在骑乘路径之前处理，否则右键会被当作上马。
	if s.tryChestedMobInteraction(player, details.TargetID, details.Hand) {
		return
	}
	// 猪：空手骑乘已上鞍的猪；手持鞍时先上鞍。
	if s.tryPigInteraction(player, details.TargetID) {
		return
	}
	// 美西螈：水桶右键收起为美西螈桶（原版 Bucketable）。
	if s.tryBucketAxolotl(player, details) {
		return
	}
	if s.tryUseItemFrame(player, details.TargetID, details.Hand) {
		return
	}
	// 箱子船右键优先打开库存；熔炉矿车先尝试加燃料，再骑乘。
	if s.tryOpenVehicleContainer(player, details.TargetID) ||
		s.tryFuelFurnaceMinecart(player, details.TargetID, details.Hand) ||
		s.tryMountVehicle(player, details.TargetID) {
		return
	}
	// 村民/流浪商人：空手或任意手持物右键都打开交易窗口（原版 Merchant.use）。
	if s.tryOpenMerchant(player, details.TargetID) {
		return
	}
	// 僵尸村民：带虚弱效果时用金苹果开始治愈（原版 ZombieVillager.mobInteract）。
	if s.tryCureZombieVillager(player, details) {
		return
	}
	// 铜傀儡：蜜脾打蜡、斧头除蜡/刮削氧化层、剪刀取天线（原版
	// CopperGolem.mobInteract）。
	if s.tryCopperGolemInteraction(player, details) {
		return
	}
	px, py, pz, _, _ := player.playerPosition()
	handSlot := player.selectedHotbarSlot()
	if details.Hand == 1 {
		handSlot = item.SlotOffhand
	}
	held := player.inventory.Get(handSlot)
	if held.IsEmpty() {
		return
	}

	s.entityMu.Lock()
	m := s.mobs[details.TargetID]
	if m == nil || m.Dead || m.Dim != player.dimensionID() ||
		r1201OutOfMobInteractRange(px, py, pz, m.X, m.Y, m.Z, playerEntityInteractionRange(player), 4) {
		s.entityMu.Unlock()
		return
	}
	stats := mobKinds[m.Kind]
	var packets [][]byte
	consumed := false
	// tamedAnimal/tamedKind 记录本次交互是否成功驯服；原版 TAME_ANIMAL
	// 需要实体锁外的玩家上下文，因此在释放 entityMu 后统一触发进度。
	tamedAnimal := false
	var singlePandaBirth *pendingPandaBirth
	tamedKind := m.Kind
	// bucketRemainder 对应 AbstractNautilus.usePlayerItem 对
	// #minecraft:nautilus_bucket_food 的处理：消耗鱼桶后把空桶放回原槽。
	bucketRemainder := false
	allayDuplicate := false
	woolDrop := int32(0)
	woolColor := uint8(0)
	sheared := false
	snowPumpkinDrop := false
	shearDamaged := false
	mooshroomSheared := false
	mooshroomVariant := uint8(0)
	var mooshroomID int32
	var mooshroomName string
	var mooshroomNameVisible bool
	var mooshroomYaw, mooshroomPitch float32
	var interactDrops []item.Stack
	replaceHeldWithItem := func(result item.Stack) {
		if held.Count <= 1 {
			player.inventory.Set(handSlot, result)
			player.syncInventorySlot(handSlot)
			return
		}
		held.Count--
		player.inventory.Set(handSlot, held)
		player.syncInventorySlot(handSlot)
		remaining, changed := player.inventory.Add(result)
		for _, changedSlot := range changed {
			player.syncInventorySlot(changedSlot)
		}
		if remaining > 0 {
			drop := result
			drop.Count = remaining
			interactDrops = append(interactDrops, drop)
		}
	}

	ids := mobInteractIDs()
	// 牵引绳：再次使用解除；否则绑定到玩家。物品消耗由下方统一处理。
	if isItemID(held, ids.lead) {
		if m.LeashHolder == player.uuid {
			m.LeashHolder = [16]byte{}
			m.LeashHolderID = 0
			packets = append(packets, protocol.EncodeSetEntityLink(m.ID, 0))
		} else if len(m.MobPassengers) == 0 {
			// 1.21.11 MC-304212：被其他生物骑乘时禁止拴绳；移除骑手后可正常拴绳。
			m.LeashHolder = player.uuid
			m.LeashHolderID = player.entityID
			m.LeashAttachTick = s.worldAge.Load()
			if m.Kind == mobZombieHorse {
				m.PersistenceRequired = true
			}
			packets = append(packets, protocol.EncodeSetEntityLink(m.ID, player.entityID))
			consumed = true
		}
	} else if isItemID(held, ids.nameTag) && held.CustomName != "" {
		m.CustomName = held.CustomName
		m.CustomNameVisible = true
		packets = append(packets,
			protocol.EncodeEntityMetadataOptionalText(m.ID, protocol.EntityMetadataCustomNameIndex,
				protocol.AppendNBTString(nil, m.CustomName)),
			protocol.EncodeEntityMetadataBool(m.ID, protocol.EntityMetadataCustomNameVisibleIndex, true))
		consumed = true
	} else if m.Kind == mobIronGolem && isItemID(held, ids.ironGolemRepair) {
		// 铁傀儡治疗（原版 IronGolem.mobInteract）：恢复 25 点生命、播放修复
		// 音效，生存模式消耗 1 个铁锭；生命已满时不消耗（见 iron_golem.go）。
		var repairPackets [][]byte
		repairPackets, consumed = repairIronGolem(m, stats.health)
		packets = append(packets, repairPackets...)
	} else if m.Kind == mobOcelot && !m.Baby && !m.Tamed && !m.Trusting &&
		registry.ItemInTag(mobTameFoodTag(m.Kind), held.ItemID) {
		// 原版 Ocelot.mobInteract：未被信任的豹猫吃下猫食（生鳕鱼/生鲑鱼）后
		// 按 1/3 概率 setTrusting(true) 并生成爱心粒子。信任不是驯服：不设置
		// Tamed/Owner，豹猫不会坐下或跟随，只会停止躲避玩家。
		if s.nextRandom()%3 == 0 {
			m.Trusting = true
			packets = append(packets,
				protocol.EncodeEntityMetadataBool(m.ID, protocol.EntityMetadataOcelotTrustingIndex, true),
				protocol.EncodeEntityEvent(m.ID, protocol.EntityEventLove))
		}
		consumed = true
	} else if m.Kind != mobOcelot && !m.Tamed &&
		(isTamableMob(m.Kind) || (m.Kind == mobNautilus && !m.Baby)) {
		tag := mobTameFoodTag(m.Kind)
		if tag != "" && registry.ItemInTag(tag, held.ItemID) {
			if m.Kind == mobNautilus &&
				registry.ItemInTag("minecraft:nautilus_bucket_food", held.ItemID) {
				bucketRemainder = true
			}
			if s.nextRandom()%3 == 0 {
				m.Tamed = true
				m.Sitting = false
				m.Owner = player.name
				tamedAnimal = true
				tamedKind = m.Kind
				if m.Kind == mobNautilus {
					// Entity.interact 的 setPersistenceRequired 在鹦鹉螺上同样
					// 生效，避免交互过的个体按远处距离消失。
					m.PersistenceRequired = true
				}
				if m.Kind == mobWolf {
					// 原版 Wolf.applyTamingSideEffects 会把生命补满到驯服
					// 上限 40（见 wolfTamedMaxHealth）。
					m.Health = wolfMaxHealth(m)
					if packet := wolfHealthUpdateLocked(m); packet != nil {
						packets = append(packets, packet)
					}
				}
				packets = append(packets, protocol.EncodeEntityMetadataByte(m.ID, protocol.EntityMetadataTamableFlagsIndex, 4))
			}
			consumed = true
		}
	} else if m.Kind == mobNautilus && m.Tamed && !m.Baby &&
		m.Health < stats.health && nautilusAcceptsFood(m, held) {
		// AbstractNautilus.mobInteract：已驯服且生命未满时，吃任何
		// nautilus_food 恢复 2 × 食物营养值；鱼桶会留下空桶。
		heal := float32(1)
		if food, ok := registry.Food(held.ItemID); ok {
			heal = float32(2 * food.Nutrition)
		}
		m.Health = min(stats.health, m.Health+heal)
		packets = append(packets,
			protocol.EncodeEntityMetadataFloat(m.ID, protocol.EntityMetadataLivingHealthIndex, m.Health))
		consumed = true
		if registry.ItemInTag("minecraft:nautilus_bucket_food", held.ItemID) {
			bucketRemainder = true
		}
	} else if m.Kind == mobWolf && m.Tamed && m.Health < wolfMaxHealth(m) &&
		registry.ItemInTag(mobTameFoodTag(mobWolf), held.ItemID) {
		// 原版 Wolf.mobInteract：已驯服且生命未满时，任意玩家喂食狼食物
		// 恢复 2 点生命；治疗上限是驯服后的 20 点。
		m.Health = min(wolfMaxHealth(m), m.Health+wolfFeedHealAmount)
		consumed = true
		if packet := wolfHealthUpdateLocked(m); packet != nil {
			packets = append(packets, packet)
		}
	} else if m.Kind == mobCat && m.Tamed && m.Owner == player.name {
		// 原版 Cat.mobInteract：主人手持染料右键已驯服的猫，消耗 1 个染料
		// 并把 DATA_COLLAR_COLOR 改为对应 DyeColor；颜色未变化时不消耗。
		if color, ok := catCollarColorForStack(held); ok && color != m.CatCollarColor {
			m.CatCollarColor = color
			packets = append(packets, catCollarMetadata(m.ID, color))
			consumed = true
		}
	} else if m.Kind == mobSheep && !m.Baby {
		// 原版 Sheep.mobInteract：染料改变 DATA_WOOL_ID（索引 17 Byte）。
		if color, ok := catCollarColorForStack(held); ok && color != m.SheepColor {
			m.SheepColor = color
			packets = append(packets, protocol.EncodeEntityMetadataByte(m.ID, 17, color))
			consumed = true
		}
	}
	// 剪刀剪羊毛：第一次剪下 1–3 个羊毛；羊进入 sheared 状态。
	if !m.Baby && m.Kind == mobSheep && !m.Sheared && isItemID(held, ids.shears) {
		m.Sheared = true
		woolDrop = 1 + int32(s.nextRandom()%3)
		woolColor = m.SheepColor
		sheared = true
	} else if m.Kind == mobSnowGolem && isItemID(held, ids.shears) &&
		!m.Equipment[protocol.EquipmentHead].IsEmpty() {
		// 雪傀儡剪南瓜：取下头部装备并掉出雕刻南瓜，剪刀损耗 1 点。
		m.Equipment[protocol.EquipmentHead] = item.Empty()
		packets = append(packets, mobEquipmentPacket(m))
		snowPumpkinDrop = true
		shearDamaged = true
		sheared = true
	} else if !m.Baby && m.Kind == mobMooshroom && isItemID(held, ids.shears) {
		// 哞菇剪取（原版 Mooshroom.shear）：掉落 5 个红蘑菇、播放剪取音效，
		// 并在原位置转换成牛。原版 convertTo 无法原地改实体类型，因此新建
		// 一只牛并移除哞菇；自定义名沿用（与发射器剪取路径一致）。
		m.Dead = true
		delete(s.mobs, m.ID)
		mooshroomSheared = true
		mooshroomVariant = m.MooshroomVariant
		mooshroomID = m.ID
		mooshroomName, mooshroomNameVisible = m.CustomName, m.CustomNameVisible
		mooshroomYaw, mooshroomPitch = m.Yaw, m.Pitch
		shearDamaged = true
		sheared = true
	} else if !m.Baby && m.Kind == mobMooshroom && isItemID(held, ids.bowl) {
		// 对哞菇使用碗获得蘑菇煲；碗被替换而不是消耗。
		if stewStack, err := item.FromName("minecraft:mushroom_stew", 1); err == nil {
			replaceHeldWithItem(stewStack)
		}
	} else if m.Kind == mobDolphin && !m.Baby && m.Dim == world.DimensionOverworld &&
		(isItemID(held, ids.cod) || isItemID(held, ids.salmon)) {
		// 海豚引路：喂食生鳕鱼/生鲑鱼后记录最近 buried_treasure 中心作为
		// 引路目标（原版海豚会把玩家带向最近宝藏；结构查询使用 worldgen
		// 官方 random_spread 定位）。
		cx, cz := int(math.Floor(m.X))>>4, int(math.Floor(m.Z))>>4
		if tx, tz, ok := vanilla.LocateStructure(s.config.WorldSeed, "minecraft:overworld",
			"minecraft:buried_treasure", cx, cz, 64); ok {
			m.dolphinState().GuideX = float64(tx*16 + 8)
			m.dolphinState().GuideZ = float64(tz*16 + 8)
			m.dolphinState().GuideTicks = 1200
			m.dolphinState().GuidePlayer = player.name
			m.PersistenceRequired = true
			consumed = true
		}
	} else if consumed || sheared {

		// 驯服食物/剪毛已处理，跳过后续食物/繁殖分支。
	} else if m.Kind == mobAllay && isItemID(held, ids.amethystShard) &&
		m.DuplicationCooldown == 0 && s.allayDancing(m) {
		// Allay 复制（原版 Allay.mobInteract 的紫水晶碎片分支）：跳舞中且
		// 未在冷却时消耗 1 个碎片，解锁后生成新的 Allay（见 allay.go）。
		// 碎片在生成成功后才消耗，避免注册表缺数据时白白吃讲物品。
		allayDuplicate = true
	} else if m.Kind == mobAllay && !held.IsEmpty() && m.AllayHeld.IsEmpty() {
		// Allay 携带玩家给予的物品，40 tick 后投递（见 allay_delivery.go）。
		// 对应原版 Allay.mobInteract 的空手 Allay 分支：setItemInHand 让客户端
		// 渲染手持物品，并把 LIKED_PLAYER 记忆写成当前玩家 UUID。
		// 已拿到手上的物品优先：清除正在飞向的掉落物目标。
		m.AllayHeld = held
		m.AllayHeld.Count = 1
		m.AllayHeldTicks = allayDeliveryTicks
		m.AllayTargetID = 0
		m.AllayLikedPlayer = player.uuid
		m.AllayLikedPlayerSet = true
		packets = append(packets, allayHeldEquipmentMetadata(m))
		consumed = true
	} else if !m.Baby && mobBodyEquipmentAllowed(m.Kind, held) && mobAcceptsBodyEquipment(m, player) {
		// body 槽一次只装备 1 件：地毯等可堆叠物品不能把整组数量写进
		// 装备槽，否则客户端会渲染出不可能的物品堆栈。
		equipped := held
		equipped.Count = 1
		m.Equipment[protocol.EquipmentBody] = equipped
		if m.Kind == mobZombieHorse {
			m.PersistenceRequired = true
		}
		packets = append(packets, mobEquipmentPacket(m))
		consumed = true
	} else if (m.Kind == mobCow || m.Kind == mobMooshroom) && !m.Baby && isItemID(held, ids.bucket) {
		milk, err := item.FromName("minecraft:milk_bucket", 1)
		if err == nil {
			replaceHeldWithItem(milk)
			if ids.bucketFillOK {
				packets = append(packets, protocol.EncodeEntitySoundEffect(
					ids.bucketFillSound, protocol.SoundCategoryNeutral, m.ID, 1, 1, 0))
			}
		}
	} else if m.Kind == mobPiglin && !m.Baby && isItemID(held, ids.goldIngot) {
		// 猪灵以物易物：消耗 1 个金锭并进入 120 tick 欣赏阶段，由 tickMobs
		// 的 tickPiglinBarterPickupLocked 在倒计时后抛出战利品。
		if stack, ok := s.rollPiglinBarter(); ok {
			m.PiglinBarterTicks = piglinBarterAdmireTicks
			m.PiglinBarterResult = stack
			consumed = true
		}
	} else if m.Kind == mobPanda && !m.Baby && isItemID(held, ids.pandaSpawnEgg) {
		// 熊猫单亲繁殖路径（原版 SpawnEggItem 对成年熊猫右键调用 setGenesFromParents(mother, null)）。
		main, hidden := s.pandaOffspringGenes(m, nil)
		singlePandaBirth = &pendingPandaBirth{
			dim: m.Dim, x: m.X, y: m.Y, z: m.Z, main: main, hidden: hidden,
		}
		consumed = true
	} else if m.Kind == mobZombieHorse && !m.Baby && isItemID(held, ids.redMushroom) {
		// 1.21.11 僵尸马：红蘑菇治疗（+3 HP）并将僵尸马转为持久化。
		m.PersistenceRequired = true
		if m.Health < stats.health {
			m.Health = min(stats.health, m.Health+3)
			packets = append(packets, protocol.EncodeEntityMetadataFloat(
				m.ID, protocol.EntityMetadataLivingHealthIndex, m.Health))
			consumed = true
		}
	} else if m.Kind == mobCamelHusk && !m.Baby && m.Health < stats.health &&
		mobAcceptsFood(m.Kind, held) {
		// Camel.handleEating：受伤的 CamelHusk 吃 rabbit_foot 恢复 2 点生命；
		// canFallInLove/canMate/getBreedOffspring 均被覆盖为不可繁殖，因此这里
		// 不进入求偶分支。生命已满时原版不消耗食物。
		m.Health = min(stats.health, m.Health+2)
		packets = append(packets, protocol.EncodeEntityMetadataFloat(
			m.ID, protocol.EntityMetadataLivingHealthIndex, m.Health))
		consumed = true
	} else if stats.ageable && (m.Kind != mobNautilus || m.Tamed || m.Baby) {
		// 幼年：喂食加速成长（不消耗饥饿值/不进入求偶）。鹦鹉螺成年未驯服
		// 时只接受 taming_items，走不到这里的求偶分支。
		accepted := mobAcceptsFood(m.Kind, held)
		if m.Kind == mobNautilus {
			accepted = nautilusAcceptsFood(m, held)
		}
		fedForGrowth := false
		if m.Baby && accepted {
			m.AgeTicks -= max(1, m.AgeTicks/10)
			consumed = true
			fedForGrowth = true
		} else if !m.Baby && m.Kind != mobHappyGhast && m.LoveTicks == 0 && m.BreedCooldown == 0 && accepted {
			// 成年：进入求偶；原版只在成功 setInLove 时消耗一个食物。
			// HappyGhast.canFallInLove 恒为 false，成年个体吃雪球不会繁殖。
			m.LoveTicks = mobLoveTicks
			packets = append(packets, protocol.EncodeEntityEvent(m.ID, protocol.EntityEventLove))
			consumed = true
		}
		if fedForGrowth {
			if ids.happyVillagerOK {
				packets = append(packets, protocol.EncodeLevelParticles(
					m.X, m.Y+float64(mobBodyHeight(m.Kind))*0.5, m.Z, 0.3, 0.3, 0.3, 0, 7, ids.happyVillagerPart, false))
			}
		}
		if consumed {
			if ids.eatSoundOK[m.Kind] {
				packets = append(packets, protocol.EncodeEntitySoundEffect(
					ids.eatSounds[m.Kind], protocol.SoundCategoryNeutral, m.ID, 1, 1, 0))
			}
		}
		if consumed && m.Kind == mobNautilus &&
			registry.ItemInTag("minecraft:nautilus_bucket_food", held.ItemID) {
			bucketRemainder = true
		}
	}

	heldBeforeInteract := held
	if consumed && player.gameModeID() != uint8(config.GameModeCreative) {
		if bucketRemainder {
			if bucket, err := item.FromName("minecraft:bucket", 1); err == nil {
				replaceHeldWithItem(bucket)
			}
		} else {
			cur := player.inventory.Get(handSlot)
			if cur.ItemID == held.ItemID && cur.Count > 0 {
				cur.Count--
				if cur.Count <= 0 {
					cur = item.Empty()
				}
				player.inventory.Set(handSlot, cur)
				player.syncInventorySlot(handSlot)
			}
		}
	}
	x, y, z, dim := m.X, m.Y, m.Z, m.Dim
	interactedKind, interactedBaby := m.Kind, m.Baby
	s.entityMu.Unlock()

	for _, drop := range interactDrops {
		s.spawnItem(dim, drop, x, y+0.5, z, 0, 0.2, 0, itemPickupDelayPlayer)
	}

	advancementTriggerPlayerInteractedWithEntity(s, player, mobKinds[interactedKind].name, interactedBaby, heldBeforeInteract)
	if singlePandaBirth != nil {
		s.addMobSpawnWithPandaGenes(singlePandaBirth.dim, mobPanda,
			singlePandaBirth.x, singlePandaBirth.y, singlePandaBirth.z,
			0, true, int(singlePandaBirth.main), int(singlePandaBirth.hidden), nil)
		advancementTriggerBredAnimals(s, player, mobKinds[mobPanda].name, mobKinds[mobPanda].name, mobKinds[mobPanda].name)
	}
	if tamedAnimal {
		// 原版 CriteriaTriggers.TAME_ANIMAL 在 TamableAnimal.tame 成功时触发；
		// 必须在释放 entityMu 后执行，奖励战利品会生成掉落物实体。
		advancementTriggerTameAnimal(s, player, mobKinds[tamedKind].name)
	}

	if woolDrop > 0 {
		s.spawnMobLootItem(dim, x, y, z, woolItemNameForColor(woolColor), woolDrop)
	}
	if snowPumpkinDrop {
		s.spawnMobLootItem(dim, x, y, z, "minecraft:carved_pumpkin", 1)
	}
	if mooshroomSheared {
		// 音效先于移除包发出，客户端才能把音效定位到哞菇实体。
		if ids.mooshroomShearOK {
			s.broadcastToNearby(dim, protocol.EncodeEntitySoundEffect(
				ids.mooshroomShear, protocol.SoundCategoryNeutral, mooshroomID, 1, 1, 0), x, z, s.playerSnapshot())
		}
		s.broadcastToNearby(dim, protocol.EncodeRemoveEntities([]int32{mooshroomID}), x, z, s.playerSnapshot())
		s.untrackEntityEverywhere(mooshroomID)
		s.addMobSpawnConfigured(dim, mobCow, x, y, z, 0, false, func(cow *mob) {
			cow.Baby = false
			cow.AgeTicks = 0
			cow.CustomName = mooshroomName
			cow.CustomNameVisible = mooshroomNameVisible
			cow.Yaw = mooshroomYaw
			cow.Pitch = mooshroomPitch
		})
		// 原版根据变体掉落 5 个对应颜色蘑菇。
		mushroom := "minecraft:red_mushroom"
		if mooshroomVariant == 1 {
			mushroom = "minecraft:brown_mushroom"
		}
		for i := 0; i < 5; i++ {
			s.spawnMobLootItem(dim, x, y, z, mushroom, 1)
		}
	}
	if shearDamaged && player.gameModeID() != uint8(config.GameModeCreative) {
		player.damageInventoryItem(handSlot, 1)
	}
	if allayDuplicate && s.duplicateAllay(m) != nil &&
		player.gameModeID() != uint8(config.GameModeCreative) {
		// 复制成功后重读槽位，避免并发改动导致旧快照覆写或错扣物品。
		cur := player.inventory.Get(handSlot)
		if cur.ItemID == held.ItemID && cur.Count > 0 {
			cur.Count--
			if cur.Count <= 0 {
				cur = item.Empty()
			}
			player.inventory.Set(handSlot, cur)
			player.syncInventorySlot(handSlot)
		}
	}
	for _, packet := range packets {
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	}
}

// tryArmorStandInteraction 实现 1.21.11 ArmorStand.interactAt 的装备交换：
// 手持物品放入 getEquipmentSlotForItem 选出的槽位（盔甲按部位、盾牌副手，
// 其余主手），空手移除点击到的已装备槽位。DisabledSlots 的交互、取出、
// 放入位与“未显示手臂时禁用手部槽”都按原版处理。
func (s *Server) tryArmorStandInteraction(player *session, details protocol.InteractDetails) bool {
	if player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	handSlot := player.selectedHotbarSlot()
	if details.Hand == 1 {
		handSlot = item.SlotOffhand
	}
	held := player.inventory.Get(handSlot)
	// 命名牌与牵引绳由 handleInteract 的通用路径处理，ArmorStand.interactAt
	// 对命名牌返回 PASS。
	ids := mobInteractIDs()
	if isItemID(held, ids.nameTag) || isItemID(held, ids.lead) {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	m := s.mobs[details.TargetID]
	if m == nil || m.Dead || m.Kind != mobArmorStand || m.Dim != player.dimensionID() ||
		r1201OutOfMobInteractRange(px, py, pz, m.X, m.Y, m.Z, playerEntityInteractionRange(player), 4) {
		s.entityMu.Unlock()
		return false
	}
	if m.ArmorStandFlags&armorStandFlagMarker != 0 {
		// ArmorStand.interactAt 对 Marker 返回 PASS，不能交换装备。
		s.entityMu.Unlock()
		return true
	}
	clickedY := m.Y + 1
	if details.Action == protocol.InteractActionInteractAt && isFiniteFloat32(details.TargetY) {
		clickedY = float64(details.TargetY)
	}
	handChanged := false
	equipmentChanged := false
	if !held.IsEmpty() {
		slot := armorStandEquipmentSlotForItem(m, held)
		if !armorStandSlotDisabled(m, slot) {
			equipmentChanged, handChanged = armorStandSwapItem(player, m, slot, held, handSlot)
		}
	} else {
		slot := armorStandClickedSlot(m, clickedY)
		if armorStandSlotDisabled(m, slot) {
			// 原版在点击槽被禁用时回退到物品默认槽（空手时是主手）。
			slot = armorStandEquipmentSlotForItem(m, item.Empty())
		}
		if !m.Equipment[slot].IsEmpty() {
			equipmentChanged, handChanged = armorStandSwapItem(player, m, slot, held, handSlot)
		}
	}
	var packet []byte
	if equipmentChanged {
		packet = mobEquipmentSyncPacket(m)
	}
	dim, x, z := m.Dim, m.X, m.Z
	s.entityMu.Unlock()
	if handChanged {
		player.syncInventorySlot(handSlot)
	}
	if packet != nil {
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	}
	return true
}

// armorStandSwapItem 对应 ArmorStand.swapItem：检查取出/放入禁用位，
// 创造模式复制 1 件而不消耗手持物品；多于 1 件时只装备 1 件；否则与
// 玩家手持槽互换。
func armorStandSwapItem(player *session, m *mob, slot int, held item.Stack, handSlot int) (equipmentChanged, handChanged bool) {
	current := m.Equipment[slot]
	if !current.IsEmpty() && armorStandTakeDisabled(m, slot) {
		return false, false
	}
	if current.IsEmpty() && armorStandPutDisabled(m, slot) {
		return false, false
	}
	if player.gameModeID() == uint8(config.GameModeCreative) && current.IsEmpty() && !held.IsEmpty() {
		equipped := held
		equipped.Count = 1
		m.Equipment[slot] = equipped
		return true, false
	}
	if !held.IsEmpty() && held.Count > 1 {
		if !current.IsEmpty() {
			return false, false
		}
		equipped := held
		equipped.Count = 1
		m.Equipment[slot] = equipped
		held.Count--
		player.inventory.Set(handSlot, held)
		return true, true
	}
	m.Equipment[slot] = held
	player.inventory.Set(handSlot, current)
	return true, true
}

// mobAcceptsFood 报告物品是否属于该生物的食用标签。
func mobAcceptsFood(kind mobKind, stack item.Stack) bool {
	if stack.IsEmpty() {
		return false
	}
	if kind == mobZombieHorse {
		return isItemID(stack, mobInteractIDs().redMushroom)
	}
	tag := mobFoodTag(kind)
	return tag != "" && registry.ItemInTag(tag, stack.ItemID)
}

// nautilusAcceptsFood 对应 1.21.11 AbstractNautilus.isFood：已驯服或幼年
// 个体接受完整 minecraft:nautilus_food；未驯服成年人只接受
// minecraft:nautilus_taming_items（pufferfish / pufferfish_bucket）。
func nautilusAcceptsFood(m *mob, stack item.Stack) bool {
	if m == nil || stack.IsEmpty() {
		return false
	}
	tag := mobTameFoodTag(mobNautilus)
	if m.Tamed || m.Baby {
		tag = mobFoodTag(mobNautilus)
	}
	return tag != "" && registry.ItemInTag(tag, stack.ItemID)
}

// pendingZombieVillagerCure 是倒计时到期的僵尸村民治愈结果。
// 治愈在 tickMobs 的实体锁外结算（addMob 需要再次加 entityMu），
// 因此这里只携带原位置与要沿用到村民上的年龄/交易状态。
type pendingZombieVillagerCure struct {
	dim world.Dimension
	x   float64
	y   float64
	z   float64
	// baby 是僵尸村民的幼年标记；治愈后的村民沿用该年龄状态。
	baby bool
	// trades/tradeXP/tradeLevel 是僵尸村民身上的村民交易状态。
	trades     []merchantOffer
	tradeXP    int32
	tradeLevel int32
	// starterKey/starterName 是开始治愈的玩家，治愈完成时写入正面 gossip。
	starterKey  string
	starterName string
	// gossips 沿用僵尸村民已有的 gossip 容器（原版 ZombieVillager 字段）。
	gossips gossipContainer
}

// tryCureZombieVillager 处理对带虚弱效果的僵尸村民使用金苹果，开始治愈
// 倒计时。
//
// 对照 1.21.11 的 ZombieVillager.mobInteract：手持普通金苹果（附魔金苹果是
// 另一个物品）且目标带有虚弱效果、尚未在治愈中时，把转化倒计时设为
// nextInt(2400) + 3600 tick（180–300 秒）、播放 entity.zombie_villager.cure
// 并消耗一个金苹果。虚弱效果需要由玩家先用虚弱药水/药箭施加，此处不负责。
// 返回 true 表示本次交互已被消费。
func (s *Server) tryCureZombieVillager(player *session, details protocol.InteractDetails) bool {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	handSlot := player.selectedHotbarSlot()
	if details.Hand == 1 {
		handSlot = item.SlotOffhand
	}
	ids := mobInteractIDs()
	if !isItemID(player.inventory.Get(handSlot), ids.goldenApple) {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	m := s.mobs[details.TargetID]
	if m == nil || m.Dead || m.Dim != player.dimensionID() || m.Kind != mobZombieVillager ||
		m.CureTicks > 0 || !m.Effects[registry.MobEffectWeakness].active ||
		r1201OutOfMobInteractRange(px, py, pz, m.X, m.Y, m.Z, playerEntityInteractionRange(player), 4) {
		s.entityMu.Unlock()
		return false
	}
	m.CureTicks = mobZombieVillagerCureMinTicks + s.nextInt(mobZombieVillagerCureSpanTicks)
	m.CureStarterKey = playerGossipKey(player)
	m.CureStarterName = player.name
	id, dim, x, z := m.ID, m.Dim, m.X, m.Z
	s.entityMu.Unlock()

	// 原版 ItemStack.consume：生存模式消耗一个金苹果，创造模式不消耗。
	if player.gameModeID() != uint8(config.GameModeCreative) {
		held := player.inventory.Get(handSlot)
		if isItemID(held, ids.goldenApple) && held.Count > 0 {
			held.Count--
			if held.Count <= 0 {
				held = item.Empty()
			}
			player.inventory.Set(handSlot, held)
			player.syncInventorySlot(handSlot)
		}
	}
	// 治愈开始播放 entity.zombie_villager.cure（原版由实体事件 16 在客户端
	// 播放）：音量 1–2、音高 0.3–1.0，与客户端取随机范围的近似一致。
	if ids.zvCureOK {
		volume := 1 + float32(s.nextRandom()%1000)/1000
		pitch := 0.3 + float32(s.nextRandom()%1000)/1000*0.7
		s.broadcastToNearby(dim, protocol.EncodeEntitySoundEffect(
			ids.zvCureSound, protocol.SoundCategoryHostile, id, volume, pitch, 0), x, z, s.playerSnapshot())
	}
	return true
}

// finishZombieVillagerCure 把治愈到期的僵尸村民替换成村民。
//
// 原版 ZombieVillager.finishConversion 通过 convertTo 新建一只村民实体（新的
// 实体 ID，因此客户端先收到旧实体移除、再收到村民的 Add Entity）并保留
// VillagerData 里的职业、交易与经验。gmcs 没有独立的 VillagerData/职业字段，
// 职业在服务器侧等价为交易报价、交易经验与交易等级，因此这里搬运这三项；
// 报价为空时仍由 tryOpenMerchant 按村民报价表懒生成。
func (s *Server) finishZombieVillagerCure(cure pendingZombieVillagerCure) {
	villager := s.addMob(cure.dim, mobVillager, cure.x, cure.y, cure.z)
	if villager == nil {
		return
	}
	s.entityMu.Lock()
	villager.TradeOffers = cure.trades
	villager.TradeXP = cure.tradeXP
	villager.TradeLevel = cure.tradeLevel
	villager.Gossips.putAll(&cure.gossips)
	if cure.starterKey != "" {
		s.recordVillagerCureGossipLocked(villager, cure.starterKey, cure.starterName)
	}
	// addMob 有 5% 的随机幼年判定，这里按僵尸村民的年龄状态覆盖。
	becameBaby := cure.baby && !villager.Baby
	if becameBaby {
		villager.Baby = true
		villager.AgeTicks = mobBabyGrowTicks
	}
	id, dim, x, z := villager.ID, villager.Dim, villager.X, villager.Z
	s.entityMu.Unlock()
	if becameBaby {
		s.broadcastToNearby(dim, protocol.EncodeEntityMetadataBool(
			id, protocol.EntityMetadataAgeableBabyIndex, true), x, z, s.playerSnapshot())
	}
	ids := mobInteractIDs()
	if ids.zvConvertedOK {
		s.broadcastToNearby(dim, protocol.EncodeEntitySoundEffect(
			ids.zvConvertedSound, protocol.SoundCategoryHostile, id, 1, 1, 0), x, z, s.playerSnapshot())
	}
}

// isItem 报告堆栈是否为指定物品。
func isItem(stack item.Stack, name string) bool {
	if stack.IsEmpty() {
		return false
	}
	id, ok := registry.ItemIDs[name]
	return ok && stack.ItemID == id
}

// syncInventorySlot 在玩家物品栏窗口（窗口 0）打开时同步单个槽位。
// 其他窗口打开时客户端本就看不到快捷栏；关闭窗口时会收到完整物品栏内容。
func (s *session) syncInventorySlot(slot int) {
	if s.windowID != protocol.PlayerInventoryWindowID {
		return
	}
	s.tryWrite(protocol.EncodeSetContainerSlot(
		protocol.PlayerInventoryWindowID, s.windowState, int16(slot),
		s.inventory.Get(slot).AppendSlot(nil)))
}

// tryMountParrot 把主人右键的已驯服鹦鹉放到肩上。成功时鹦鹉实体从世界
// 移除，玩家收到/广播 Player.DATA_SHOULDER_PARROT_LEFT/RIGHT 元数据。
//
// 1.21.11 证据：ShoulderRidingEntity.setEntityOnShoulder 保存鹦鹉 NBT 后
// 调用 ServerPlayer.setEntityOnShoulder：左肩优先、右肩其次；玩家在乘坐
// 载具、离地、水中或细雪中时拒绝。原版该路径由 LandOnOwnersShoulderGoal
// 在鹦鹉贴到主人身上时自动调用，右键本身只切换坐下；本函数把同一套
// 服务端肩乘状态接到空手右键上（gmcs 扩展，原版无此右键路径）。
func (s *Server) tryMountParrot(player *session, details protocol.InteractDetails) bool {
	if player.sneaking || player.mountedVehicle.Load() != 0 || player.airborne.Load() {
		return false
	}
	handSlot := player.selectedHotbarSlot()
	if details.Hand == 1 {
		handSlot = item.SlotOffhand
	}
	if !player.inventory.Get(handSlot).IsEmpty() {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	if playerInWaterOrPowderSnow(player) {
		return false
	}
	s.entityMu.Lock()
	m := s.mobs[details.TargetID]
	if m == nil || m.Dead || m.Kind != mobParrot || !m.Tamed || m.Owner != player.name ||
		m.Dim != player.dimensionID() || m.Passenger != nil || m.LeashHolder != ([16]byte{}) ||
		r1201OutOfMobInteractRange(px, py, pz, m.X, m.Y, m.Z, playerEntityInteractionRange(player), 4) {
		s.entityMu.Unlock()
		return false
	}
	snapshot := shoulderParrotSnapshot{
		uuid:              m.UUID,
		health:            m.Health,
		yaw:               m.Yaw,
		pitch:             m.Pitch,
		sitting:           m.Sitting,
		customName:        m.CustomName,
		customNameVisible: m.CustomNameVisible,
		equipment:         m.Equipment,
	}
	if !storeShoulderParrot(player, snapshot) {
		s.entityMu.Unlock()
		return false
	}
	id, dim, x, z := m.ID, m.Dim, m.X, m.Z
	delete(s.mobs, id)
	s.entityMu.Unlock()

	// 已下发的鹦鹉实体必须从所有观察者处移除；肩乘状态改用玩家元数据同步。
	s.untrackEntityEverywhere(id)
	remove := protocol.EncodeRemoveEntities([]int32{id})
	player.tryWrite(remove)
	s.writeToNearbyPlayers(remove, dim, x, z, player)
	s.broadcastShoulderParrots(player)
	return true
}

// tryToggleTamedSitting 处理已驯服宠物空手右键坐下/站起，并同步 TamableAnimal
// flags（bit0=sitting，bit2=tamed）。
func (s *Server) tryToggleTamedSitting(player *session, details protocol.InteractDetails) bool {
	handSlot := player.selectedHotbarSlot()
	if details.Hand == 1 {
		handSlot = item.SlotOffhand
	}
	if !player.inventory.Get(handSlot).IsEmpty() {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	m := s.mobs[details.TargetID]
	if m == nil || m.Dead || m.Dim != player.dimensionID() || !m.Tamed || !isTamableMob(m.Kind) ||
		m.Kind == mobZombieNautilus ||
		r1201OutOfMobInteractRange(px, py, pz, m.X, m.Y, m.Z, playerEntityInteractionRange(player), 4) {
		return false
	}
	m.Sitting = !m.Sitting
	flags := int32(4)
	if m.Sitting {
		flags |= 1
	}
	player.tryWrite(protocol.EncodeEntityMetadataByte(m.ID, protocol.EntityMetadataTamableFlagsIndex, byte(flags)))
	return true
}

// tryShearWolfArmor 处理主人手持剪刀右键取下狼铠。
//
// 对照 1.21.11 的 Entity.attemptToShearEquipment（由 Entity.interact 在
// mobInteract 之前调用）：手持剪刀、未潜行、玩家拥有该狼且 body 槽为狼铠时，
// 剪刀消耗 1 点耐久，铠甲被取下并掉落在狼所在位置（spawnAtLocation），
// 同时播放 item.shears.snip（Equippable 组件的默认剪取音效）。带绑定诅咒的
// 铠甲仅创造模式玩家可取下。
func (s *Server) tryShearWolfArmor(player *session, details protocol.InteractDetails) bool {
	if player.sneaking {
		return false
	}
	handSlot := player.selectedHotbarSlot()
	if details.Hand == 1 {
		handSlot = item.SlotOffhand
	}
	ids := mobInteractIDs()
	if !isItemID(player.inventory.Get(handSlot), ids.shears) {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	m := s.mobs[details.TargetID]
	if m == nil || m.Dead || m.Dim != player.dimensionID() || m.Kind != mobWolf ||
		!m.Tamed || m.Owner != player.name ||
		!isItemID(m.Equipment[protocol.EquipmentBody], ids.wolfArmor) ||
		r1201OutOfMobInteractRange(px, py, pz, m.X, m.Y, m.Z, playerEntityInteractionRange(player), 4) {
		s.entityMu.Unlock()
		return false
	}
	armor := m.Equipment[protocol.EquipmentBody]
	creative := player.gameModeID() == uint8(config.GameModeCreative)
	// 原版：带绑定诅咒的装备不能被生存模式玩家剪下。
	if !creative && enchantLevel(armor, enchants().bindingCurse) > 0 {
		s.entityMu.Unlock()
		return false
	}
	m.Equipment[protocol.EquipmentBody] = item.Empty()
	id, dim, x, y, z := m.ID, m.Dim, m.X, m.Y, m.Z
	packet := encodeEquipmentPacket(id, &m.Equipment)
	s.entityMu.Unlock()

	// 剪刀消耗 1 点耐久（原版 shears.hurtAndBreak(1, player, hand)）。
	if !creative {
		player.damageInventoryItem(handSlot, 1)
	}
	// 取下的铠甲掉落在狼脚下（原版 spawnAtLocation）。
	s.spawnItem(dim, armor, x, y+0.5, z, 0, 0.1, 0, itemPickupDelayPlayer)
	if ids.shearsSnipOK {
		s.broadcastToNearby(dim, protocol.EncodeEntitySoundEffect(
			ids.shearsSnipSound, protocol.SoundCategoryNeutral, id, 1, 1, 0), x, z, s.playerSnapshot())
	}
	s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	return true
}

// tryShearMobSaddle 处理手持剪刀右键取下鹦鹉螺/僵尸鹦鹉螺的鞍
// （1.21.11 AbstractNautilus：未潜行、无乘客且已上鞍时取下鞍并清除 16 格游荡中心）。
func (s *Server) tryShearMobSaddle(player *session, details protocol.InteractDetails) bool {
	if player.sneaking {
		return false
	}
	handSlot := player.selectedHotbarSlot()
	if details.Hand == 1 {
		handSlot = item.SlotOffhand
	}
	ids := mobInteractIDs()
	if !isItemID(player.inventory.Get(handSlot), ids.shears) {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	m := s.mobs[details.TargetID]
	if m == nil || m.Dead || m.Dim != player.dimensionID() ||
		(m.Kind != mobNautilus && m.Kind != mobZombieNautilus) ||
		!m.Saddle || m.Passenger != nil || len(m.MobPassengers) > 0 ||
		r1201OutOfMobInteractRange(px, py, pz, m.X, m.Y, m.Z, playerEntityInteractionRange(player), 4) {
		s.entityMu.Unlock()
		return false
	}
	m.Saddle = false
	m.SaddleHomeSet = false
	id, dim, x, y, z := m.ID, m.Dim, m.X, m.Y, m.Z
	packet := protocol.EncodeSetEquipment(id, []protocol.EquipmentSlotEntry{{Slot: nautilusSaddleEquipmentSlot, Data: item.Empty().AppendSlot(nil)}})
	s.entityMu.Unlock()

	creative := player.gameModeID() == uint8(config.GameModeCreative)
	if !creative {
		player.damageInventoryItem(handSlot, 1)
	}
	if ids.saddle != 0 {
		s.spawnItem(dim, item.Stack{ItemID: ids.saddle, Count: 1}, x, y+0.5, z, 0, 0.1, 0, itemPickupDelayPlayer)
	}
	if ids.shearsSnipOK {
		s.broadcastToNearby(dim, protocol.EncodeEntitySoundEffect(
			ids.shearsSnipSound, protocol.SoundCategoryNeutral, id, 1, 1, 0), x, z, s.playerSnapshot())
	}
	if packet != nil {
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	}
	return true
}

// tryTransferLeashToMob 处理 1.21.6–1.21.11 潜行右键生物转移拴绳：
// 将玩家当前牵引且在 10 格内的所有生物转移绑定到目标生物（目标被生物骑乘时禁止）。
func (s *Server) tryTransferLeashToMob(player *session, details protocol.InteractDetails) bool {
	if !player.sneaking && !details.Sneaking {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	now := s.worldAge.Load()
	s.entityMu.Lock()
	target := s.mobs[details.TargetID]
	if target == nil || target.Dead || target.Dim != player.dimensionID() ||
		len(target.MobPassengers) > 0 ||
		r1201OutOfMobInteractRange(px, py, pz, target.X, target.Y, target.Z, playerEntityInteractionRange(player), 4) {
		s.entityMu.Unlock()
		return false
	}
	var linksBuf [8]pendingPacket
	links := linksBuf[:0]
	for _, other := range s.mobs {
		if other == nil || other == target || other.Dead || other.Dim != target.Dim {
			continue
		}
		if other.LeashHolder != player.uuid {
			continue
		}
		dx, dz := other.X-target.X, other.Z-target.Z
		if math.Abs(dx) > 10 || math.Abs(dz) > 10 || dx*dx+dz*dz > 100 {
			continue
		}
		other.LeashHolder = target.UUID
		other.LeashHolderID = target.ID
		other.LeashAttachTick = now
		links = append(links, pendingPacket{
			dim:    other.Dim,
			packet: protocol.EncodeSetEntityLink(other.ID, target.ID),
			x:      other.X,
			z:      other.Z,
		})
	}
	s.entityMu.Unlock()
	if len(links) == 0 {
		return false
	}
	snapshot := s.playerSnapshot()
	for _, link := range links {
		s.broadcastToNearby(link.dim, link.packet, link.x, link.z, snapshot)
	}
	return true
}
