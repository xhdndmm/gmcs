//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"cmp"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 本文件实现公网暴露场景下的分级 IP 速率限制器（Token Bucket）：
//   - Stage 1（Handshake/Status）：限制单 IP 每秒握手与 SLP 探测频率，防范连接洪泛；
//   - Stage 2（Login）：对登录请求施加更严格的独立令牌桶，防范暴力登录与认证洪泛；
//   - 内存有界：每个桶表严格限制最大跟踪 IP 数（maxTrackedRateLimitIPs），防止伪造源 IP
//     导致内存无限增长。

const (
	defaultHandshakeBurst  = 120.0
	defaultHandshakePerSec = 60.0
	defaultLoginBurst      = 30.0
	defaultLoginPerSec     = 15.0
	defaultMgmtAuthBurst   = 10.0
	defaultMgmtAuthPerSec  = 0.2
	maxTrackedRateLimitIPs = 16384
	rateLimitEntryTTL      = 2 * time.Minute
)

type ipTokenBucket struct {
	tokens   float64
	lastTime time.Time
}

type ipBucketTable struct {
	mu            sync.Mutex
	burst         float64
	perSec        float64
	perSecPerNano float64
	buckets       map[string]*ipTokenBucket
	r1803Disabled atomic.Bool
	r1803Count    atomic.Int64
}

func newIPBucketTable(burst, perSec float64) *ipBucketTable {
	if !isFiniteFloat64(burst) || !isFiniteFloat64(perSec) || burst < 0 || perSec < 0 {
		burst, perSec = 0, 0
	}
	t := &ipBucketTable{
		burst:         burst,
		perSec:        perSec,
		perSecPerNano: perSec * 1e-9,
		buckets:       make(map[string]*ipTokenBucket, 64),
	}
	t.r1803Disabled.Store(burst <= 0 || perSec <= 0)
	return t
}

func (t *ipBucketTable) configure(burst, perSec float64) {
	if t == nil || !isFiniteFloat64(burst) || !isFiniteFloat64(perSec) || burst < 0 || perSec < 0 {
		return
	}
	t.mu.Lock()
	t.burst = burst
	t.perSec = perSec
	t.perSecPerNano = perSec * 1e-9
	t.r1803Disabled.Store(burst <= 0 || perSec <= 0)
	clear(t.buckets)
	t.r1803Count.Store(0)
	t.mu.Unlock()
}

func (t *ipBucketTable) allow(ip string, now time.Time) bool {
	if ip == "" || t.r1803Disabled.Load() {
		return true
	}
	ip = remoteIPKey(ip)
	t.mu.Lock()
	if t.burst <= 0 || t.perSec <= 0 {
		t.mu.Unlock()
		return true
	}
	b, ok := t.buckets[ip]
	if !ok {
		if len(t.buckets) >= maxTrackedRateLimitIPs {
			t.evictLocked(now)
		}
		t.buckets[ip] = &ipTokenBucket{
			tokens:   t.burst - 1,
			lastTime: now,
		}
		t.r1803Count.Store(int64(len(t.buckets)))
		t.mu.Unlock()
		return true
	}
	if elapsed := now.Sub(b.lastTime); elapsed > 0 {
		b.tokens += float64(elapsed) * t.perSecPerNano
		if b.tokens > t.burst {
			b.tokens = t.burst
		}
		b.lastTime = now
	}
	if b.tokens < 1.0 {
		t.mu.Unlock()
		return false
	}
	b.tokens -= 1.0
	t.mu.Unlock()
	return true
}

