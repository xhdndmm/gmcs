//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	regionSize    = 32
	sectorSize    = 4096
	headerSectors = 2
	// maxRegionChunkPayload 限制单个区块解压后的 NBT 大小，防止压缩炸弹。
	maxRegionChunkPayload = 64 << 20
	// maxRegionTotalPayload 限制单个区域文件所有区块解压后的总大小。
	maxRegionTotalPayload = 256 << 20
)

var zeroSector [sectorSize]byte

func writeZeroPadding(file *os.File, count int) error {
	for count > 0 {
		n := count
		if n > len(zeroSector) {
			n = len(zeroSector)
		}
		if _, err := file.Write(zeroSector[:n]); err != nil {
			return err
		}
		count -= n
	}
	return nil
}

// readRegion 返回区域文件中的全部非空区块（解压后）。
func readRegion(path string) (map[int][]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var header [headerSectors * sectorSize]byte
	if _, err := io.ReadFull(file, header[:]); err != nil {
		return nil, fmt.Errorf("读取区域头 %s: %w", path, err)
	}
	chunkCount := 0
	for slot := 0; slot < regionSize*regionSize; slot++ {
		if binary.BigEndian.Uint32(header[slot*4:]) != 0 {
			chunkCount++
		}
	}
	result := make(map[int][]byte, chunkCount)
	var totalDecompressed int64
	payloadPoolBuf := mapConvertBufferPool.Get().(*bytes.Buffer)
	defer func() {
		if payloadPoolBuf.Cap() <= maxPooledRegionBuffer {
			mapConvertBufferPool.Put(payloadPoolBuf)
		}
	}()
	payloadBuf := payloadPoolBuf.AvailableBuffer()
	var rawReader bytes.Reader
	decompBuf := mapConvertBufferPool.Get().(*bytes.Buffer)
	defer func() {
		if decompBuf.Cap() <= maxPooledRegionBuffer {
			mapConvertBufferPool.Put(decompBuf)
		}
	}()
	for slot := 0; slot < regionSize*regionSize; slot++ {
		entry := binary.BigEndian.Uint32(header[slot*4:])
		if entry == 0 {
			continue
		}
		sector := int64(entry>>8) * sectorSize
		count := int64(entry & 0xFF)
		if count == 0 {
			continue
		}
		var length [4]byte
		if _, err := file.ReadAt(length[:], sector); err != nil {
			return nil, err
		}
		total := int64(binary.BigEndian.Uint32(length[:]))
		if total < 2 || total > count*sectorSize-4 {
			return nil, fmt.Errorf("区域 %s 槽位 %d 长度越界", path, slot)
		}
		if int64(cap(payloadBuf)) < total {
			payloadBuf = make([]byte, total)
		} else {
			payloadBuf = payloadBuf[:total]
		}
		if _, err := file.ReadAt(payloadBuf, sector+4); err != nil {
			return nil, err
		}
		compression := payloadBuf[0]
		raw := payloadBuf[1:]
		limit := int64(maxRegionChunkPayload)
		if remaining := int64(maxRegionTotalPayload) - totalDecompressed; remaining < limit {
			limit = remaining
		}
		var data []byte
		switch compression {
		case 1:
			rawReader.Reset(raw)
			var reader *gzip.Reader
			if pooled := mapConvertGzipReaderPool.Get(); pooled != nil {
				reader = pooled.(*gzip.Reader)
				err = reader.Reset(&rawReader)
			} else {
				reader, err = gzip.NewReader(&rawReader)
			}
			if err != nil {
				return nil, err
			}
			decompBuf.Reset()
			_, err = decompBuf.ReadFrom(io.LimitReader(reader, limit+1))
			closeErr := reader.Close()
			if err == nil {
				mapConvertGzipReaderPool.Put(reader)
				err = closeErr
			}
			if err != nil {
				return nil, err
			}
			data = make([]byte, decompBuf.Len())
			copy(data, decompBuf.Bytes())
		case 2:
			rawReader.Reset(raw)
			var reader io.ReadCloser
			if pooled := mapConvertZlibReaderPool.Get(); pooled != nil {
				reader = pooled.(io.ReadCloser)
				err = reader.(zlib.Resetter).Reset(&rawReader, nil)
			} else {
				reader, err = zlib.NewReader(&rawReader)
			}
			if err != nil {
				return nil, err
			}
			decompBuf.Reset()
			_, err = decompBuf.ReadFrom(io.LimitReader(reader, limit+1))
			closeErr := reader.Close()
			if err == nil {
				mapConvertZlibReaderPool.Put(reader)
				err = closeErr
			}
			if err != nil {
				return nil, err
			}
			data = make([]byte, decompBuf.Len())
			copy(data, decompBuf.Bytes())
		case 3:
			if int64(len(raw)) > maxRegionChunkPayload {
				return nil, fmt.Errorf("区域 %s 槽位 %d 解压后超过上限 %d 字节", path, slot, maxRegionChunkPayload)
			}
			if totalDecompressed+int64(len(raw)) > maxRegionTotalPayload {
				return nil, fmt.Errorf("区域 %s 解压总大小超过上限 %d 字节", path, maxRegionTotalPayload)
			}
			data = make([]byte, len(raw))
			copy(data, raw)
		default:
			return nil, fmt.Errorf("区域 %s 槽位 %d 压缩类型 %d 不受支持", path, slot, compression)
		}
		if len(data) > maxRegionChunkPayload {
			return nil, fmt.Errorf("区域 %s 槽位 %d 解压后超过上限 %d 字节", path, slot, maxRegionChunkPayload)
		}
		totalDecompressed += int64(len(data))
		if totalDecompressed > maxRegionTotalPayload {
			return nil, fmt.Errorf("区域 %s 解压总大小超过上限 %d 字节", path, maxRegionTotalPayload)
		}
		result[slot] = data
	}
	return result, nil
}

