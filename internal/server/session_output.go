//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"errors"
	"log/slog"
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
	// 写截止时间最多每秒刷新一次：每次批次都调用 SetWriteDeadline 会产生
	// 一次额外系统调用；正常写操作远快于 5 秒，1 秒内沿用旧截止时间仍然
	// 为慢客户端保留 4–5 秒的硬上限。
	sessionWriteDeadlineRefresh = time.Second
	// 300 名玩家同处 64 格时每 tick 每名观察者约 300 帧位置同步。批次
	// 覆盖整批后一个会话每 tick 只需一次 Write/Flush，避免队列被截成
	// 256+44 两次刷出。
	sessionOutputBatch = 1024
	// 位置广播来自各会话的读循环，到达 writer 的时间分散在整个 tick 内。
	// 只做非阻塞 drain 时每次往往只拿到一帧，300 人同屏会把每会话刷新
	// 放大到数千次/秒。收到首批数据后最多再等 1 ms 聚合同一 tick 的帧；
	// 单个小包最多延迟 1 ms，远小于 50 ms tick，但可把系统调用降低数倍。
	sessionOutputLinger = time.Millisecond
	// sessionOutputOverflowLimit 是突发期间溢出缓冲的消息上限。单 tick 内
	// 大量实体生成/爆炸会向每名附近玩家广播上千帧（Add Entity + 元数据 +
	// 音效/方块更新），正常读取的客户端也可能在写完之前就把 1024 项队列
	// 填满。溢出缓冲让这些突发帧继续排队而不是直接断开连接；超过上限
	// （真正不读数据的客户端）才断开并记录 WARN。
	sessionOutputOverflowLimit = 16384
	// sessionOutputOverflowMaxBytes 是溢出缓冲的总字节上限（32 MiB），
	// 防止慢客户端在大帧（如区块包）突发下按消息数上限造成数 GiB 内存放大。
	sessionOutputOverflowMaxBytes = 32 * 1024 * 1024
)

var errSessionOutputClosed = errors.New("session output closed")

type outboundMessage struct {
	frame      []byte
	pooled     *protocol.PooledFrame
	closeAfter bool
	// coalesce 表示该帧来自实体/玩家位置广播，可以等待一个很短的聚合
	// 窗口后再刷出；聊天、容器、区块等交互帧保持立即写，不引入额外延迟。
	coalesce bool
}

