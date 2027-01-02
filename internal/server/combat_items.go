//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"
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
//   - 盾牌：Use Item 开始格挡，释放取消；受到来自视线 90° 锥形内（水平与
//     垂直夹角都小于 90°，即背后/头顶/脚下不算）、且不属于
//     minecraft:bypasses_shield 标签的伤害时完全格挡，并按 1+floor(伤害)
//     损耗盾牌耐久（不灭附魔可免除）；盾牌损坏时取消格挡。
//   - 激流：水中/雨中释放时沿视线弹射并结算路径碰撞，同时生成近似的
//     splash 粒子簇与拖尾（见 broadcastRiptideSplashParticles）。
//
// 已知近似：穿透（pierce_level > 0）箭矢无视盾牌由 arrows.go 的
// applyArrowPlayerHit 处理（盾牌判定只按来源坐标，穿透箭改用 nil 来源
// 表示不可格挡）；具体见 canBlockDamage 的说明。

const (
	// bowFullCharge 是满蓄力时长（原版 20 tick = 1 秒）。
	bowFullCharge = time.Second
	// bowMinPower 是最低可发射蓄力（原版 getPowerForTime < 0.1 不发射）。
	bowMinPower = 0.1
	// bowArrowSpeed 是满蓄力箭速（格/tick）。
	bowArrowSpeed = 3.0
	// bowBaseDamage 是箭矢基础伤害系数（伤害 = 箭速 × (2 + 0.5×力量等级)）。
	bowBaseDamage = 2.0
	// crossbowBaseChargeSeconds 是弩的基础蓄力秒数（原版 1.25 秒）。
	crossbowBaseChargeSeconds = 1.25
	crossbowArrowSpeed        = 3.15
	crossbowDamage            = 6.0
	// tridentChargeTicks 是投掷三叉戟的最低蓄力 tick 数（原版 TridentItem
	// releaseUsing 在 useDuration - remainingUseDuration < 10 时直接返回）。
	tridentChargeTicks = 10
	tridentChargeTime  = tridentChargeTicks * time.Second / 20
	tridentThrowSpeed  = 2.5
	tridentThrowDamage = 8.0
	// shieldBlockFireTicks 是火矢命中后的着火时长（5 秒）。
	arrowFlameTicks = 5 * 20
	// crossbowQuickChargeStep 是快速装填每级减少的蓄力秒数。1.21.11 的
	// quick_charge.json 把 crossbow_charge_time 以 add 方式每级 -0.25。
	crossbowQuickChargeStep = 0.25
)

// crossbowChargeDuration 返回弩的蓄力时长。原版 CrossbowItem.getChargeDuration =
// floor(modifyCrossbowChargeTime(1.25) × 20) tick；快速装填按线性减 0.25 秒/级，
// 因此 I/II/III 分别是 20/15/10 tick（1.0/0.75/0.5 秒），不是按比例缩放。
func crossbowChargeDuration(level int32) time.Duration {
	seconds := crossbowBaseChargeSeconds - crossbowQuickChargeStep*float64(level)
	if seconds < 0 {
		seconds = 0
	}
	return time.Duration(seconds * float64(time.Second))
}

// releaseUseItem 处理释放使用键：弓发射箭矢，其余使用状态取消。
func (s *Server) releaseUseItem(player *session) {
	if s == nil || player == nil {
		return
	}
	if player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		player.cancelUseItem()
		return
	}
	if player.bowCharging {
		s.firePlayerBow(player)
	}
	if player.crossbowCharging {
		s.loadPlayerCrossbow(player)
	}
	if player.tridentCharging {
		s.firePlayerTrident(player)
	}
	if player.spearCharging {
		s.firePlayerSpear(player)
	}
	player.cancelUseItem()
}

type r1508CombatIDCache struct {
	bow               int32
	crossbow          int32
	trident           int32
	shield            int32
	mace              int32
	arrow             int32
	tippedArrow       int32
	spectralArrow     int32
	fireworkRocket    int32
	splashParticle    int32
	splashOK          bool
	windBurstSound    int32
	windBurstSoundOK  bool
	gustLargeParticle int32
	gustLargeOK       bool
	gustSmallParticle int32
	gustSmallOK       bool
	explosionParticle int32
	explosionOK       bool
	explosionEmitPart int32
	explosionEmitOK   bool
	maceSmashSound    int32
	maceSmashSoundOK  bool
	maceSmashHeavySnd int32
	maceSmashHeavyOK  bool
}

var r1508CombatIDs = sync.OnceValue(func() r1508CombatIDCache {
	var c r1508CombatIDCache
	c.bow = registry.ItemIDs["minecraft:bow"]
	c.crossbow = registry.ItemIDs["minecraft:crossbow"]
	c.trident = registry.ItemIDs["minecraft:trident"]
	c.shield = registry.ItemIDs["minecraft:shield"]
	c.mace = registry.ItemIDs["minecraft:mace"]
	c.arrow = registry.ItemIDs["minecraft:arrow"]
	c.tippedArrow = registry.ItemIDs["minecraft:tipped_arrow"]
	c.spectralArrow = registry.ItemIDs["minecraft:spectral_arrow"]
	c.fireworkRocket = registry.ItemIDs["minecraft:firework_rocket"]
	c.splashParticle, c.splashOK = registry.StaticEntryID("minecraft:particle_type", "minecraft:splash")
	c.windBurstSound, c.windBurstSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.wind_charge.wind_burst")
	c.gustLargeParticle, c.gustLargeOK = registry.StaticEntryID("minecraft:particle_type", "minecraft:gust_emitter_large")
	c.gustSmallParticle, c.gustSmallOK = registry.StaticEntryID("minecraft:particle_type", "minecraft:gust_emitter_small")
	c.explosionParticle, c.explosionOK = registry.StaticEntryID("minecraft:particle_type", "minecraft:explosion")
	c.explosionEmitPart, c.explosionEmitOK = registry.StaticEntryID("minecraft:particle_type", "minecraft:explosion_emitter")
	c.maceSmashSound, c.maceSmashSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:item.mace.smash_ground")
	c.maceSmashHeavySnd, c.maceSmashHeavyOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:item.mace.smash_ground_heavy")
	return c
})

