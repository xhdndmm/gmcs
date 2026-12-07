//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 玩家远程武器与盾牌：
//
//   - 弓：Use Item 开始蓄力（主手/副手均可），释放使用键时按蓄力比例
//     （0..1，1 秒满蓄力）发射箭矢；最低蓄力 0.1 才发射。箭速 = 蓄力×3 格/tick，
//     伤害 = ceil(箭速 × (2 + 0.5×力量等级))；力量/冲击/火矢/无限附魔生效，
//     无限仍需至少 1 支箭；创造模式不消耗箭与耐久；每次发射损耗 1 点弓耐久
//     （不灭附魔可免除）。箭矢命中生物/玩家并结算伤害、击退与火焰。
//   - 盾牌：Use Item 开始格挡，释放取消；受到来自正面、且不属于
//     minecraft:bypasses_shield 标签的伤害时完全格挡，并按 1+floor(伤害)
//     损耗盾牌耐久（不灭附魔可免除）；盾牌损坏时取消格挡。
//
// 已知限制（docs/TODO.md）：三叉戟激流已实现直接弹射，但未生成原版
// 激流粒子/拖尾；盾牌方向只按水平视线判定。

const (
	// bowFullCharge 是满蓄力时长（原版 20 tick = 1 秒）。
	bowFullCharge = time.Second
	// bowMinPower 是最低可发射蓄力（原版 getPowerForTime < 0.1 不发射）。
	bowMinPower = 0.1
	// bowArrowSpeed 是满蓄力箭速（格/tick）。
	bowArrowSpeed = 3.0
	// bowBaseDamage 是箭矢基础伤害系数（伤害 = 箭速 × (2 + 0.5×力量等级)）。
	bowBaseDamage = 2.0
	// crossbowChargeTime 是弩完成蓄力的时长（原版 1.25 秒）。
	crossbowChargeTime = 1250 * time.Millisecond
	crossbowArrowSpeed = 3.15
	crossbowDamage     = 6.0
	tridentChargeTime  = time.Second
	tridentThrowSpeed  = 2.5
	tridentThrowDamage = 8.0
	// shieldBlockFireTicks 是火矢命中后的着火时长（5 秒）。
	arrowFlameTicks = 5 * 20
)

// releaseUseItem 处理释放使用键：弓发射箭矢，其余使用状态取消。
func (s *Server) releaseUseItem(player *session) {
	if player.bowCharging {
		s.firePlayerBow(player)
	}
	if player.crossbowCharging {
		s.firePlayerCrossbow(player)
	}
	if player.tridentCharging {
		s.firePlayerTrident(player)
	}
	player.cancelUseItem()
}

// findArrowSlot 返回物品栏中第一组箭的槽位（-1 表示没有）。
// 顺序为快捷栏/主背包，最后副手。
func findArrowSlot(player *session) int {
	for slot := item.SlotHotbarStart; slot <= item.SlotMainEnd; slot++ {
		stack := player.inventory.Get(slot)
		if stack.IsEmpty() {
			continue
		}
		if name, ok := registry.ItemName(stack.ItemID); ok &&
			(name == "minecraft:arrow" || name == "minecraft:tipped_arrow" || name == "minecraft:spectral_arrow") {
			return slot
		}
	}
	stack := player.inventory.Get(item.SlotOffhand)
	if !stack.IsEmpty() {
		if name, ok := registry.ItemName(stack.ItemID); ok &&
			(name == "minecraft:arrow" || name == "minecraft:tipped_arrow" || name == "minecraft:spectral_arrow") {
			return item.SlotOffhand
		}
	}
	return -1
}

// consumeArrow 从指定槽位消耗 1 支箭并同步客户端。
func consumeArrow(player *session, slot int) {
	stack := player.inventory.Get(slot)
	if stack.IsEmpty() {
		return
	}
	stack.Count--
	if stack.Count <= 0 {
		stack = item.Empty()
	}
	player.inventory.Set(slot, stack)
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(nil)))
}