// writeRegion 写入一个完整区域文件；payloads 是未压缩 NBT/自定义负载。
func writeRegion(path string, payloads map[int][]byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	temp := file.Name()
	if err := file.Chmod(0o644); err != nil {
		_ = file.Close()
		_ = os.Remove(temp)
		return err
	}
	fail := func(err error) error {
		_ = file.Close()
		_ = os.Remove(temp)
		return err
	}
	if err := writeZeroPadding(file, headerSectors*sectorSize); err != nil {
		return fail(err)
	}
	var locations [regionSize * regionSize]uint32
	sectors := uint32(headerSectors)
	slots := make([]int, 0, len(payloads))
	for slot := range payloads {
		slots = append(slots, slot)
	}
	slices.Sort(slots)
	compressBuf := mapConvertBufferPool.Get().(*bytes.Buffer)
	defer func() {
		if compressBuf.Cap() <= maxPooledRegionBuffer {
			mapConvertBufferPool.Put(compressBuf)
		}
	}()
	var chunkHeader [5]byte
	chunkHeader[4] = 2
	for _, slot := range slots {
		compressBuf.Reset()
		if err := zlibCompressInto(compressBuf, payloads[slot]); err != nil {
			return fail(err)
		}
		compressed := compressBuf.Bytes()
		total := 1 + len(compressed)
		sectorCount := (4 + total + sectorSize - 1) / sectorSize
		if sectorCount > 255 {
			return fail(fmt.Errorf("区域槽位 %d 负载过大", slot))
		}
		binary.BigEndian.PutUint32(chunkHeader[:4], uint32(total))
		if _, err := file.Write(chunkHeader[:]); err != nil {
			return fail(err)
		}
		if _, err := file.Write(compressed); err != nil {
			return fail(err)
		}
		if pad := sectorCount*sectorSize - 4 - total; pad > 0 {
			if err := writeZeroPadding(file, pad); err != nil {
				return fail(err)
			}
		}
		locations[slot] = sectors<<8 | uint32(sectorCount)
		sectors += uint32(sectorCount)
	}
	// 回填位置表与时间戳。
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return fail(err)
	}
	var locBytes [regionSize * regionSize * 4]byte
	for i, location := range locations {
		binary.BigEndian.PutUint32(locBytes[i*4:i*4+4], location)
	}
	if _, err := file.Write(locBytes[:]); err != nil {
		return fail(err)
	}
	var timestamps [regionSize * regionSize]byte
	if _, err := file.Write(timestamps[:]); err != nil {
		return fail(err)
	}
	if err := file.Sync(); err != nil {
		return fail(err)
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

const maxPooledRegionBuffer = 1 << 20

var (
	mapConvertBufferPool     = sync.Pool{New: func() any { return bytes.NewBuffer(make([]byte, 0, 8192)) }}
	mapConvertWriterPool     = sync.Pool{New: func() any { return zlib.NewWriter(io.Discard) }}
	mapConvertZlibReaderPool sync.Pool
	mapConvertGzipReaderPool sync.Pool
)

func zlibCompressInto(buffer *bytes.Buffer, data []byte) error {
	writer := mapConvertWriterPool.Get().(*zlib.Writer)
	writer.Reset(buffer)
	_, err := writer.Write(data)
	if err == nil {
		err = writer.Close()
	}
	mapConvertWriterPool.Put(writer)
	return err
}

// zlibCompress 复用压缩器与输出缓冲，批量转换时避免每个区块分配
// zlib.Writer 的窗口/哈希表。
func zlibCompress(data []byte) ([]byte, error) {
	buffer := mapConvertBufferPool.Get().(*bytes.Buffer)
	buffer.Reset()
	err := zlibCompressInto(buffer, data)
	var compressed []byte
	if err == nil {
		compressed = make([]byte, buffer.Len())
		copy(compressed, buffer.Bytes())
	}
	if buffer.Cap() <= maxPooledRegionBuffer {
		mapConvertBufferPool.Put(buffer)
	}
	return compressed, err
}

// listRegions 按区域坐标列出目录中的 r.<x>.<z>.mca。
func listRegions(dir string) ([][2]int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	result := make([][2]int, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "r.") || !strings.HasSuffix(name, ".mca") {
			continue
		}
		coords := name[2 : len(name)-4]
		xs, zs, ok := strings.Cut(coords, ".")
		if !ok || strings.ContainsRune(zs, '.') {
			continue
		}
		x, errX := strconv.Atoi(xs)
		z, errZ := strconv.Atoi(zs)
		if errX == nil && errZ == nil {
			result = append(result, [2]int{x, z})
		}
	}
	slices.SortFunc(result, func(a, b [2]int) int {
		if c := cmp.Compare(a[1], b[1]); c != 0 {
			return c
		}
		return cmp.Compare(a[0], b[0])
	})
	return result, nil
}

func chunkCoords(regionX, regionZ, slot int) (int, int) {
	return regionX*regionSize + slot%regionSize, regionZ*regionSize + slot/regionSize
}

func regionFile(dir string, x, z int) string {
	return filepath.Join(dir, "r."+strconv.Itoa(x)+"."+strconv.Itoa(z)+".mca")
}

var errNoRegion = errors.New("区域目录不存在")