func r1508IsArrowID(id int32, c r1508CombatIDCache) bool {
	return id != 0 && (id == c.arrow || id == c.tippedArrow || id == c.spectralArrow)
}

// findArrowSlot 返回物品栏中第一组箭的槽位（-1 表示没有）。
// 顺序为快捷栏/主背包，最后副手。
func findArrowSlot(player *session) int {
	c := r1508CombatIDs()
	for slot := item.SlotHotbarStart; slot <= item.SlotMainEnd; slot++ {
		stack := player.inventory.Get(slot)
		if stack.IsEmpty() {
			continue
		}
		if r1508IsArrowID(stack.ItemID, c) {
			return slot
		}
	}
	stack := player.inventory.Get(item.SlotOffhand)
	if !stack.IsEmpty() && r1508IsArrowID(stack.ItemID, c) {
		return item.SlotOffhand
	}
	return -1
}

// findFireworkRocketSlot 返回物品栏中第一组烟花火箭的槽位（-1 表示没有）。
// 弩的 charged_projectiles 组件未建模；作为近似，无箭时直接使用栏内烟花。
func findFireworkRocketSlot(player *session) int {
	rocketID := r1508CombatIDs().fireworkRocket
	if rocketID == 0 {
		return -1
	}
	for slot := item.SlotHotbarStart; slot <= item.SlotMainEnd; slot++ {
		stack := player.inventory.Get(slot)
		if !stack.IsEmpty() && stack.ItemID == rocketID {
			return slot
		}
	}
	stack := player.inventory.Get(item.SlotOffhand)
	if !stack.IsEmpty() && stack.ItemID == rocketID {
		return item.SlotOffhand
	}
	return -1
}

// consumeArrow 从指定槽位消耗 1 支箭并同步客户端。
func consumeArrow(player *session, slot int) {
	_ = consumeArrowMatching(player, slot, 0)
}

// consumeArrowMatching 原子地校验并从指定槽位消耗 1 支指定物品 ID 的箭。
func consumeArrowMatching(player *session, slot int, expectedItemID int32) bool {
	if player == nil {
		return false
	}
	after, ok := player.inventory.ConsumeMatching(slot, expectedItemID, 1)
	if !ok {
		return false
	}
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), after.AppendSlot(nil)))
	return true
}

// firePlayerBow 在释放使用键时按蓄力发射一支玩家箭矢。
// 仅由会话读循环调用（直接访问物品栏与使用状态）。
func (s *Server) firePlayerBow(player *session) {
	if s == nil || player == nil || !s.arrowsEnabled || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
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
	x, y, z, _, _ := player.playerPosition()
	yaw, pitch := player.useDirection()
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) ||
		!isFiniteFloat32(yaw) || !isFiniteFloat32(pitch) {
		return
	}
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
	dirY := -math.Sin(pitchRad)
	dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
	speed := float64(power) * bowArrowSpeed

	powerLevel := min(max(enchantLevel(bow, ids.power), 0), 255)
	damage := float32(math.Ceil(speed * (bowBaseDamage + 0.5*float64(powerLevel))))
	if !isFiniteFloat32(damage) || damage < 0 {
		return
	}
	// 原版 BowItem.releaseUsing 只在蓄力比例 f == 1.0F 时把箭标记为暴击
	// （AbstractArrow.setCritArrow），与射手是否腾空无关；1.5 倍沿用 gmcs
	// 既有近似（原版暴击箭是在基础伤害上追加随机伤害）。
	if power == 1 {
		damage *= playerCritMultiplier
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
	if !creative && !infinity {
		consumeArrowMatching(player, arrowSlot, arrowItemID)
	}
	s.entityMu.Lock()
	arrow.OwnerName = player.name
	s.entityMu.Unlock()
	s.broadcastToNearby(player.dimensionID(),
		protocol.EncodeEntitySoundEffect(s.soundArrowShoot, protocol.SoundCategoryPlayer, player.entityID, 1, 1, 0),
		x, z, s.playerSnapshot())

	// 弓耐久：创造模式不损耗；不灭附魔按原版概率免除。
	if !creative && !unbreakingSavesDurability(s, bow, false) {
		player.damageInventoryItemMatching(slot, 1, func(st item.Stack) bool {
			return st.ItemID == bow.ItemID
		})
	}
}

