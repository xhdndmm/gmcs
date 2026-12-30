# 地图转换工具（mapconvert）

`tools/mapconvert` 用于在 **gmcs 自有区块格式** 与 **Minecraft Java 1.21.11 Anvil 格式** 之间转换区域地图。

> 该工具转换的是区块数据，不是完整存档。`level.dat`、POI、实体文件、结构引用、玩家数据不会复制。

## 构建

```bash
go build -o mapconvert ./tools/mapconvert
# 或直接运行
go run ./tools/mapconvert --help
```

## gmcs -> 原版

```bash
mapconvert gmcs2vanilla \
  -src ./world \
  -dst ./vanilla-world
```

- `-src` 是 gmcs 世界根目录（区块文件位于 `world/r.x.z.mca`）。
- `-dst` 是原版世界根目录，区块写入 `vanilla-world/region/r.x.z.mca`。
- 默认只转换主世界。
- 下界：
  ```bash
  mapconvert gmcs2vanilla -src ./world -dst ./vanilla-world -dimension the_nether
  # 读取 world/the_nether，写入 vanilla-world/DIM-1/region
  ```
- 末地：
  ```bash
  mapconvert gmcs2vanilla -src ./world -dst ./vanilla-world -dimension the_end
  # 读取 world/the_end，写入 vanilla-world/DIM1/region
  ```
- 目标区域文件已存在时默认拒绝覆盖；加 `-overwrite` 覆盖。

如果目标目录没有 `level.dat`，需要先准备一个 1.21.11 原版世界的 `level.dat`（或把转换结果放进已有原版世界）。工具当前不会伪造完整的 `level.dat`/WorldGenSettings。

## 原版 -> gmcs

```bash
mapconvert vanilla2gmcs \
  -src ./vanilla-world \
  -dst ./world
```

- 原版主世界区块在 `vanilla-world/region/`。
- 下界 `vanilla-world/DIM-1/region/` 对应 gmcs `world/the_nether/`。
- 末地 `vanilla-world/DIM1/region/` 对应 gmcs `world/the_end/`。
- 写入 gmcs 时会通过 `world.SavePayloads` 合并到已有区域文件。

## gmcs 存储格式（v25）

gmcs 区域文件外层与 Anvil 一致：4 KiB 位置表、4 KiB 时间戳表、4 KiB 对齐的
zlib 区块扇区，并配合 `.journal`（`GMJ1` 预写日志）保证崩溃恢复一致性。区块负载是
gmcs 自有二进制格式 `GMCS`，v13 起 section 使用调色板位流（当前版本 v25）：

```text
bits u8
  0  : 单值 state（uvarint，无位流）
  1/2/4/8 : paletteCount uvarint + paletteCount × state uvarint + 位流
  16 : 直接 16 位方块状态位流
```

单值空气/石头/水 section 不写 4096 个方块，调色板项使用 uvarint，因此真实
主世界区块的未压缩负载比旧 v12 小约 74%，zlib 后小约 17%。v21 之后持续增量扩展
方块实体持久化字段（v22 命令方块、v23 玩家头颅 profile、v24 告示牌颜色/发光/蜡封样式、
v25 告示牌 `filtered_messages` 完整组件样式）。v1–v24 旧地图仍可向后兼容读取；
`mapconvert` 写入时统一生成当前 v25。

> 注意：gmcs 负载（包括 v25）仍不是原版 NBT。迁移后需使用 `mapconvert`，不能直接把 gmcs
> 区域文件放进原版 `region/` 目录。

## 原版 Anvil 互通评估与架构决策

针对“服务端运行时是否直接切换为原版 Anvil NBT 格式，或继续保留 `GMCS` v25 并由离线工具链承担互通”的评估结论如下：**运行时保持 `GMCS` v25 自有格式，原版互通统一通过 `tools/mapconvert` 离线工具链演进**。

| 维度 | 保留 `GMCS` v25 + 离线 `mapconvert`（采用） | 运行时直接改为原版 Anvil NBT |
| --- | --- | --- |
| 读写吞吐与 GC 压力 | 直接编解码 uvarint 调色板、小端 u64 位流与固定 nibble 光照数组，几乎无字符串/map 中间分配 | 每次加载/保存需解析与构建嵌套 NBT 树与方块属性字符串表，热路径 CPU 与 GC 开销显著上升 |
| 崩溃一致性与锁模型 | 已与 `GMJ1` `.journal` WAL 与 64 分片区域锁深度整合，原子替换语义清晰 | 需重写整套区域文件读写与回滚路径，维护成本高 |
| 完整存档互通程度 | 区块级迁移清晰可控；`level.dat`（含自定义 bossbar）、`players.json`、`entities.json` 边界明确 | 即使区块改用 NBT，仍需同时兼容原版 `entities/*.mca`、`poi/*.mca`、`playerdata/*.dat` 与全部结构引用，远不止区块负载本身 |

因此，gmcs 不在服务端热路径引入 Anvil NBT 编解码税；后续如需要更丰富的原版存档互转，优先在 `tools/mapconvert` 中增量补齐 v22–v25 方块实体字段、物品数据组件与 3D 生物群系映射。

## 转换范围与限制

已转换：

- 方块状态（名称 + 属性）与 4096/区块 section；gmcs v13+ 调色板/位流与 Anvil
  section 调色板容器双向转换。
- 4×4 地表格群系（gmcs 不支持 3D 群系；原版 3D 群系只取地面层）。
- 容器物品、战利品表字段、刷怪笼、告示牌、末地折跃门方块实体字段。
- 区块坐标、section Y、高度图基础字段。

未转换 / 会丢失：

- `level.dat`、WorldGenSettings、时间、天气、种子（gmcs 的种子在 `gmcs.json`）。
- 实体（生物、展示框、掉落物等）。
- POI、区块结构引用、刻计划、光照数据。
- 原版 3D 生物群系和完整 NBT 组件（物品附魔/自定义组件只保留基础数量与 ID）。
- 区块状态 `Status`、blending、below_zero_retrogen 等生成元数据。
- 旧版 gmcs 的 v1–v24 可以读取，但转换后写回为 v25；不保留旧版本字节布局。

因此该工具适合迁移地形/建筑/箱子等基础区块数据，不应被描述为完整存档迁移。
