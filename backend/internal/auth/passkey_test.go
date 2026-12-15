package auth

import (
	"errors"
	"testing"
	"time"
)

func TestCeremoniesCapAndExpiry(t *testing.T) {
	c := NewCeremonies()
	for i := 0; i < maxCeremonies; i++ {
		if _, err := c.Put(Ceremony{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Put(Ceremony{}); !errors.Is(err, ErrTooManyCeremonies) {
		t.Fatalf("want ErrTooManyCeremonies, got %v", err)
	}
	for k, v := range c.m {
		v.expires = time.Now().Add(-time.Second)
		c.m[k] = v
	}
	if _, err := c.Put(Ceremony{}); err != nil {
		t.Fatalf("expired entries should be pruned at cap: %v", err)
	}
	if len(c.m) != 1 {
		t.Fatalf("want 1 live entry, got %d", len(c.m))
	}
}
