package ratelimit

import (
	"testing"
	"time"
)

func TestBucketRefills(t *testing.T) {
	now := time.Unix(0, 0)
	l := New(1, 2)
	l.now = func() time.Time { return now }
	if !l.Allow("a") || !l.Allow("a") {
		t.Fatal("burst should allow two calls")
	}
	if l.Allow("a") {
		t.Fatal("third call should be limited")
	}
	now = now.Add(time.Second)
	if !l.Allow("a") {
		t.Fatal("bucket should refill after one second")
	}
	if l.Allow("b") != true {
		t.Fatal("separate keys must not share a bucket")
	}
}