// firePlayerBow 在释放使用键时按蓄力发射一支玩家箭矢。
// 仅由会话读循环调用（直接访问物品栏与使用状态）。
func (s *Server) firePlayerBow(player *session) {
	if !s.arrowsEnabled {
		return
	}
	slot := player.bowSlot
	bow := player.inventory.Get(slot)
	if bow.IsEmpty() || bow.ItemID != player.bowItemID {
		return
	}
	if name, ok := registry.ItemName(bow.ItemID); !ok || name != "minecraft:bow" {
		return
	}
	elapsed := time.Since(player.bowStart)
	power := float32(elapsed) / float32(bowFullCharge)
	power = min(max(power, 0), 1)
	if power < bowMinPower {
		return
	}

	creative := player.gameModeID() == uint8(config.GameModeCreative)
	ids := enchants()
	infinity := enchantLevel(bow, ids.infinity) > 0
	arrowSlot := findArrowSlot(player)
	if !creative && arrowSlot < 0 {
		return // 没有箭（无限附魔同样需要至少 1 支箭）
	}
	potionID := int32(0)
	spectral := false
	arrowItemID := int32(0)
	if arrowSlot >= 0 {
		arrowStack := player.inventory.Get(arrowSlot)
		potionID = arrowStack.PotionID
		arrowItemID = arrowStack.ItemID
		if name, _ := registry.ItemName(arrowItemID); name == "minecraft:spectral_arrow" {
			spectral = true
		}
	}
	if !creative && !infinity {
		consumeArrow(player, arrowSlot)
	}

	x, y, z, yaw, pitch := player.playerPosition()
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
	dirY := -math.Sin(pitchRad)
	dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
	speed := float64(power) * bowArrowSpeed

	damage := float32(math.Ceil(speed * (bowBaseDamage + 0.5*float64(enchantLevel(bow, ids.power)))))
	// 原版箭矢暴击：射手处于下落状态时伤害 ×1.5（服务器端用 airborne 近似）。
	if player.airborne.Load() {
		damage *= 1.5
	}
	var arrow *arrowEntity
	if spectral && s.spectralArrowTypeID != 0 {
		arrow = s.spawnProjectile(player.dimensionID(), x, y+player.eyeHeight()-0.1, z,
			dirX*speed, dirY*speed, dirZ*speed, damage, player.entityID,
			enchantLevel(bow, ids.punch), enchantLevel(bow, ids.flame) > 0, potionID,
			s.spectralArrowTypeID, arrowItemID, "an arrow")
	} else {
		arrow = s.spawnArrow(player.dimensionID(), x, y+player.eyeHeight()-0.1, z,
			dirX*speed, dirY*speed, dirZ*speed, damage, player.entityID,
			enchantLevel(bow, ids.punch), enchantLevel(bow, ids.flame) > 0, potionID)
	}
	if arrow == nil {
		return
	}
	s.entityMu.Lock()
	arrow.OwnerName = player.name
	s.entityMu.Unlock()
	s.broadcastToNearby(player.dimensionID(),
		protocol.EncodeEntitySoundEffect(s.soundArrowShoot, protocol.SoundCategoryPlayer, player.entityID, 1, 1, 0),
		x, z, s.playerSnapshot())

	// 弓耐久：创造模式不损耗；不灭附魔按原版概率免除。
	if !creative && !unbreakingSavesDurability(s, bow, false) {
		player.damageInventoryItem(slot, 1)
	}
}

