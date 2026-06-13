package ratelimit

import (
	"testing"
	"time"
)

func TestLimiterAllowsUntilLimit(t *testing.T) {
	limiter := New()
	if !limiter.Allow("127.0.0.1", 2, time.Minute) {
		t.Fatal("first request should be allowed")
	}
	if !limiter.Allow("127.0.0.1", 2, time.Minute) {
		t.Fatal("second request should be allowed")
	}
	if limiter.Allow("127.0.0.1", 2, time.Minute) {
		t.Fatal("third request should be limited")
	}
}

func TestLimiterUnlimitedWhenLimitDisabled(t *testing.T) {
	limiter := New()
	for i := 0; i < 10; i++ {
		if !limiter.Allow("127.0.0.1", 0, time.Minute) {
			t.Fatal("disabled limiter should allow requests")
		}
	}
}