type sessionOutput struct {
	session  *session
	messages chan outboundMessage
	stop     chan struct{}
	done     chan struct{}
	stopOnce sync.Once
	closed   atomic.Bool
	closing  atomic.Bool
	// spillMu/spill/spillHead 是主队列满时的有界溢出缓冲。只要溢出缓冲非空，新的
	// 消息就继续追加进它（而不是主队列），writer 先写完主队列再按 FIFO
	// 顺序从 spillHead 处取出溢出缓冲，保证数据包顺序不变并避免每次排空 O(N²) 搬移。
	spillMu      sync.Mutex
	spill        []outboundMessage
	spillHead    int
	spillCount   int
	spillBytes   int
	spillPending atomic.Bool
	// overflowWarned 保证每个会话最多记录一次溢出断开日志（避免高频
	// 重复广播把日志本身变成瓶颈）。
	overflowWarned atomic.Bool
	// deadline 是下一次需要刷新写截止时间的时间点；仅由 writer goroutine
	// 访问，无需同步。
	deadline time.Time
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

func releaseOutboundBatch(batch []outboundMessage) {
	for i := range batch {
		if batch[i].pooled != nil {
			batch[i].pooled.Release()
			batch[i].pooled = nil
		}
		batch[i].frame = nil
	}
}

func (o *sessionOutput) drainAndReleaseRemaining() {
	o.spillMu.Lock()
	o.closed.Store(true)
	for {
		select {
		case msg := <-o.messages:
			if msg.pooled != nil {
				msg.pooled.Release()
			}
		default:
			if len(o.spill) > 0 && o.spillCount > 0 {
				capSpill := len(o.spill)
				for i := 0; i < o.spillCount; i++ {
					idx := (o.spillHead + i) % capSpill
					if o.spill[idx].pooled != nil {
						o.spill[idx].pooled.Release()
						o.spill[idx].pooled = nil
					}
					o.spill[idx].frame = nil
				}
			}
			o.spillHead = 0
			o.spillCount = 0
			o.spillBytes = 0
			o.spillPending.Store(false)
			o.spillMu.Unlock()
			return
		}
	}
}

func (o *sessionOutput) loop() {
	defer func() {
		o.drainAndReleaseRemaining()
		close(o.done)
	}()
	// 复用批次切片与 writev 向量缓冲，避免每个网络批次分配一次；batch 只在
	// 本次循环写入完成前持有帧引用，Flush 后立即释放池化帧引用。
	batch := make([]outboundMessage, 0, sessionOutputBatch)
	iov := make(net.Buffers, 0, sessionOutputBatch)
	for {
		// 严格 FIFO：主队列中的帧永远先于溢出缓冲入队（enqueueMessage 在
		// spill 非空时只追加到 spill），因此每次循环必须先排空主队列，
		// 再从 spill 取出后续帧。
		batch = batch[:0]
		coalesce := false
		tookFromSpill := false
		select {
		case <-o.stop:
			return
		case message := <-o.messages:
			batch = append(batch, message)
			coalesce = message.coalesce
		default:
			if batch = o.appendSpill(batch, sessionOutputBatch); len(batch) > 0 {
				coalesce = batch[0].coalesce
				tookFromSpill = true
			} else {
				select {
				case <-o.stop:
					return
				case message := <-o.messages:
					batch = append(batch, message)
					coalesce = message.coalesce
				}
			}
		}
		{
			// 同一批次合并最多 sessionOutputBatch 帧，减少 Flush 次数。
			// 仅当本批未从 spill 取帧时继续 drain 主队列（若已取 spill，
			// 主队列已经排空，后续帧只能继续从 spill 取）。
			if !tookFromSpill {
			drain:
				for len(batch) < sessionOutputBatch {
					select {
					case next := <-o.messages:
						batch = append(batch, next)
						coalesce = coalesce || next.coalesce
					default:
						break drain
					}
				}
			}
			closeAfter := false
			for _, item := range batch {
				if item.closeAfter {
					closeAfter = true
					break
				}
			}
			if len(batch) < sessionOutputBatch && coalesce && !closeAfter && !o.spillPending.Load() {
				// 固定短睡眠比每次批次都进入带 timer 的 select 更便宜；
				// 睡眠期间到达的帧留在有界队列里，醒来后一次 drain。
				time.Sleep(sessionOutputLinger)
				select {
				case <-o.stop:
					releaseOutboundBatch(batch)
					return
				default:
				}
			linger:
				for len(batch) < sessionOutputBatch {
					select {
					case next := <-o.messages:
						batch = append(batch, next)
						if next.closeAfter {
							closeAfter = true
							break linger
						}
					default:
						break linger
					}
				}
			}
			if len(batch) < sessionOutputBatch && len(o.messages) == 0 {
				before := len(batch)
				batch = o.appendSpill(batch, sessionOutputBatch-len(batch))
				for _, item := range batch[before:] {
					if item.closeAfter {
						closeAfter = true
						break
					}
				}
			}
			if err := o.refreshWriteDeadline(); err != nil {
				releaseOutboundBatch(batch)
				if o.session.conn != nil {
					_ = o.session.conn.Close()
				}
				return
			}
			totalBytes := 0
			for _, item := range batch {
				totalBytes += len(item.frame)
				if item.closeAfter {
					closeAfter = true
				}
			}
			// 同步路径（测试/登录阶段）可能与 writer goroutine 并发替换或
			// 写入 writer；整批写入期间持有 writeMu，保证 writer 读写无竞态。
			o.session.writeMu.Lock()
			var writeErr error
			if o.session.buffered != nil && o.session.writer == o.session.buffered &&
				o.session.conn != nil && len(batch) > 1 && totalBytes > sessionWriteBufferSize {
				// 未加密大批量发送走 writev（net.Buffers），绕过 32 KiB bufio
				// 分段拷贝与多次 write 系统调用。
				if o.session.buffered.Buffered() > 0 {
					writeErr = o.session.buffered.Flush()
				}
				if writeErr == nil {
					iov = iov[:0]
					for _, item := range batch {
						if len(item.frame) > 0 {
							iov = append(iov, item.frame)
						}
					}
					iovLen := len(iov)
					if iovLen > 0 {
						bufs := iov
						_, writeErr = bufs.WriteTo(o.session.conn)
						clear(iov[:iovLen])
					}
				}
			} else {
				for _, item := range batch {
					if len(item.frame) > 0 {
						if o.session.writer == nil {
							writeErr = net.ErrClosed
							break
						}
						// 直接写入会话已有的 writer（可能包裹加密流和 bufio）：
						// 不能在这里再套一层 bufio，否则外层 Flush 只会写进内层
						// 缓冲区，数据不会到达连接。
						if _, writeErr = o.session.writer.Write(item.frame); writeErr != nil {
							break
						}
					}
				}
				if writeErr == nil && o.session.buffered != nil {
					writeErr = o.session.buffered.Flush()
				}
			}
			o.session.writeMu.Unlock()
			releaseOutboundBatch(batch)
			if writeErr != nil {
				if o.session.conn != nil {
					_ = o.session.conn.Close()
				}
				return
			}
			if closeAfter {
				closeConnAfterFlush(o.session.conn)
				return
			}
		}
	}
}

// refreshWriteDeadline 按秒级粒度刷新底层写截止时间，减少高频小批次下
// SetWriteDeadline 的系统调用次数。实际写超时仍由 sessionWriteTimeout
// 限制；这里只把刷新前的剩余时间从 5 秒放宽到至少 4 秒。
func (o *sessionOutput) refreshWriteDeadline() error {
	now := time.Now()
	if !o.deadline.IsZero() && now.Before(o.deadline) {
		return nil
	}
	if err := o.session.setWriteDeadline(); err != nil {
		return err
	}
	o.deadline = now.Add(sessionWriteDeadlineRefresh)
	return nil
}

func (s *session) setWriteDeadline() error {
	if s.conn == nil {
		return net.ErrClosed
	}
	return s.conn.SetWriteDeadline(time.Now().Add(sessionWriteTimeout))
}

// enqueue 非阻塞入队；队列满时先进入有界溢出缓冲，超过上限才断开。
func (o *sessionOutput) enqueue(frame []byte) error {
	return o.enqueueMessage(outboundMessage{frame: frame})
}

// enqueuePooled 入队零拷贝池化帧；接管调用方传入的 1 次引用，入队失败时立即释放。
func (o *sessionOutput) enqueuePooled(pf *protocol.PooledFrame) error {
	if pf == nil {
		return nil
	}
	return o.enqueueMessage(outboundMessage{frame: pf.Bytes(), pooled: pf})
}

// enqueueCoalesced 入队一个可聚合的广播帧（实体位置等）。写循环会在
// 1 ms 窗口内收集同批帧，减少高频广播的系统调用；非广播帧仍由 enqueue
// 立即刷出。
func (o *sessionOutput) enqueueCoalesced(frame []byte) error {
	return o.enqueueMessage(outboundMessage{frame: frame, coalesce: true})
}

// enqueuePooledCoalesced 入队一个可聚合的零拷贝池化广播帧；接管调用方传入的 1 次引用。
func (o *sessionOutput) enqueuePooledCoalesced(pf *protocol.PooledFrame) error {
	if pf == nil {
		return nil
	}
	return o.enqueueMessage(outboundMessage{frame: pf.Bytes(), pooled: pf, coalesce: true})
}

// enqueueMessage 非阻塞入队。正常路径只写入无锁 channel；队列满时转入
// 溢出缓冲（保持 FIFO），溢出缓冲也满才是真正的慢客户端。
func (o *sessionOutput) enqueueMessage(message outboundMessage) error {
	if o == nil {
		if message.pooled != nil {
			message.pooled.Release()
		}
		return errSessionOutputClosed
	}
	// 持 spillMu 串行化 closed 判定、主队列非阻塞发送与 spill 追加，
	// 消除主队列与 spill 之间的乱序窗口以及关闭后的 PooledFrame 泄漏。
	o.spillMu.Lock()
	if o.closed.Load() {
		o.spillMu.Unlock()
		if message.pooled != nil {
			message.pooled.Release()
		}
		return errSessionOutputClosed
	}
	if o.spillCount == 0 {
		select {
		case o.messages <- message:
			o.spillMu.Unlock()
			return nil
		default:
		}
	}
	if o.spillCount >= sessionOutputOverflowLimit || o.spillBytes+len(message.frame) > sessionOutputOverflowMaxBytes {
		o.spillMu.Unlock()
		if message.pooled != nil {
			message.pooled.Release()
		}
		o.fail("发送队列与溢出缓冲均已满（客户端长期不读取数据）")
		return errSessionOutputClosed
	}
	o.pushSpillLocked(message)
	o.spillPending.Store(true)
	o.spillMu.Unlock()
	return nil
}

func (o *sessionOutput) pushSpillLocked(message outboundMessage) {
	if o.spillCount == len(o.spill) {
		newCap := len(o.spill) * 2
		if newCap < 256 {
			newCap = 256
		}
		if newCap > sessionOutputOverflowLimit {
			newCap = sessionOutputOverflowLimit
		}
		next := make([]outboundMessage, newCap)
		if o.spillCount > 0 {
			first := copy(next, o.spill[o.spillHead:])
			if first < o.spillCount {
				copy(next[first:], o.spill[:o.spillCount-first])
			}
		}
		o.spill = next
		o.spillHead = 0
	}
	tail := (o.spillHead + o.spillCount) % len(o.spill)
	o.spill[tail] = message
	o.spillCount++
	o.spillBytes += len(message.frame)
}

// appendSpill 从溢出缓冲取出最多 n 条消息（FIFO），追加到调用方提供的
// dst 切片并返回；采用环形游标消除 O(n) 前移拷贝，并复用 loop 的批次缓冲。
func (o *sessionOutput) appendSpill(dst []outboundMessage, n int) []outboundMessage {
	if n <= 0 || !o.spillPending.Load() {
		return dst
	}
	o.spillMu.Lock()
	if o.spillCount == 0 {
		o.spillBytes = 0
		o.spillPending.Store(false)
		o.spillMu.Unlock()
		return dst
	}
	if n > o.spillCount {
		n = o.spillCount
	}
	capSpill := len(o.spill)
	first := capSpill - o.spillHead
	if first > n {
		first = n
	}
	for i := o.spillHead; i < o.spillHead+first; i++ {
		o.spillBytes -= len(o.spill[i].frame)
	}
	dst = append(dst, o.spill[o.spillHead:o.spillHead+first]...)
	clear(o.spill[o.spillHead : o.spillHead+first])
	if first < n {
		rest := n - first
		for i := 0; i < rest; i++ {
			o.spillBytes -= len(o.spill[i].frame)
		}
		dst = append(dst, o.spill[:rest]...)
		clear(o.spill[:rest])
	}
	o.spillHead = (o.spillHead + n) % capSpill
	o.spillCount -= n
	if o.spillCount == 0 {
		o.spillHead = 0
		o.spillBytes = 0
		o.spillPending.Store(false)
	} else if o.spillBytes < 0 {
		o.spillBytes = 0
	}
	o.spillMu.Unlock()
	return dst
}

func (o *sessionOutput) closeAfter(frame []byte) {
	if o == nil || o.closed.Load() {
		return
	}
	o.closing.Store(true)
	// 与其他帧走同一 FIFO/溢出队列：队列满时断连帧不能越过已有帧，
	// 也不会因为主队列瞬时满而直接关闭连接丢掉断连包。
	if err := o.enqueueMessage(outboundMessage{frame: frame, closeAfter: true}); err != nil {
		o.fail("断连帧无法入队（发送队列已满）")
	}
}

// closeConnAfterFlush 在断连帧已写入并 Flush 后关闭连接。Windows 上立即
// closesocket 且套接字仍有未读入站数据时可能发送 RST，导致客户端还没读完
// 断连包就收到 connection forcibly closed；先半关闭写方向（FIN），留短暂
// 窗口让对端读取完断连帧，再关闭完整连接。
func closeConnAfterFlush(conn net.Conn) {
	if conn == nil {
		return
	}
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.CloseWrite()
		time.Sleep(50 * time.Millisecond)
	}
	_ = conn.Close()
}