// firePlayerTrident 在蓄力完成时投掷三叉戟。
// 原版三叉戟还有忠诚/引雷/穿刺等附魔，当前实现基础投掷与拾取。
func (s *Server) firePlayerTrident(player *session) {
	if !s.arrowsEnabled || s.tridentTypeID == 0 {
		return
	}
	slot := player.tridentSlot
	trident := player.inventory.Get(slot)
	if trident.IsEmpty() || trident.ItemID != player.tridentItemID {
		return
	}
	if name, ok := registry.ItemName(trident.ItemID); !ok || name != "minecraft:trident" {
		return
	}
	if time.Since(player.tridentStart) < tridentChargeTime {
		return
	}
	// 激流：水中或雨中释放时直接把玩家沿视线方向弹射，不生成三叉戟实体。
	if riptide := enchantLevel(trident, enchants().riptide); riptide > 0 {
		x, y, z, yaw, pitch := player.playerPosition()
		w := s.worldFor(player.dimensionID())
		wet := feetInWater(w, x, y, z) || s.entityInRain(player.dimensionID(), x, y, z, y+1.8)
		if wet {
			yawRad := float64(yaw) * math.Pi / 180
			pitchRad := float64(pitch) * math.Pi / 180
			dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
			dirY := -math.Sin(pitchRad)
			dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
			speed := 1.2 + 0.45*float64(riptide)
			player.tryWrite(protocol.EncodeEntityVelocity(player.entityID,
				dirX*speed, dirY*speed, dirZ*speed))
			if id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:item.trident.riptide"); ok {
				s.writeToNearbyPlayers(protocol.EncodeSoundEffect(id, protocol.SoundCategoryPlayer,
					x, y, z, 1, 1, 0), player.dimensionID(), x, z, nil)
			}
			if player.gameModeID() != uint8(config.GameModeCreative) {
				player.damageInventoryItem(slot, 1)
			}
			return
		}
	}
	x, y, z, yaw, pitch := player.playerPosition()
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
	dirY := -math.Sin(pitchRad)
	dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
	projectile := s.spawnProjectile(player.dimensionID(), x, y+player.eyeHeight()-0.1, z,
		dirX*tridentThrowSpeed, dirY*tridentThrowSpeed, dirZ*tridentThrowSpeed,
		tridentThrowDamage, player.entityID, 0, false, 0,
		s.tridentTypeID, tridentItemID(), "a trident")
	if projectile == nil {
		return
	}
	loyalty := enchantLevel(trident, enchants().loyalty)
	impaling := enchantLevel(trident, enchants().impaling)
	channeling := enchantLevel(trident, enchants().channeling) > 0
	s.entityMu.Lock()
	projectile.Loyalty = loyalty
	projectile.Impaling = impaling
	projectile.Channeling = channeling
	projectile.ItemStack = trident
	if loyalty > 0 {
		projectile.NoDrop = true
	}
	s.entityMu.Unlock()
	s.consumeItemAt(player, slot)
	s.broadcastToNearby(player.dimensionID(),
		protocol.EncodeEntitySoundEffect(s.soundArrowShoot, protocol.SoundCategoryPlayer, player.entityID, 1, 1, 0),
		x, z, s.playerSnapshot())
}

// firePlayerCrossbow 在释放使用键时完成弩的发射。
// 与原版近似：需蓄力满 1.25 秒（快速装填降低时长），消耗 1 支箭；
// 多重射击发射 3 支扇形箭；穿透按等级增加可命中实体数。
func (s *Server) firePlayerCrossbow(player *session) {
	if !s.arrowsEnabled {
		return
	}
	slot := player.crossbowSlot
	crossbow := player.inventory.Get(slot)
	if crossbow.IsEmpty() || crossbow.ItemID != player.crossbowItemID {
		return
	}
	if name, ok := registry.ItemName(crossbow.ItemID); !ok || name != "minecraft:crossbow" {
		return
	}
	chargeTime := crossbowChargeTime
	if level := enchantLevel(crossbow, enchants().quickCharge); level > 0 {
		chargeTime = time.Duration(float64(chargeTime) / (1 + 0.25*float64(level)))
	}
	if time.Since(player.crossbowStart) < chargeTime {
		return
	}

	creative := player.gameModeID() == uint8(config.GameModeCreative)
	arrowSlot := findArrowSlot(player)
	if !creative && arrowSlot < 0 {
		return
	}
	potionID := int32(0)
	if arrowSlot >= 0 {
		potionID = player.inventory.Get(arrowSlot).PotionID
	}
	if !creative {
		consumeArrow(player, arrowSlot)
	}

	x, y, z, yaw, pitch := player.playerPosition()
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	dirY := -math.Sin(pitchRad)
	count := 1
	if enchantLevel(crossbow, enchants().multishot) > 0 {
		count = 3
	}
	for i := 0; i < count; i++ {
		angle := yawRad
		if count == 3 {
			angle += (float64(i) - 1) * (10 * math.Pi / 180)
		}
		dirX := -math.Cos(pitchRad) * math.Sin(angle)
		dirZ := math.Cos(pitchRad) * math.Cos(angle)
		arrow := s.spawnArrow(player.dimensionID(), x, y+player.eyeHeight()-0.1, z,
			dirX*crossbowArrowSpeed, dirY*crossbowArrowSpeed, dirZ*crossbowArrowSpeed,
			crossbowDamage, player.entityID, 0, false, potionID)
		if arrow != nil {
			s.entityMu.Lock()
			arrow.OwnerName = player.name
			if piercing := enchantLevel(crossbow, enchants().piercing); piercing > 0 {
				arrow.Piercing = piercing + 1
			}
			s.entityMu.Unlock()
		}
	}
	s.broadcastToNearby(player.dimensionID(),
		protocol.EncodeEntitySoundEffect(s.soundArrowShoot, protocol.SoundCategoryPlayer, player.entityID, 1, 1, 0),
		x, z, s.playerSnapshot())
	if !creative && !unbreakingSavesDurability(s, crossbow, false) {
		player.damageInventoryItem(slot, 1)
	}
}

