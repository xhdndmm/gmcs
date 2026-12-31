//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"crypto/cipher"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
)

// EncodeEncryptionRequest 编码 Encryption Request（官名 hello，1.20.5+ 含
// shouldAuthenticate 字段）。
func EncodeEncryptionRequest(serverID string, publicKey, verifyToken []byte, shouldAuthenticate bool) []byte {
	capHint := 1 + 5 + len(serverID) + 5 + len(publicKey) + 5 + len(verifyToken) + 1
	packet := AppendVarInt(make([]byte, 0, capHint), int32(LoginPacketIDEncryptionRequest))
	packet = appendString(packet, serverID)
	packet = appendByteArray(packet, publicKey)
	packet = appendByteArray(packet, verifyToken)
	return AppendBool(packet, shouldAuthenticate)
}

// ParseEncryptionResponse 解析 Encryption Response（官名 key）：
// 共享密钥与验证令牌（均由客户端用服务器公钥加密）。
func ParseEncryptionResponse(packet []byte) (sharedSecret, verifyToken []byte, err error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != LoginServerboundPacketIDEncryptionResponse {
		return nil, nil, fmt.Errorf("invalid encryption response packet")
	}
	sharedSecret, offset, err = readByteArrayAt(packet, offset)
	if err != nil {
		return nil, nil, err
	}
	verifyToken, _, err = readByteArrayAt(packet, offset)
	if err != nil {
		return nil, nil, err
	}
	return sharedSecret, verifyToken, nil
}

// ServerHash 计算原版会话服务器使用的 serverId 哈希：
// SHA-1(serverID + sharedSecret + publicKeyDER)，以十六进制大端有符号整数
// 表示（最高位为 1 时结果带负号前缀）。
func ServerHash(serverID string, sharedSecret, publicKey []byte) string {
	hash := sha1.New()
	if serverID != "" {
		_, _ = io.WriteString(hash, serverID)
	}
	hash.Write(sharedSecret)
	hash.Write(publicKey)
	var digest [sha1.Size]byte
	hash.Sum(digest[:0])

	// 与 Java BigInteger（有符号大端）的十六进制表示一致。
	negative := digest[0]&0x80 != 0
	if negative {
		carry := byte(1)
		for i := len(digest) - 1; i >= 0; i-- {
			v := ^digest[i] + carry
			digest[i] = v
			if v != 0 {
				carry = 0
			}
		}
	}
	var hexBuf [sha1.Size*2 + 1]byte
	hex.Encode(hexBuf[1:], digest[:])
	start := 1
	for start < len(hexBuf)-1 && hexBuf[start] == '0' {
		start++
	}
	if negative {
		start--
		hexBuf[start] = '-'
	}
	return string(hexBuf[start:])
}

// cfb8 实现 Minecraft 使用的 AES/CFB8 流加密
// （标准库 crypto/cipher 只提供 CFB128）。
type cfb8 struct {
	block   cipher.Block
	iv      []byte
	tmp     []byte
	iv16    [16]byte
	tmp16   [16]byte
	win     [16 + 256]byte
	block16 bool
	decrypt bool
}

// NewCFB8Encrypter 返回 AES/CFB8 加密流。
func NewCFB8Encrypter(block cipher.Block, iv []byte) cipher.Stream {
	return newCFB8(block, iv, false)
}

// NewCFB8Decrypter 返回 AES/CFB8 解密流。
func NewCFB8Decrypter(block cipher.Block, iv []byte) cipher.Stream {
	return newCFB8(block, iv, true)
}

func newCFB8(block cipher.Block, iv []byte, decrypt bool) *cfb8 {
	if len(iv) != block.BlockSize() {
		panic("protocol: CFB8 IV length must equal block size")
	}
	c := &cfb8{
		block:   block,
		decrypt: decrypt,
	}
	if len(iv) == 16 {
		c.block16 = true
		copy(c.iv16[:], iv)
	} else {
		c.iv = append([]byte(nil), iv...)
		c.tmp = make([]byte, block.BlockSize())
	}
	return c
}

