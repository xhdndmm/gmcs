# 结构参考矩阵

参考种子：4321。参考世界来自 `tmp-mcref/server`（官方 1.21.11 服务端）。
本文件只记录有可复现命令的条目；没有完整区块参考的条目明确写为 blocked，
不能把“结构能生成”当作“逐方块对齐”。

vancmp 参数基准：

```text
-features=false -carvers=false -ore-veins=false -structures=true
```

## 当前结果

| 家族 | 参考世界/区域 | 区块范围 | 残差 | 状态 |
| --- | --- | --- | ---: | --- |
| 村庄 plains | `refstruct/region/r.-5.2.mca` | (-136..-133, 73..76) | 10,044 / 1,572,864 | 部分；bell 已精确对齐 |
| 矿洞 mineshaft | `refdefault/region/r.0.1.mca` | (8..11, 31..34) | 62,938 / 884,736 | 不可采信：参考世界含其他结构/地物，需专门结构参考 |
| 试炼密室 trial_chambers | `refstruct/region/r.-5.2.mca` | (-130..-127, 69..72) | 0 / 0 | blocked：参考区块 status=structure_starts，不是 full |
| 下界要塞 fortress | `refcurrent/world/DIM-1/region/r.-1.0.mca` | (-10..-7, 0..3) | 0 / 0 | blocked：参考区块未到 full |
| 要塞 stronghold | 无 | - | - | 缺参考 |
| 海底神殿 monument | 无 | - | - | 缺参考 |
| 林地府邸 mansion | 无 | - | - | 缺参考 |
| 远古城市 ancient_city | 无 | - | - | 缺参考 |
| 堡垒遗迹 bastion | 无 | - | - | 缺参考 |
| 末地城 end_city | `refend7` 尚未提取结构坐标 | - | - | 缺参考 |
| 折跃门 end_gateway | 无 | - | - | 缺参考 |

## Beardifier 对比

村庄参考：

```text
-beard=true   10,044 / 1,572,864
-beard=false   9,960 / 1,572,864
```

启用 Beardifier 当前反而多 84 个方块差异，因此**不能**宣称
“每个结构家族启用后都变好”。在修正 Beardifier 的 ground delta/子盒
或地形适配前，默认生产方式不应仅凭这一项切换。

## Processor、方块实体与持久化

已由单元/结构测试覆盖：

```text
TestProcessorListApplied
TestProcessorListDataCoverage
TestGenerateBlockEntityFromLootTableNBT
TestLootTableEvaluatesEndCityTreasure
TestTemplateLootTableBlockEntity
TestGeneratedBlockEntityParsesSpawnerAndSign
TestTemplatePlacementBlockEntities
TestNetherFortressBuildsBridgeSpawnerAndWart
TestStructureStartStoreRoundTrip
TestStructureStartCacheReloads
```

仍缺：从完整官方区块逐方块验证告示牌文本、刷怪笼实体、箱子战利品 RNG、
processor 随机种子和结构起点在真实服务器重启后的去重。

## 复现命令

村庄：

```bash
go run ./tools/vancmp \
  -mca tmp-mcref/server/refstruct/region/r.-5.2.mca \
  -seed 4321 -limit 100 \
  -cx-min -136 -cx-max -133 -cz-min 73 -cz-max 76 \
  -features=false -carvers=false -ore-veins=false -structures=true
```

关闭 Beardifier 对比：

```bash
... -structures=true -beard=false
```
