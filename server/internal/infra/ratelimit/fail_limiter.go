// Package ratelimit 提供基于 Redis 的失败次数限制（登录、订阅密钥等防暴力猜测）。
// Redis 不可用时退化为进程内计数，保证限制始终生效。
package ratelimit

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"time"

	"server/internal/infra/db"
)

// FailLimiter 在 Window 时间窗内，同一标识失败达到 Max 次后判定为被封禁
type FailLimiter struct {
	Prefix string
	Max    int64
	Window time.Duration
}

type memEntry struct {
	count   int64
	tokens  map[string]struct{}
	expires time.Time
}

var (
	memMu    sync.Mutex
	memStore = map[string]*memEntry{}
)

func (l FailLimiter) key(id string) string { return l.Prefix + ":" + id }

func memGet(key string, now time.Time) *memEntry {
	e, ok := memStore[key]
	if !ok || now.After(e.expires) {
		return nil
	}
	return e
}

func memTouch(key string, window time.Duration, now time.Time) *memEntry {
	e := memGet(key, now)
	if e == nil {
		e = &memEntry{tokens: map[string]struct{}{}, expires: now.Add(window)}
		memStore[key] = e
		// 顺带清理过期项，避免内存无限增长
		if len(memStore) > 10000 {
			for k, v := range memStore {
				if now.After(v.expires) {
					delete(memStore, k)
				}
			}
		}
	}
	return e
}

// Blocked 判断标识是否已达到失败上限（按次数计）
func (l FailLimiter) Blocked(id string) bool {
	if db.Rdb != nil {
		n, err := db.Rdb.Get(db.Cxt, l.key(id)).Int64()
		return err == nil && n >= l.Max
	}
	memMu.Lock()
	defer memMu.Unlock()
	e := memGet(l.key(id), time.Now())
	return e != nil && e.count >= l.Max
}

// Fail 记录一次失败
func (l FailLimiter) Fail(id string) {
	if db.Rdb != nil {
		if n, err := db.Rdb.Incr(db.Cxt, l.key(id)).Result(); err == nil && n == 1 {
			db.Rdb.Expire(db.Cxt, l.key(id), l.Window)
		}
		return
	}
	memMu.Lock()
	defer memMu.Unlock()
	memTouch(l.key(id), l.Window, time.Now()).count++
}

// BlockedDistinct 判断标识尝试过的「不同错误值」数量是否已达到上限
func (l FailLimiter) BlockedDistinct(id string) bool {
	if db.Rdb != nil {
		n, err := db.Rdb.SCard(db.Cxt, l.key(id)).Result()
		return err == nil && n >= l.Max
	}
	memMu.Lock()
	defer memMu.Unlock()
	e := memGet(l.key(id), time.Now())
	return e != nil && int64(len(e.tokens)) >= l.Max
}

// FailDistinct 记录一次错误值；同一错误值重复出现只计一次。
// 用于订阅密钥：电视盒子用旧密钥反复轮询不会把整个家庭网络锁死，只有不断换值猜测才会触发。
func (l FailLimiter) FailDistinct(id, value string) {
	sum := sha256.Sum256([]byte(value))
	member := hex.EncodeToString(sum[:8])
	if db.Rdb != nil {
		k := l.key(id)
		if added, err := db.Rdb.SAdd(db.Cxt, k, member).Result(); err == nil && added > 0 {
			db.Rdb.Expire(db.Cxt, k, l.Window)
		}
		return
	}
	memMu.Lock()
	defer memMu.Unlock()
	memTouch(l.key(id), l.Window, time.Now()).tokens[member] = struct{}{}
}

// Reset 清除标识的失败记录
func (l FailLimiter) Reset(id string) {
	if db.Rdb != nil {
		db.Rdb.Del(db.Cxt, l.key(id))
		return
	}
	memMu.Lock()
	defer memMu.Unlock()
	delete(memStore, l.key(id))
}
