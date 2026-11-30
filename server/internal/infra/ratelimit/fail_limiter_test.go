package ratelimit

import (
	"fmt"
	"testing"
	"time"

	"server/internal/infra/db"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func withRedis(t *testing.T, enabled bool) {
	t.Helper()
	orig := db.Rdb
	t.Cleanup(func() { db.Rdb = orig })
	if !enabled {
		db.Rdb = nil
		return
	}
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	db.Rdb = client
}

func TestFailLimiter(t *testing.T) {
	for _, useRedis := range []bool{true, false} {
		t.Run(fmt.Sprintf("redis=%v", useRedis), func(t *testing.T) {
			withRedis(t, useRedis)
			l := FailLimiter{Prefix: "test:" + t.Name(), Max: 3, Window: time.Minute}

			for i := 0; i < 2; i++ {
				l.Fail("1.2.3.4")
			}
			if l.Blocked("1.2.3.4") {
				t.Fatalf("should not block before reaching max")
			}
			l.Fail("1.2.3.4")
			if !l.Blocked("1.2.3.4") {
				t.Fatalf("should block at max")
			}
			if l.Blocked("5.6.7.8") {
				t.Fatalf("other ids must not be affected")
			}
			l.Reset("1.2.3.4")
			if l.Blocked("1.2.3.4") {
				t.Fatalf("reset should unblock")
			}

			// 同一错误值反复出现只计一次（旧密钥轮询不应锁死）
			for i := 0; i < 10; i++ {
				l.FailDistinct("tv", "old-key")
			}
			if l.BlockedDistinct("tv") {
				t.Fatalf("repeating the same wrong value must not block")
			}
			l.FailDistinct("tv", "guess-1")
			l.FailDistinct("tv", "guess-2")
			if !l.BlockedDistinct("tv") {
				t.Fatalf("distinct guesses should block at max")
			}
		})
	}
}