// firePlayerTrident 在蓄力至少 tridentChargeTicks 后投掷三叉戟；
// 忠诚/引雷/穿刺与激流附魔在下方分别结算，命中后由 arrows.go 恢复物品。
func (s *Server) firePlayerTrident(player *session) {
	if s == nil || player == nil || !s.arrowsEnabled || s.tridentTypeID == 0 ||
		player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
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
		if riptide > maxRiptideLevel {
			riptide = maxRiptideLevel
		}
		x, y, z, _, _ := player.playerPosition()
		yaw, pitch := player.useDirection()
		if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) ||
			!isFiniteFloat32(yaw) || !isFiniteFloat32(pitch) {
			return
		}
		w := s.worldFor(player.dimensionID())
		wet := feetInWater(w, x, y, z) || s.entityInRain(player.dimensionID(), x, y, z, y+1.8)
		if wet {
			yawRad := float64(yaw) * math.Pi / 180
			pitchRad := float64(pitch) * math.Pi / 180
			dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
			dirY := -math.Sin(pitchRad)
			dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
			speed := 1.2 + 0.45*float64(riptide)
			if speed > maxKnockbackStrength {
				speed = maxKnockbackStrength
			}
			player.tryWrite(protocol.EncodeEntityVelocity(player.entityID,
				dirX*speed, dirY*speed, dirZ*speed))
			sound := s.soundTridentRiptide1
			if riptide >= 2 {
				sound = s.soundTridentRiptide2
			}
			if riptide >= 3 {
				sound = s.soundTridentRiptide3
			}
			if sound != 0 {
				s.writeToNearbyPlayers(protocol.EncodeSoundEffect(sound, protocol.SoundCategoryPlayer,
					x, y, z, 1, 1, 0), player.dimensionID(), x, z, nil)
			}
			// 激流粒子：原版旋转攻击期间每 tick 在玩家周围生成 SPLASH 粒子，
			// gmcs 不追踪旋转攻击状态，改为在弹射瞬间生成近似粒子簇与拖尾。
			s.broadcastRiptideSplashParticles(player, x, y, z, dirX, dirY, dirZ, speed)
			// 激流碰撞：沿视线胶囊内的近距实体各结算一次伤害与击退
			// （每个实体每次弹射只结算一次，见 combat_riptide.go）。
			s.applyRiptideCollision(player, riptide, dirX, dirY, dirZ)
			if player.gameModeID() != uint8(config.GameModeCreative) {
				player.damageInventoryItemMatching(slot, 1, func(st item.Stack) bool {
					return st.ItemID == trident.ItemID
				})
			}
			return
		}
		// 原版 TridentItem.releaseUsing：持激流三叉戟但不在水中/雨中时
		// 直接返回，既不投掷也不损耗耐久（激流与忠诚互斥，走不到投掷分支）。
		return
	}
	x, y, z, _, _ := player.playerPosition()
	yaw, pitch := player.useDirection()
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) ||
		!isFiniteFloat32(yaw) || !isFiniteFloat32(pitch) {
		return
	}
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
	// 原版 ThrownTrident 用 ID_LOYALTY(11, Byte) 与 ID_FOIL(12, Boolean) 同步
	// 附魔状态；物品本身不走 Set Entity Data（索引 8 是 AbstractArrow.ID_FLAGS，
	// 向它发送 item_stack 会让客户端协议错误断线）。与原版
	// SynchedEntityData.getNonDefaultValues 一致，仅在非默认值时发送。
	if loyalty > 0 || len(trident.Enchantments) > 0 {
		for _, packet := range tridentEnchantmentMetadata(projectile.ID, loyalty, len(trident.Enchantments) > 0) {
			s.broadcastToNearby(player.dimensionID(), packet, x, z, s.playerSnapshot())
		}
	}
	s.consumeItemMatching(player, slot, trident.ItemID)
	if s.soundTridentThrow != 0 {
		s.writeToNearbyPlayers(protocol.EncodeSoundEffect(s.soundTridentThrow, protocol.SoundCategoryPlayer,
			x, y, z, 0.5, 1, 0), player.dimensionID(), x, z, nil)
	}
}

// tridentEnchantmentMetadata 编码三叉戟的附魔元数据：ID_LOYALTY(11, Byte)
// 与 ID_FOIL(12, Boolean)。仅编码非默认值（与原版
// SynchedEntityData.getNonDefaultValues 的首同步行为一致）。
func tridentEnchantmentMetadata(id int32, loyalty int32, foil bool) [][]byte {
	packets := make([][]byte, 0, 2)
	if loyalty > 0 {
		if loyalty > 127 {
			loyalty = 127
		}
		packets = append(packets, protocol.EncodeEntityMetadataByte(
			id, protocol.EntityMetadataTridentLoyaltyIndex, byte(loyalty)))
	}
	if foil {
		packets = append(packets, protocol.EncodeEntityMetadataBool(
			id, protocol.EntityMetadataTridentFoilIndex, true))
	}
	return packets
}

// broadcastRiptideSplashParticles 广播激流弹射的近似粒子：原版玩家处于
// 旋转攻击（auto spin attack）状态时，服务器每 tick 在玩家碰撞盒周围生成
// minecraft:splash 粒子并留下水花拖尾；gmcs 不追踪该状态，因此在弹射瞬间
// 以眼睛为中心生成一簇 splash，并沿视线方向补 3 个拖尾采样点。
// 粒子数量与采样间距是量级近似，未从 1.21.11 jar 逐值复核。
func (s *Server) broadcastRiptideSplashParticles(player *session, x, y, z, dirX, dirY, dirZ, speed float64) {
	c := r1508CombatIDs()
	if !c.splashOK {
		return
	}
	particleID := c.splashParticle
	dim := player.dimensionID()
	players := s.playerSnapshot()
	eyeY := y + player.eyeHeight()
	for i := 0; i < 4; i++ {
		t := float64(i) * speed * 0.75
		px, py, pz := x+dirX*t, eyeY+dirY*t, z+dirZ*t
		s.broadcastToNearby(dim, protocol.EncodeLevelParticles(px, py, pz,
			0.3, 0.3, 0.3, 0.05, 8, particleID, false), px, pz, players)
	}
}

