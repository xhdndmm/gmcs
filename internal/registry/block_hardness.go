//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

// 方块硬度与“需正确工具才掉落”表（原版 Blocks 静态初始化的机械提取结果）。
//
// 数据来源：官方 1.21.11 服务端 jar（net.minecraft.world.level.block.Blocks，
// 1.21.11 混淆类名 dzs）反汇编——<clinit> 中每个方块注册链里的
// BlockBehaviour.Properties.strength（destroyTime）、instabreak/destroyTime
// 与 requiresCorrectToolForDrops()；经辅助方法（log/leaves/planks 等）或
// 属性复制（ofLegacyCopy/copy、register(String,Block)）构造的方块沿引用链取值；
// 完全没有硬度调用的方块按 Properties 默认 destroyTime = 0（花/空气/火把）。
// 共 1104 个方块。
//
// 提取步骤（可复现）：
//
//	javap -p -c <server.jar 中的 dzs.class> > dzs.txt
//	提取服务端官方 mappings 中 “Blocks -> dzs:” 段的逐字段映射
//	python3 tools/extract_block_hardness.py --disasm dzs.txt \
//	    --mappings server.txt --version 1.21.11 --out internal/registry/block_hardness.go
//
// hardness = destroyTime：-1 表示不可破坏（基岩/末地传送门框架等），
// 0 表示瞬间破坏；requires 为 requiresCorrectToolForDrops
// （无正确工具时原版不掉落，见 BlockState.canHarvestBlock 的判定前提）。
type blockHardness struct {
	hardness float32
	requires bool
}
