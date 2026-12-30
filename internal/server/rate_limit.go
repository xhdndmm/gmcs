//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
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
	maxTrackedRateLimitIPs = 16384
	rateLimitEntryTTL      = 2 * time.Minute
)

type ipTokenBucket struct {
	tokens   float64
	lastTime time.Time
}

type ipBucketTable struct {
	mu      sync.Mutex
	burst   float64
	perSec  float64
	buckets map[string]*ipTokenBucket
}

func newIPBucketTable(burst, perSec float64) *ipBucketTable {
	return &ipBucketTable{
		burst:   burst,
		perSec:  perSec,
		buckets: make(map[string]*ipTokenBucket, 64),
	}
}

func (t *ipBucketTable) configure(burst, perSec float64) {
	t.mu.Lock()
	t.burst = burst
	t.perSec = perSec
	clear(t.buckets)
	t.mu.Unlock()
}

func (t *ipBucketTable) allow(ip string, now time.Time) bool {
	if ip == "" {
		return true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.burst <= 0 || t.perSec <= 0 {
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
		return true
	}
	if elapsed := now.Sub(b.lastTime).Seconds(); elapsed > 0 {
		b.tokens += elapsed * t.perSec
		if b.tokens > t.burst {
			b.tokens = t.burst
		}
		b.lastTime = now
	}
	if b.tokens < 1.0 {
		return false
	}
	b.tokens -= 1.0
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
		return
	}
	// 极端洪泛下若全部条目均未过期，淘汰一半条目保证内存严格有界。
	target := maxTrackedRateLimitIPs / 2
	for k := range t.buckets {
		delete(t.buckets, k)
		if len(t.buckets) <= target {
			break
		}
	}
}

func (t *ipBucketTable) trackedCount() int {
	t.mu.Lock()
	n := len(t.buckets)
	t.mu.Unlock()
	return n
}

// stagedRateLimiter 管理握手与登录两级 IP 令牌桶及拒绝计数。
type stagedRateLimiter struct {
	handshake          *ipBucketTable
	login              *ipBucketTable
	rejectedHandshakes atomic.Uint64
	rejectedLogins     atomic.Uint64
}

func newStagedRateLimiter() *stagedRateLimiter {
	return &stagedRateLimiter{
		handshake: newIPBucketTable(defaultHandshakeBurst, defaultHandshakePerSec),
		login:     newIPBucketTable(defaultLoginBurst, defaultLoginPerSec),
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