// XORKeyStream 逐字节异或；每字节后把密文反馈回 IV 尾部。
// 支持 dst 与 src 为同一底层数组（就地加解密）。
func (c *cfb8) XORKeyStream(dst, src []byte) {
	if len(src) == 0 {
		return
	}
	if c.block16 {
		const chunkSize = 256
		win := &c.win
		copy(win[:16], c.iv16[:])
		tmp := c.tmp16[:]
		block := c.block
		off := 0
		for off < len(src) {
			n := len(src) - off
			if n > chunkSize {
				n = chunkSize
			}
			s := src[off : off+n : off+n]
			d := dst[off : off+n : off+n]
			_ = s[n-1]
			_ = d[n-1]
			_ = win[n+15]
			if c.decrypt {
				for i := 0; i < n; i++ {
					in := s[i]
					block.Encrypt(tmp, win[i:i+16])
					d[i] = in ^ tmp[0]
					win[i+16] = in
				}
			} else {
				for i := 0; i < n; i++ {
					block.Encrypt(tmp, win[i:i+16])
					out := s[i] ^ tmp[0]
					d[i] = out
					win[i+16] = out
				}
			}
			copy(win[:16], win[n:n+16])
			off += n
		}
		copy(c.iv16[:], win[:16])
		return
	}
	for i := range src {
		in := src[i]
		c.block.Encrypt(c.tmp, c.iv)
		dst[i] = in ^ c.tmp[0]
		feedback := in
		if !c.decrypt {
			feedback = dst[i]
		}
		copy(c.iv, c.iv[1:])
		c.iv[len(c.iv)-1] = feedback
	}
}

// StreamReader 在读取后对数据应用解密流（用于加密连接）。
type StreamReader struct {
	r      io.Reader
	stream cipher.Stream
}

// NewStreamReader 包装 reader，读取的数据会经 stream 解密。
func NewStreamReader(r io.Reader, stream cipher.Stream) *StreamReader {
	return &StreamReader{r: r, stream: stream}
}

func (s *StreamReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if n > 0 {
		s.stream.XORKeyStream(p[:n], p[:n])
	}
	return n, err
}

// StreamWriter 在写入前对数据应用加密流（用于加密连接）。
type StreamWriter struct {
	w      io.Writer
	stream cipher.Stream
	// scratch 复用加密输出缓冲。writer 由单会话写线程独占；底层
	// bufio/conn 在 Write 返回前会复制数据，因此可以安全复用。避免每个
	// 网络帧都分配一份与帧等长的临时切片。
	scratch []byte
}

// NewStreamWriter 包装 writer，写入的数据会经 stream 加密。
func NewStreamWriter(w io.Writer, stream cipher.Stream) *StreamWriter {
	return &StreamWriter{w: w, stream: stream}
}

func (s *StreamWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if cap(s.scratch) < len(p) {
		newCap := cap(s.scratch) * 2
		if newCap < len(p) {
			newCap = len(p)
		}
		s.scratch = make([]byte, len(p), newCap)
	} else {
		s.scratch = s.scratch[:len(p)]
	}
	buf := s.scratch
	s.stream.XORKeyStream(buf, p)
	written, err := s.w.Write(buf)
	if err == nil && written != len(buf) {
		// 部分写入后流状态已推进，连接无法安全恢复。
		err = io.ErrShortWrite
	}
	return written, err
}

// appendByteArray 追加 VarInt 长度前缀的字节数组。
func appendByteArray(dst, value []byte) []byte {
	dst = AppendVarInt(dst, int32(len(value)))
	return append(dst, value...)
}

// readByteArrayAt 读取 VarInt 长度前缀的字节数组。
func readByteArrayAt(data []byte, offset int) ([]byte, int, error) {
	length, size, err := DecodeVarInt(data[offset:])
	if err != nil {
		return nil, offset, err
	}
	if length < 0 || int(length) > len(data)-offset-size {
		return nil, offset, fmt.Errorf("byte array length out of range")
	}
	start := offset + size
	end := start + int(length)
	return data[start:end], end, nil
}