// loadPlayerCrossbow 在释放使用键且蓄力足够后完成弩的装填：把一支弹射物
// 写入弩的 charged_projectiles 组件（原版 CrossbowItem.releaseUsing）。
// 装填本身不发射；下一次右键使用已装填的弩才触发 firePlayerCrossbow。
func (s *Server) loadPlayerCrossbow(player *session) {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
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
	if loaded, ok := crossbow.ChargedProjectiles(); !ok || len(loaded) > 0 {
		return
	}
	if chargeTime := crossbowChargeDuration(enchantLevel(crossbow, enchants().quickCharge)); time.Since(player.crossbowStart) < chargeTime {
		return
	}
	creative := player.gameModeID() == uint8(config.GameModeCreative)
	arrowSlot := findArrowSlot(player)
	fireworkSlot := findFireworkRocketSlot(player)
	var projectile item.Stack
	consumeSlot := -1
	switch {
	case arrowSlot >= 0:
		projectile = player.inventory.Get(arrowSlot)
		consumeSlot = arrowSlot
	case fireworkSlot >= 0:
		projectile = player.inventory.Get(fireworkSlot)
		consumeSlot = fireworkSlot
	case creative:
		// 创造模式无弹药时仍可装填普通箭（客户端本地也显示已装填）。
		arrowID, err := registry.ItemID("minecraft:arrow")
		if err != nil {
			return
		}
		projectile = item.Stack{ItemID: arrowID, Count: 1}
	default:
		return
	}
	if projectile.IsEmpty() {
		return
	}
	projectile.Count = 1
	if !creative && consumeSlot >= 0 {
		if !consumeArrowMatching(player, consumeSlot, projectile.ItemID) {
			return
		}
	}
	charged := []item.Stack{projectile}
	if enchantLevel(crossbow, enchants().multishot) > 0 {
		secondary := projectile.WithIntangibleProjectile(true)
		charged = []item.Stack{projectile, secondary, secondary}
	}
	loaded := crossbow.WithChargedProjectiles(charged)
	player.inventory.Set(slot, loaded)
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), loaded.AppendSlot(nil)))
	s.playCrossbowLoadingSoundF45(player, fxCrossbowLoadingEndF45)
}

// firePlayerCrossbow 发射已装填的弩：读取 charged_projectiles 组件，不消耗
// 物品栏弹药（弹药在装填瞬间已消耗）。多重射击发射 3 支扇形箭；穿透按等级
// 增加可命中实体数；烟花火箭装填后发射单个带 Firework 标记的投射物。
func (s *Server) firePlayerCrossbow(player *session, slot int) {
	if s == nil || player == nil || !s.arrowsEnabled || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	crossbow := player.inventory.Get(slot)
	if crossbow.IsEmpty() {
		return
	}
	if name, ok := registry.ItemName(crossbow.ItemID); !ok || name != "minecraft:crossbow" {
		return
	}
	loaded, ok := crossbow.ChargedProjectiles()
	if !ok {
		return
	}
	var projectile item.Stack
	for _, p := range loaded {
		if !p.IsEmpty() {
			projectile = p
			break
		}
	}
	if projectile.IsEmpty() {
		return
	}
	creative := player.gameModeID() == uint8(config.GameModeCreative)
	projectileName, _ := registry.ItemName(projectile.ItemID)
	shotCrossbow := crossbow.WithChargedProjectiles(nil)

	if projectileName == "minecraft:firework_rocket" {
		rocket, _ := projectile.Fireworks()
		flight := min(max(int(rocket.Flight), 0), 127)
		life := 10*(flight+1) + s.nextInt(6) + s.nextInt(7)
		x, y, z, _, _ := player.playerPosition()
		yaw, pitch := player.useDirection()
		if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) ||
			!isFiniteFloat32(yaw) || !isFiniteFloat32(pitch) {
			return
		}
		yawRad := float64(yaw) * math.Pi / 180
		pitchRad := float64(pitch) * math.Pi / 180
		spawned := s.spawnFireworkProjectile(player.dimensionID(), x, y+player.eyeHeight()-0.1, z,
			-math.Cos(pitchRad)*math.Sin(yawRad)*crossbowArrowSpeed,
			-math.Sin(pitchRad)*crossbowArrowSpeed,
			math.Cos(pitchRad)*math.Cos(yawRad)*crossbowArrowSpeed,
			player.entityID, projectile, life, rocket.Explosions)
		if spawned == nil {
			return
		}
		s.completeCrossbowShot(player, slot, crossbow, shotCrossbow, x, y, z, creative)
		return
	}

	potionID := projectile.PotionID
	spectral := projectileName == "minecraft:spectral_arrow"
	x, y, z, _, _ := player.playerPosition()
	yaw, pitch := player.useDirection()
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) ||
		!isFiniteFloat32(yaw) || !isFiniteFloat32(pitch) {
		return
	}
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	dirY := -math.Sin(pitchRad)
	count := 1
	if enchantLevel(crossbow, enchants().multishot) > 0 {
		count = 3
	}
	spawnedAny := false
	for i := 0; i < count; i++ {
		angle := yawRad
		if count == 3 {
			angle += (float64(i) - 1) * (10 * math.Pi / 180)
		}
		dirX := -math.Cos(pitchRad) * math.Sin(angle)
		dirZ := math.Cos(pitchRad) * math.Cos(angle)
		var arrow *arrowEntity
		if spectral && s.spectralArrowTypeID != 0 {
			arrow = s.spawnProjectile(player.dimensionID(), x, y+player.eyeHeight()-0.1, z,
				dirX*crossbowArrowSpeed, dirY*crossbowArrowSpeed, dirZ*crossbowArrowSpeed,
				crossbowDamage, player.entityID, 0, false, potionID,
				s.spectralArrowTypeID, projectile.ItemID, "an arrow")
		} else {
			arrow = s.spawnArrow(player.dimensionID(), x, y+player.eyeHeight()-0.1, z,
				dirX*crossbowArrowSpeed, dirY*crossbowArrowSpeed, dirZ*crossbowArrowSpeed,
				crossbowDamage, player.entityID, 0, false, potionID)
		}
		if arrow == nil {
			continue
		}
		spawnedAny = true
		s.entityMu.Lock()
		arrow.OwnerName = player.name
		if count == 3 && i != 1 {
			arrow.NoDrop = true
		}
		if piercing := enchantLevel(crossbow, enchants().piercing); piercing > 0 {
			arrow.Piercing = piercing + 1
		}
		s.entityMu.Unlock()
	}
	if !spawnedAny {
		return
	}
	s.completeCrossbowShot(player, slot, crossbow, shotCrossbow, x, y, z, creative)
}

