//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"gmcs/internal/protocol"
)

// sessionOutput 把网络写从 Tick/读循环中分离出来：调用方只把已构造的
// 完整帧放入有界队列，由每个会话自己的 writer goroutine 负责 Write/Flush。
// 慢客户端只会占住自己的 writer，绝不会在网络写期间持有会影响 Tick 或
// 其他会话的锁；队列满或写超时则关闭该连接。
const (
	sessionOutputQueueSize = 1024
	// sessionWriteTimeout 是单次底层写/Flush 的截止时间。大帧可能在
	// bufio.Writer.Write 内部提前触发网络写，所以截止时间必须在写入前设置。
	sessionWriteTimeout = 5 * time.Second
	sessionOutputBatch  = 256
)

var errSessionOutputClosed = errors.New("session output closed")

type outboundMessage struct {
	frame      []byte
	closeAfter bool
}

type sessionOutput struct {
	session  *session
	messages chan outboundMessage
	stop     chan struct{}
	done     chan struct{}
	stopOnce sync.Once
	closed   atomic.Bool
	closing  atomic.Bool
}

// startOutput 在进入 Play 阶段时启动异步写循环。此前登录/配置阶段仍使用
// 同步写，以保证握手阶段的错误能立即返回。
func (s *session) startOutput() bool {
	if s.output != nil {
		return true
	}
	if s.conn == nil || s.writer == nil {
		return false
	}
	// 登录/配置阶段可能还有缓冲数据；先同步刷出，之后 writer goroutine
	// 独占 s.writer。
	if s.buffered != nil {
		_ = s.setWriteDeadline()
		if err := s.buffered.Flush(); err != nil {
			_ = s.conn.Close()
			return false
		}
	}
	out := &sessionOutput{
		session:  s,
		messages: make(chan outboundMessage, sessionOutputQueueSize),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	s.output = out
	go out.loop()
	return true
}

func (o *sessionOutput) loop() {
	defer close(o.done)
	// 复用批次切片，避免每个网络批次分配一次；batch 只在本次循环写入完成
	// 前持有帧引用，Flush 后即可安全覆盖。
	batch := make([]outboundMessage, 0, sessionOutputBatch)
	for {
		select {
		case <-o.stop:
			return
		case message := <-o.messages:
			batch = append(batch[:0], message)
			// 同一批次合并最多 sessionOutputBatch 帧，减少 Flush 次数；
			// 不阻塞在空队列上。
		drain:
			for len(batch) < sessionOutputBatch {
				select {
				case next := <-o.messages:
					batch = append(batch, next)
				default:
					break drain
				}
			}
			if err := o.session.setWriteDeadline(); err != nil {
				_ = o.session.conn.Close()
				return
			}
			closeAfter := false
			for _, item := range batch {
				if len(item.frame) > 0 {
					// 直接写入会话已有的 writer（可能包裹加密流和 bufio）：
					// 不能在这里再套一层 bufio，否则外层 Flush 只会写进内层
					// 缓冲区，数据不会到达连接。
					if _, err := o.session.writer.Write(item.frame); err != nil {
						_ = o.session.conn.Close()
						return
					}
				}
				if item.closeAfter {
					closeAfter = true
				}
			}
			if o.session.buffered != nil {
				if err := o.session.buffered.Flush(); err != nil {
					_ = o.session.conn.Close()
					return
				}
			}
			if closeAfter {
				_ = o.session.conn.Close()
				return
			}
		}
	}
}

func (s *session) setWriteDeadline() error {
	if s.conn == nil {
		return net.ErrClosed
	}
	return s.conn.SetWriteDeadline(time.Now().Add(sessionWriteTimeout))
}

// enqueue 非阻塞入队；队列满说明客户端长期不读，立即断开而不是阻塞 Tick。
func (o *sessionOutput) enqueue(frame []byte) error {
	if o == nil || o.closed.Load() {
		return errSessionOutputClosed
	}
	select {
	case o.messages <- outboundMessage{frame: frame}:
		return nil
	default:
		o.fail()
		return errSessionOutputClosed
	}
}

func (o *sessionOutput) closeAfter(frame []byte) {
	if o == nil || o.closed.Load() {
		return
	}
	o.closing.Store(true)
	select {
	case o.messages <- outboundMessage{frame: frame, closeAfter: true}:
	default:
		o.fail()
	}
}

func (o *sessionOutput) fail() {
	if o == nil || o.closed.Swap(true) {
		return
	}
	if o.session.conn != nil {
		_ = o.session.conn.Close()
	}
}

// stop 关闭 writer goroutine 并等待其退出；会关闭底层连接以解除阻塞中的写。
func (s *session) stopOutput() {
	out := s.output
	if out == nil {
		return
	}
	// 主动踢出/断连时给 writer 一个很短的排空窗口，让断连包先写出；
	// 超时后仍然强制关闭，绝不无限等待慢客户端。
	if out.closing.Load() {
		select {
		case <-out.done:
			return
		case <-time.After(time.Second):
		}
	}
	out.stopOnce.Do(func() {
		out.closed.Store(true)
		close(out.stop)
		if s.conn != nil {
			_ = s.conn.Close()
		}
	})
	<-out.done
}

// writeOutputFrame 把完整帧放入异步队列；未启动异步写（登录/配置或轻量
// 测试会话）时返回 false，调用方走同步路径。
func (s *session) writeOutputFrame(frame []byte) (handled bool, err error) {
	if s.output == nil {
		return false, nil
	}
	return true, s.output.enqueue(frame)
}

// kickOutput 把断连帧放到队列末尾，由 writer 写完后再关闭连接；若队列
// 已满或 writer 已退出，则立即关闭连接，绝不等待慢客户端。
func (s *session) kickOutput(frame []byte) {
	if s.output == nil {
		return
	}
	s.output.closeAfter(frame)
}

// compressForOutput 在调用方完成压缩，避免 Tick 之外再到 writer 中做 CPU
// 密集工作；返回的帧由队列独占（或来自只读共享缓存）。
func compressForOutput(packet []byte) ([]byte, error) {
	return protocol.CompressPacketFrame(packet, compressionThreshold)
}

// kickWithMessage 发送普通文本断连包。Play 阶段必须走 closeAfter 队列，
// 否则先入队的断连帧会被立即 conn.Close 丢弃。
func (s *session) kickWithMessage(message string) {
	packet := protocol.EncodePlayDisconnect(message)
	if s.output == nil {
		_ = s.writePacket(packet)
		_ = s.conn.Close()
		return
	}
	frame, err := compressForOutput(packet)
	if err != nil {
		_ = s.conn.Close()
		return
	}
	s.kickOutput(frame)
}