// takeSpill 是测试与调试使用的包装：返回独立切片，避免共享溢出缓冲。
func (o *sessionOutput) takeSpill(n int) []outboundMessage {
	return o.appendSpill(nil, n)
}

// fail 因发送队列/溢出缓冲溢出而断开连接，并记录一次 WARN 让服主能定位
// “为什么玩家被踢”。没有连接的测试会话只标记关闭。
func (o *sessionOutput) fail(reason string) {
	if o == nil {
		return
	}
	o.spillMu.Lock()
	alreadyClosed := o.closed.Swap(true)
	o.spillMu.Unlock()
	if alreadyClosed {
		return
	}
	if o.session != nil && o.session.conn != nil {
		if !o.overflowWarned.Swap(true) {
			slog.Warn("断开玩家连接：发送队列溢出",
				"name", o.session.name, "reason", reason,
				"queue", sessionOutputQueueSize, "spill_limit", sessionOutputOverflowLimit)
		}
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
		out.spillMu.Lock()
		out.closed.Store(true)
		out.spillMu.Unlock()
		close(out.stop)
		if s.conn != nil {
			_ = s.conn.Close()
		}
	})
	<-out.done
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
	if s == nil {
		return
	}
	packet := protocol.EncodePlayDisconnect(message)
	if s.output == nil {
		if s.writer != nil {
			_ = s.writePacket(packet)
		}
		if s.conn != nil {
			_ = s.conn.Close()
		}
		return
	}
	frame, err := compressForOutput(packet)
	if err != nil {
		if s.conn != nil {
			_ = s.conn.Close()
		}
		return
	}
	s.kickOutput(frame)
}