// completeCrossbowShot 清空弩的 charged_projectiles、播放射击音效/耐久并
// 触发 shot_crossbow 进度。
func (s *Server) completeCrossbowShot(player *session, slot int, crossbow, shotCrossbow item.Stack,
	x, y, z float64, creative bool) {
	player.inventory.Set(slot, shotCrossbow)
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), shotCrossbow.AppendSlot(nil)))
	s.broadcastToNearby(player.dimensionID(),
		protocol.EncodeEntitySoundEffect(s.soundArrowShoot, protocol.SoundCategoryPlayer, player.entityID, 1, 1, 0),
		x, z, s.playerSnapshot())
	advancementTriggerShotCrossbow(s, player, shotCrossbow)
	if !creative && !unbreakingSavesDurability(s, crossbow, false) {
		player.damageInventoryItemMatching(slot, 1, func(st item.Stack) bool {
			return st.ItemID == crossbow.ItemID
		})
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
	if s == nil {
		return
	}
	s.blocking.Store(false)
	// 格挡被斧头禁用后清除 living flags 的使用中位。
	if s.server != nil {
		s.server.syncLivingFlags(s)
	}
	s.shieldDisabledUntil.Store(time.Now().Add(5 * time.Second).UnixNano())
	s.tryWrite(protocol.EncodeSetCooldown("minecraft:shield", 100))
}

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
	if s == nil || !isFiniteFloat32(amount) || amount <= 0 || !s.blocking.Load() || s.isDead() || sourcePosition == nil {
		return false
	}
	if !isFiniteFloat64(sourcePosition[0]) || !isFiniteFloat64(sourcePosition[2]) {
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
	if shieldID := r1508CombatIDs().shield; shieldID == 0 || stack.ItemID != shieldID {
		return false
	}
	if registry.DamageTypeInTag("minecraft:bypasses_shield", damageTypeID) {
		return false
	}
	// 方向：原版 LivingEntity.isDamageSourceBlocked 先把来源相对位置投影到
	// 水平面（忽略 Y），再与 calculateViewVector(0, yHeadRot) 的水平视线
	// 做点积，仅当来源位于前方水平半平面（点积 > 0）时格挡。俯仰角不参与
	// 判定：抬头/低头不会改变可格挡方向；正上方/正下方来源水平距离为 0，
	// 点积为 0，不可格挡；背后与正侧方同样不可格挡。
	// sourcePosition 为 nil（环境伤害/来源未知）时直接不可格挡。穿透附魔
	// 的箭矢（pierce_level > 0）在原版同样无视盾牌，由 arrows.go 的
	// applyArrowPlayerHit 以 nil 来源调用 damagePlayer 实现。
	px, _, pz, yaw, _ := s.playerPosition()
	if !isFiniteFloat64(px) || !isFiniteFloat64(pz) || !isFiniteFloat32(yaw) {
		return false
	}
	yawRad := float64(yaw) * math.Pi / 180
	lookX := -math.Sin(yawRad)
	lookZ := math.Cos(yawRad)
	dx := sourcePosition[0] - px
	dz := sourcePosition[2] - pz
	if math.Abs(dx) < 1e-6 && math.Abs(dz) < 1e-6 {
		return false // 来源在正上/正下方：水平方向未定义，按不可格挡处理
	}
	return dx*lookX+dz*lookZ > 0
}