// isAxeItemName 报告物品名是否为斧头。
func isAxeItemName(name string) bool {
	switch name {
	case "minecraft:wooden_axe", "minecraft:stone_axe", "minecraft:copper_axe",
		"minecraft:iron_axe", "minecraft:golden_axe", "minecraft:diamond_axe",
		"minecraft:netherite_axe":
		return true
	}
	return false
}

// disableShield 由斧头命中盾牌时调用：5 秒内不能格挡。
func (s *session) disableShield() {
	s.blocking.Store(false)
	s.shieldDisabledUntil.Store(time.Now().Add(5 * time.Second).UnixNano())
	s.tryWrite(protocol.EncodeSetCooldown("minecraft:shield", 100))
}

// tryBlockDamage 在玩家格挡且伤害来自正面时完全格挡本次伤害，
// 损耗盾牌耐久并播放格挡音效。返回是否已格挡。
// 可在 Tick 或读循环调用（只读写物品栏与会话使用状态）。
// isSwordItemName 报告物品名是否为剑。
func isSwordItemName(name string) bool {
	switch name {
	case "minecraft:wooden_sword", "minecraft:stone_sword", "minecraft:copper_sword",
		"minecraft:iron_sword", "minecraft:golden_sword", "minecraft:diamond_sword",
		"minecraft:netherite_sword":
		return true
	}
	return false
}

// canBlockDamage 报告当前是否能用盾牌格挡这次伤害，但不消耗耐久；
// tryBlockDamage 与爆炸击退减免共用。
func (s *session) canBlockDamage(amount float32, damageTypeID int32, sourcePosition *[3]float64) bool {
	if amount <= 0 || !s.blocking.Load() || s.isDead() || sourcePosition == nil {
		return false
	}
	if time.Now().UnixNano() < s.shieldDisabledUntil.Load() {
		return false // 被斧头禁用期间无法格挡
	}
	switch s.gameModeID() {
	case uint8(config.GameModeCreative), uint8(config.GameModeSpectator):
		return false // 创造/旁观免伤，不消耗盾牌
	}
	stack := s.inventory.Get(int(s.blockSlot.Load()))
	if stack.IsEmpty() || stack.ItemID != s.blockItemID.Load() {
		return false
	}
	if name, ok := registry.ItemName(stack.ItemID); !ok || name != "minecraft:shield" {
		return false
	}
	if registry.DamageTypeInTag("minecraft:bypasses_shield", damageTypeID) {
		return false
	}
	// 方向：伤害来源必须位于玩家视线前方（水平方向点积 > 0）。
	px, _, pz, yaw, _ := s.playerPosition()
	yawRad := float64(yaw) * math.Pi / 180
	lookX := -math.Sin(yawRad)
	lookZ := math.Cos(yawRad)
	dx := sourcePosition[0] - px
	dz := sourcePosition[2] - pz
	return dx*lookX+dz*lookZ > 0
}

// tryBlockDamage 在玩家格挡且伤害来自正面时完全格挡本次伤害，
// 损耗盾牌耐久并播放格挡音效。返回是否已格挡。
func (s *session) tryBlockDamage(server *Server, amount float32, damageTypeID int32, sourcePosition *[3]float64) bool {
	if !s.canBlockDamage(amount, damageTypeID, sourcePosition) {
		return false
	}
	slot := int(s.blockSlot.Load())
	stack := s.inventory.Get(slot)

	// 盾牌耐久：原版 1 + floor(伤害)。
	damage := int32(1 + math.Floor(float64(amount)))
	if !unbreakingSavesDurability(server, stack, false) {
		s.damageInventoryItem(slot, damage)
	}
	if s.inventory.Get(slot).IsEmpty() {
		s.blocking.Store(false) // 盾牌损坏
	}
	if server.soundShieldBlock != 0 {
		x, y, z, _, _ := s.playerPosition()
		server.broadcastToNearby(s.dimensionID(),
			protocol.EncodeSoundEffect(server.soundShieldBlock, protocol.SoundCategoryPlayer,
				x, y+s.eyeHeight(), z, 1, 1, 0),
			x, z, server.playerSnapshot())
	}
	return true
}
