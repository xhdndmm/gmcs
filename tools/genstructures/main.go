// [https://github.com/xhdndmm/gmcs]
// MIT License
// Copyright (c) 2026 喜欢电脑的猫咪
// genstructures 从官方 jar 提取结构定义、structure_set、template_pool 与结构模板 NBT，
// 打包为 internal/world/vanilla/data/structures.tar.gz。
package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"flag"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
)

func fatal(msg string, err error) {
	var buf [256]byte
	out := append(buf[:0], msg...)
	if err != nil {
		out = append(out, err.Error()...)
	}
	out = append(out, '\n')
	_, _ = os.Stderr.Write(out)
	os.Exit(1)
}

func main() {
	jarPath := flag.String("jar", "", "Minecraft 服务端（或客户端）jar 路径")
	out := flag.String("out", "internal/world/vanilla/data/structures.tar.gz", "输出文件")
	flag.Parse()
	if *jarPath == "" {
		_, _ = os.Stderr.WriteString("缺少 -jar 参数\n")
		os.Exit(2)
	}
	reader, err := zip.OpenReader(*jarPath)
	if err != nil {
		fatal("打开 jar 失败: ", err)
	}
	defer reader.Close()
	files := make(map[string]*zip.File, len(reader.File))
	for _, file := range reader.File {
		files[file.Name] = file
	}
	prefix := "META-INF/versions/1.21.11/"
	if _, ok := files[prefix+"data/minecraft/worldgen/structure/mineshaft.json"]; !ok {
		prefix = ""
	}
	base := prefix + "data/minecraft/"
	pStructure := base + "worldgen/structure/"
	pStructureSet := base + "worldgen/structure_set/"
	pTemplatePool := base + "worldgen/template_pool/"
	pProcessorList := base + "worldgen/processor_list/"
	pStructNBT := base + "structure/"
	pLootTable := base + "loot_table/"
	entries := make([]string, 0, max(256, len(files)/2))
	for name := range files {
		if strings.HasPrefix(name, pStructure) ||
			strings.HasPrefix(name, pStructureSet) ||
			strings.HasPrefix(name, pTemplatePool) ||
			strings.HasPrefix(name, pProcessorList) ||
			strings.HasPrefix(name, pStructNBT) ||
			strings.HasPrefix(name, pLootTable) {
			entries = append(entries, name)
		}
	}
	slices.Sort(entries)
	file, err := os.Create(*out)
	if err != nil {
		fatal("创建输出文件失败: ", err)
	}
	defer file.Close()
	bufWriter := bufio.NewWriterSize(file, 64*1024)
	gzipWriter := gzip.NewWriter(bufWriter)
	tarWriter := tar.NewWriter(gzipWriter)
	var readBuf bytes.Buffer
	readBuf.Grow(64 * 1024)
	count := 0
	for _, name := range entries {
		key := strings.TrimPrefix(name, base)
		info := files[name]
		raw, err := readZipFileInto(info, &readBuf)
		if err != nil {
			fatal("读取 "+name+" 失败: ", err)
		}
		header := tar.Header{Name: path.Clean(key), Mode: 0o644, Size: int64(len(raw)), Typeflag: tar.TypeReg}
		if err := tarWriter.WriteHeader(&header); err != nil {
			fatal("写入 tar 头失败: ", err)
		}
		if _, err := tarWriter.Write(raw); err != nil {
			fatal("写入 "+name+" 失败: ", err)
		}
		count++
	}
	if err := tarWriter.Close(); err != nil {
		fatal("关闭 tar 失败: ", err)
	}
	if err := gzipWriter.Close(); err != nil {
		fatal("关闭 gzip 失败: ", err)
	}
	if err := bufWriter.Flush(); err != nil {
		fatal("刷新输出文件失败: ", err)
	}
	stat, _ := file.Stat()
	var msg [256]byte
	line := append(msg[:0], "完成："...)
	line = append(line, *out...)
	line = append(line, "（"...)
	line = strconv.AppendInt(line, int64(count), 10)
	line = append(line, " 个文件，"...)
	line = strconv.AppendInt(line, stat.Size(), 10)
	line = append(line, " 字节）\n"...)
	_, _ = os.Stdout.Write(line)
}

func readZipFileInto(file *zip.File, buf *bytes.Buffer) ([]byte, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	buf.Reset()
	if file.UncompressedSize64 > 0 && file.UncompressedSize64 <= 64<<20 {
		buf.Grow(int(file.UncompressedSize64))
	}
	if _, err := buf.ReadFrom(reader); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