// tryBlockDamage 在玩家格挡且伤害来源位于视线 90° 锥形内时完全格挡本次伤害，
// 损耗盾牌耐久并播放格挡音效。返回是否已格挡。
func (s *session) tryBlockDamage(server *Server, amount float32, damageTypeID int32, sourcePosition *[3]float64) bool {
	if server == nil || !s.canBlockDamage(amount, damageTypeID, sourcePosition) {
		return false
	}
	slot := int(s.blockSlot.Load())
	stack := s.inventory.Get(slot)

	// 盾牌耐久：原版 1 + floor(伤害)，钳制防止超大 float32 溢出为负 int32。
	rawDamage := 1 + math.Floor(float64(amount))
	if rawDamage > math.MaxInt32 {
		rawDamage = math.MaxInt32
	}
	damage := int32(rawDamage)
	if damage < 1 {
		damage = 1
	}
	if !unbreakingSavesDurability(server, stack, false) {
		s.damageInventoryItemMatching(slot, damage, func(st item.Stack) bool {
			return st.ItemID == stack.ItemID
		})
	}
	if s.inventory.Get(slot).IsEmpty() {
		s.blocking.Store(false) // 盾牌损坏
		// 盾牌损坏也会结束使用状态，同步清除 living flags 的使用中位。
		server.syncLivingFlags(s)
		// F45：盾牌专用破损音效（物品损坏 Entity Event 仍保留）。
		server.playShieldBreakSoundF45(s)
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

// 重锤（mace）的下落攻击（smash attack）。数值口径取自 1.21.11 资料
// （MaceItem 的 SMASH_ATTACK_* 与 Mace 条目的下落攻击说明）：
//
//   - 触发条件：攻击时下落距离严格大于 1.5 格、玩家未着地、不在鞘翅滑翔中
//     （缓降期间服务端不累计下落距离，见 session.updateFallState）。
//   - 额外伤害：前 3 格每格 4 点，之后 5 格每格 2 点，再之后每格 1 点；
//     原版对累计的下落伤害没有上限。
//   - 暴击：下落攻击通常同时满足暴击条件，基础伤害与下落加成一起 ×1.5。
//   - 击退：命中点周围 2.5 格内的生物一起被推开，落距大于 5 格时更强。
//   - 落地重置：命中后把下落起点重置到攻击时的高度，之前累计的摔落伤害不再
//     结算（原版同时清零竖直动量）。重置时播放下落攻击音效与命中点粒子
//     （见 playMaceSmashEffects）。
//
// 已知近似：gmcs 没有逐物品攻击力表，重锤基础伤害沿用 playerAttackDamage；
// 音效按落距选择 item.mace.smash_ground(_heavy)（原版空中目标用
// item.mace.smash_air，重置入口拿不到目标的着地状态）；粒子类型未从 1.21.11
// jar 复核，用 explosion/explosion_emitter 近似；Density/Breach 附魔与
// 击退抗性属性未建模；Wind Burst 见下方 applyWindBurst（近似：生物只有
// 水平位移）；下落攻击只接入玩家攻击生物的 handleAttack 路径（玩家对
// 玩家的攻击见 handlePlayerAttack），重锤命中的近距击退只作用于生物，
// Wind Burst 的爆炸击退则同时作用于玩家与生物。
const (
	// maceSmashMinFall 是触发下落攻击的最小下落距离（原版 1.5 格，需严格大于）。
	maceSmashMinFall = 1.5
	// maceSmashTier1Blocks/maceSmashTier1Damage：前 3 格每格 4 点额外伤害。
	maceSmashTier1Blocks = 3.0
	maceSmashTier1Damage = 4.0
	// maceSmashTier2Blocks/maceSmashTier2Damage：之后 5 格每格 2 点。
	maceSmashTier2Blocks = 5.0
	maceSmashTier2Damage = 2.0
	// maceSmashTier3Damage：8 格之后每格 1 点。
	maceSmashTier3Damage = 1.0
	// maceSmashHeavyFall 是击退变强的落距阈值（原版大于 5 格）。
	maceSmashHeavyFall = 5.0
	// maceSmashKnockback 是普通下落攻击的水平击退距离：原版命中后调用
	// push(水平分量, 0.7, 水平分量)，gmcs 用位移近似为 0.7 格。
	maceSmashKnockback = 0.7
	// maceSmashHeavyKnockback 是落距大于 5 格时的水平击退距离。原版只说明
	// "更强的击退"，具体倍率未从 jar 复核，这里取 1.2 格近似。
	maceSmashHeavyKnockback = 1.2
	// maceSmashRadius 是下落攻击波及周围生物的水平半径（原版 2.5 格）。
	maceSmashRadius = 2.5
)

// isMaceItemName 报告物品名是否为重锤。
func isMaceItemName(name string) bool {
	return name == "minecraft:mace"
}

// maceSmashBonusDamage 返回下落距离 fall 对应的下落攻击额外伤害。
// 落距不大于 1.5 格时不构成下落攻击，返回 0。
func maceSmashBonusDamage(fall float64) float32 {
	if !isFiniteFloat64(fall) || fall <= maceSmashMinFall {
		return 0
	}
	bonus := maceSmashTier1Damage * math.Min(fall, maceSmashTier1Blocks)
	rest := fall - maceSmashTier1Blocks
	if rest > 0 {
		bonus += maceSmashTier2Damage * math.Min(rest, maceSmashTier2Blocks)
	}
	if rest > maceSmashTier2Blocks {
		bonus += maceSmashTier3Damage * (rest - maceSmashTier2Blocks)
	}
	if !isFiniteFloat64(bonus) || bonus < 0 {
		return 0
	}
	if bonus > maxCommandDamage {
		bonus = maxCommandDamage
	}
	return float32(bonus)
}

// maceSmashKnockbackDistance 返回下落攻击的水平击退距离：落距大于 5 格时
// 原版会施加更强的击退。
func maceSmashKnockbackDistance(fall float64) float64 {
	if fall > maceSmashHeavyFall {
		return maceSmashHeavyKnockback
	}
	return maceSmashKnockback
}

// Wind Burst（minecraft:wind_burst）的重锤下落攻击后效。1.21.11 的
// wind_burst.json 在 post_attack 中以 affected=attacker 产生一次 explode：
// radius=3.5、无 damage_type、knockback_multiplier 对 I/II/III 为
// 1.2/1.75/2.2（更高等级走 linear fallback 1.5+0.35×(L-1)）。
//
// 原版 Explosion.hurtEntities 对半径 radius×2 内的实体按
// (1 - 距离/(radius×2)) × 击退倍率 × (1 - 击退抗性) 施加 push，方向是
// “实体眼睛位置 - 爆炸中心”。爆炸中心在攻击者脚部（post_attack 的
// affected=attacker 使用攻击者 position），因此攻击者自身只获得竖直冲量。
//
// 已知近似：不计算 Explosion.getSeenPercent 的视线遮挡；生物只有水平位移
// （gmcs 生物没有通用竖直速度）；玩家击退抗性属性未建模；不处理
// block_interaction=trigger 的方块触发；创造模式飞行标记未建模。
const (
	windBurstRadius = 3.5
	windBurstRange  = windBurstRadius * 2
)

// windBurstKnockbackMultiplier 返回 Wind Burst 等级的击退倍率。
func windBurstKnockbackMultiplier(level int32) float64 {
	switch level {
	case 0:
		return 0
	case 1:
		return 1.2
	case 2:
		return 1.75
	case 3:
		return 2.2
	}
	if level < 0 {
		return 0
	}
	if level > 255 {
		level = 255
	}
	return 1.5 + 0.35*float64(level-1)
}

// windBurstImpact 返回距离 distance 处的击退位移（格/tick）。
func windBurstImpact(distance, multiplier, resistance float64) float64 {
	if !isFiniteFloat64(distance) || !isFiniteFloat64(multiplier) || !isFiniteFloat64(resistance) ||
		distance < 0 || multiplier <= 0 || distance > windBurstRange {
		return 0
	}
	impact := (1 - distance/windBurstRange) * multiplier
	if resistance > 0 {
		impact *= 1 - resistance
	}
	if !isFiniteFloat64(impact) || impact < 0 {
		return 0
	}
	return impact
}

// applyWindBurst 在重锤下落攻击命中后结算 Wind Burst。仅由会话读循环调用
// （resetFallForSmash 同 goroutine），读物品栏与玩家位置。
func (s *session) applyWindBurst() {
	if s == nil || s.isDead() || s.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	server := s.server
	if server == nil {
		return
	}
	held := s.inventory.Get(s.selectedHotbarSlot())
	multiplier := windBurstKnockbackMultiplier(enchantLevel(held, enchants().windBurst))
	if !isFiniteFloat64(multiplier) || multiplier <= 0 {
		return
	}
	if multiplier > maxKnockbackStrength {
		multiplier = maxKnockbackStrength
	}
	x, y, z, _, _ := s.playerPosition()
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return
	}
	dim := s.dimensionID()
	// 攻击者自身：中心在脚部，push 方向取眼睛位置，得到纯竖直冲量。
	s.tryWrite(protocol.EncodeEntityVelocity(s.entityID, 0, multiplier, 0))

	players := server.playerSnapshot()
	for _, other := range players {
		if other == nil || other == s || other.entityID == s.entityID || !other.isJoined() || other.isDead() ||
			other.gameModeID() == uint8(config.GameModeSpectator) || other.dimensionID() != dim {
			continue
		}
		ox, oy, oz, _, _ := other.playerPosition()
		if !isFiniteFloat64(ox) || !isFiniteFloat64(oy) || !isFiniteFloat64(oz) {
			continue
		}
		dx, dy, dz := ox-x, oy+other.eyeHeight()-y, oz-z
		distSqr := dx*dx + dy*dy + dz*dz
		if !isFiniteFloat64(distSqr) || distSqr > windBurstRange*windBurstRange || distSqr < 1e-12 {
			continue
		}
		distance := math.Sqrt(distSqr)
		impact := windBurstImpact(distance, multiplier, 0)
		if impact <= 0 {
			continue
		}
		other.tryWrite(protocol.EncodeEntityVelocity(other.entityID,
			dx/distance*impact, dy/distance*impact, dz/distance*impact))
	}

	var packets [][]byte
	server.entityMu.Lock()
	for _, m := range server.mobs {
		if m == nil || m.Dead || m.Dim != dim {
			continue
		}
		if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
			continue
		}
		dx, dy, dz := m.X-x, m.Y+mobEyeHeight-y, m.Z-z
		distSqr := dx*dx + dy*dy + dz*dz
		if !isFiniteFloat64(distSqr) || distSqr > windBurstRange*windBurstRange || distSqr < 1e-12 {
			continue
		}
		distance := math.Sqrt(distSqr)
		resistance := mobKinds[m.Kind].knockbackResistance
		impact := windBurstImpact(distance, multiplier, resistance)
		if impact <= 0 {
			continue
		}
		horizontal := impact * math.Hypot(dx, dz) / distance
		if packet := server.knockbackMob(m, x, z, horizontal); packet != nil {
			packets = append(packets, packet)
		}
	}
	server.entityMu.Unlock()

	for _, packet := range packets {
		server.broadcastToNearby(dim, packet, x, z, players)
	}
	c := r1508CombatIDs()
	if c.windBurstSoundOK {
		server.writeToNearbyPlayers(protocol.EncodeSoundEffect(c.windBurstSound, protocol.SoundCategoryBlock,
			x, y, z, 1, 1, 0), dim, x, z, nil)
	}
	if c.gustLargeOK {
		server.broadcastToNearby(dim, protocol.EncodeLevelParticles(x, y, z, 0, 0, 0, 0, 1, c.gustLargeParticle, false),
			x, z, players)
	}
	if c.gustSmallOK {
		server.broadcastToNearby(dim, protocol.EncodeLevelParticles(x, y, z, 1, 1, 1, 0.1, 8, c.gustSmallParticle, false),
			x, z, players)
	}
}