func (t *ipBucketTable) evictLocked(now time.Time) {
	cutoff := now.Add(-rateLimitEntryTTL)
	for k, v := range t.buckets {
		if v.lastTime.Before(cutoff) {
			delete(t.buckets, k)
		}
	}
	if len(t.buckets) < maxTrackedRateLimitIPs {
		t.r1803Count.Store(int64(len(t.buckets)))
		return
	}
	// 极端洪泛下若全部条目均未过期，按最久未活跃优先淘汰健康桶（tokens >= 1），
	// 保护已耗尽/锁定中的攻击者 IP 不被随机淘汰绕过限流。
	target := maxTrackedRateLimitIPs / 2
	type cand struct {
		ip       string
		healthy  bool
		lastTime time.Time
	}
	cands := make([]cand, 0, len(t.buckets))
	for k, v := range t.buckets {
		cands = append(cands, cand{ip: k, healthy: v.tokens >= 1.0, lastTime: v.lastTime})
	}
	slices.SortFunc(cands, func(a, b cand) int {
		if a.healthy != b.healthy {
			if a.healthy {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.lastTime.UnixNano(), b.lastTime.UnixNano())
	})
	for _, c := range cands {
		delete(t.buckets, c.ip)
		if len(t.buckets) <= target {
			break
		}
	}
	t.r1803Count.Store(int64(len(t.buckets)))
}

func (t *ipBucketTable) trackedCount() int {
	return int(t.r1803Count.Load())
}

// isDepleted 仅检查该 IP 令牌桶是否已耗尽（不消耗令牌），用于鉴权失败限流判定。
func (t *ipBucketTable) isDepleted(ip string, now time.Time) bool {
	if ip == "" || t.r1803Disabled.Load() || t.r1803Count.Load() == 0 {
		return false
	}
	ip = remoteIPKey(ip)
	t.mu.Lock()
	if t.burst <= 0 || t.perSec <= 0 {
		t.mu.Unlock()
		return false
	}
	b, ok := t.buckets[ip]
	if !ok {
		t.mu.Unlock()
		return false
	}
	if elapsed := now.Sub(b.lastTime); elapsed > 0 {
		b.tokens += float64(elapsed) * t.perSecPerNano
		if b.tokens > t.burst {
			b.tokens = t.burst
		}
		b.lastTime = now
	}
	depleted := b.tokens < 1.0
	t.mu.Unlock()
	return depleted
}

// stagedRateLimiter 管理握手、登录与管理接口鉴权失败三类 IP 令牌桶及拒绝计数。
type stagedRateLimiter struct {
	handshake          *ipBucketTable
	login              *ipBucketTable
	mgmtAuthFail       *ipBucketTable
	rejectedHandshakes atomic.Uint64
	rejectedLogins     atomic.Uint64
	rejectedMgmtAuth   atomic.Uint64
}

func newStagedRateLimiter() *stagedRateLimiter {
	return &stagedRateLimiter{
		handshake:    newIPBucketTable(defaultHandshakeBurst, defaultHandshakePerSec),
		login:        newIPBucketTable(defaultLoginBurst, defaultLoginPerSec),
		mgmtAuthFail: newIPBucketTable(defaultMgmtAuthBurst, defaultMgmtAuthPerSec),
	}
}

func (r *stagedRateLimiter) AllowHandshake(ip string, now time.Time) bool {
	if r == nil {
		return true
	}
	if r.handshake.allow(ip, now) {
		return true
	}
	r.rejectedHandshakes.Add(1)
	return false
}

func (r *stagedRateLimiter) AllowLogin(ip string, now time.Time) bool {
	if r == nil {
		return true
	}
	if r.login.allow(ip, now) {
		return true
	}
	r.rejectedLogins.Add(1)
	return false
}

// SetConnectionRateLimit 动态调整握手与登录两级单 IP 速率限制参数（<=0 表示不限流）。
func (s *Server) SetConnectionRateLimit(handshakeBurst, handshakePerSec, loginBurst, loginPerSec float64) {
	if s.rateLimiter == nil {
		return
	}
	s.rateLimiter.handshake.configure(handshakeBurst, handshakePerSec)
	s.rateLimiter.login.configure(loginBurst, loginPerSec)
}

func remoteIPKey(remoteAddr string) string {
	addr := remoteAddr
	if addr != "" && (addr[0] <= ' ' || addr[len(addr)-1] <= ' ') {
		addr = strings.TrimSpace(addr)
	}
	if addr == "" {
		return ""
	}
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	} else if len(addr) >= 2 && addr[0] == '[' && addr[len(addr)-1] == ']' {
		host = addr[1 : len(addr)-1]
	}
	if strings.Contains(host, ":") {
		if ip := net.ParseIP(host); ip != nil {
			if v4 := ip.To4(); v4 != nil {
				return v4.String()
			}
			return ip.String()
		}
	}
	return host
}

// mgmtAuthAllowed 检查来源 IP 是否因连续管理接口鉴权失败而处于限流状态。
func (s *Server) mgmtAuthAllowed(remoteAddr string) bool {
	if s == nil || s.rateLimiter == nil || s.rateLimiter.mgmtAuthFail == nil {
		return true
	}
	ip := remoteIPKey(remoteAddr)
	if s.rateLimiter.mgmtAuthFail.isDepleted(ip, time.Now()) {
		s.rateLimiter.rejectedMgmtAuth.Add(1)
		return false
	}
	return true
}

// recordMgmtAuthFailure 记录一次管理接口（RCON/WebAdmin/MSMP/Agent API）鉴权失败。
func (s *Server) recordMgmtAuthFailure(remoteAddr string) {
	if s == nil || s.rateLimiter == nil || s.rateLimiter.mgmtAuthFail == nil {
		return
	}
	ip := remoteIPKey(remoteAddr)
	s.rateLimiter.mgmtAuthFail.allow(ip, time.Now())
}