// playerFallDistance 返回玩家当前累计的下落距离（格）。原版 fallDistance
// 的口径是“下落起点高度 - 当前高度”；gmcs 的起点由 updateFallState 维护
// （腾空期间只在更高处更新），这里用同一口径近似。
// 仅由会话读循环调用（与 updateFallState 同 goroutine）。
func (s *session) playerFallDistance(y float64) float64 {
	if s == nil || !isFiniteFloat64(y) || !s.airborne.Load() {
		return 0
	}
	fall := s.loadFallStartY() - y
	if !isFiniteFloat64(fall) {
		return 0
	}
	return fall
}

// maceSmashFallDistance 返回本次攻击可用于下落攻击的下落距离，0 表示这次
// 攻击不构成下落攻击（未持重锤、下落不多于 1.5 格或正在鞘翅滑翔）。
// 仅由会话读循环调用（与 updateFallState 同 goroutine）。
func (s *session) maceSmashFallDistance(held item.Stack, y float64) float64 {
	if s == nil || s.elytraGliding.Load() {
		return 0 // 原版鞘翅滑翔中不触发下落攻击
	}
	if maceID := r1508CombatIDs().mace; maceID == 0 || held.ItemID != maceID {
		return 0
	}
	if fall := s.playerFallDistance(y); fall > maceSmashMinFall {
		return fall
	}
	return 0
}

// resetFallForSmash 把下落起点重置到攻击时的高度：原版下落攻击命中后把
// fallDistance 归零，因此命中前累计的摔落伤害不再结算，之后继续下落从
// 当前高度重新累计；同时由 playMaceSmashEffects 广播命中音效与粒子，
// 并按附魔等级结算 Wind Burst 后效（applyWindBurst）。
// 仅由会话读循环调用（与 updateFallState 同 goroutine）。
func (s *session) resetFallForSmash(y float64) {
	if s == nil || !isFiniteFloat64(y) {
		return
	}
	s.physicsMu.Lock()
	fall := s.fallStartY - y
	s.fallStartY = y
	s.physicsMu.Unlock()
	if s.server != nil && isFiniteFloat64(fall) && fall > maceSmashMinFall {
		s.server.playMaceSmashEffects(s, fall)
		s.applyWindBurst()
	}
}

// maceSmashSoundName 返回下落攻击命中音效名：原版落距大于 5 格使用
// item.mace.smash_ground_heavy，否则 item.mace.smash_ground。原版对空中
// 目标播放 item.mace.smash_air，但重置入口只拿到攻击者高度，未区分目标
// 是否着地。
func maceSmashSoundName(fall float64) string {
	if fall > maceSmashHeavyFall {
		return "minecraft:item.mace.smash_ground_heavy"
	}
	return "minecraft:item.mace.smash_ground"
}

// maceSmashParticlePacket 返回下落攻击命中点的粒子包。原版 MaceItem 使用的
// 具体粒子类型未从 1.21.11 jar 复核，这里用 explosion（落距大于 5 格时用
// explosion_emitter）近似命中点的爆炸烟团。
func maceSmashParticlePacket(x, y, z, fall float64) []byte {
	c := r1508CombatIDs()
	particleID, ok := c.explosionParticle, c.explosionOK
	if fall > maceSmashHeavyFall {
		particleID, ok = c.explosionEmitPart, c.explosionEmitOK
	}
	if !ok {
		return nil
	}
	return protocol.EncodeLevelParticles(x, y, z, 0, 0, 0, 0, 1, particleID, false)
}

// playMaceSmashEffects 在攻击者位置广播下落攻击的命中音效与粒子。
// 由 resetFallForSmash 在命中后调用（此时 fallStartY 已指向攻击高度）。
func (s *Server) playMaceSmashEffects(player *session, fall float64) {
	if s == nil || player == nil || !isFiniteFloat64(fall) {
		return
	}
	x, y, z, _, _ := player.playerPosition()
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return
	}
	if packet := maceSmashParticlePacket(x, y+0.5, z, fall); packet != nil {
		s.broadcastToNearby(player.dimensionID(), packet, x, z, s.playerSnapshot())
	}
	c := r1508CombatIDs()
	id, ok := c.maceSmashSound, c.maceSmashSoundOK
	if fall > maceSmashHeavyFall {
		id, ok = c.maceSmashHeavySnd, c.maceSmashHeavyOK
	}
	if ok {
		s.writeToNearbyPlayers(protocol.EncodeSoundEffect(id, protocol.SoundCategoryPlayer,
			x, y, z, 1, 1, 0), player.dimensionID(), x, z, nil)
	}
}

// maceSmashKnockbackNearby 把命中点周围 maceSmashRadius 格内的其他生物从
// 命中点向外推开，返回需要广播的位移包。原版下落攻击命中后会对附近生物
// 一并施加击退；中心坐标由调用方在推开目标之前取好。
// 调用方必须持有 entityMu。
func (s *Server) maceSmashKnockbackNearby(target *mob, centerX, centerZ, fall float64) [][]byte {
	if s == nil || target == nil || !isFiniteFloat64(centerX) || !isFiniteFloat64(centerZ) ||
		!isFiniteFloat64(fall) || !isFiniteFloat64(target.Y) {
		return nil
	}
	distance := maceSmashKnockbackDistance(fall)
	const radiusSqr = maceSmashRadius * maceSmashRadius
	var packets [][]byte
	for _, other := range s.mobs {
		if other == nil || other == target || other.Dead || other.Dim != target.Dim {
			continue
		}
		if !isFiniteFloat64(other.X) || !isFiniteFloat64(other.Y) || !isFiniteFloat64(other.Z) {
			continue
		}
		if math.Abs(other.Y-target.Y) > maceSmashRadius {
			continue
		}
		dx := other.X - centerX
		dz := other.Z - centerZ
		if distSq := dx*dx + dz*dz; !isFiniteFloat64(distSq) || distSq > radiusSqr {
			continue
		}
		if packet := s.knockbackMob(other, centerX, centerZ, distance); packet != nil {
			packets = append(packets, packet)
		}
	}
	return packets
}
