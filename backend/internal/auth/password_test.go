package auth

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"
)

func TestPasswordHashVerifyAndRehash(t *testing.T) {
	hash, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected PHC string %q", hash)
	}
	ok, rehash := VerifyPassword("correct horse battery", hash)
	if !ok || rehash {
		t.Fatalf("ok=%v rehash=%v", ok, rehash)
	}
	if ok, _ := VerifyPassword("wrong password entirely", hash); ok {
		t.Fatal("wrong password verified")
	}
}

func TestVerifyPasswordFlagsOutdatedParams(t *testing.T) {
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte("correct horse battery"), salt, 1, 8192, 1, 32)
	old := "$argon2id$v=19$m=8192,t=1,p=1$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(key)
	ok, rehash := VerifyPassword("correct horse battery", old)
	if !ok || !rehash {
		t.Fatalf("ok=%v rehash=%v, want both true", ok, rehash)
	}
}

func TestValidatePasswordCountsRunes(t *testing.T) {
	if ValidatePassword(strings.Repeat("a", 14)) == nil {
		t.Fatal("14 chars accepted")
	}
	if err := ValidatePassword(strings.Repeat("a", 15)); err != nil {
		t.Fatal(err)
	}
	if err := ValidatePassword(strings.Repeat("密", 15)); err != nil { // 45 bytes, 15 runes
		t.Fatal(err)
	}
	if ValidatePassword(strings.Repeat("密", 129)) == nil {
		t.Fatal("129 runes accepted")
	}
	if err := ValidatePassword(strings.Repeat("密", 128)); err != nil {
		t.Fatal(err)
	}
}

func TestLimiterBlocksAfterMaxAndResets(t *testing.T) {
	l := NewLimiter(3, time.Minute)
	for i := 0; i < 2; i++ {
		l.Fail("e", "ip")
	}
	if l.Blocked("e") {
		t.Fatal("blocked too early")
	}
	l.Fail("e", "ip")
	if !l.Blocked("e") || !l.Blocked("ip") {
		t.Fatal("expected block at max")
	}
	l.Reset("e")
	if l.Blocked("e") || !l.Blocked("ip") {
		t.Fatal("reset should clear only the email key")
	}
}

func TestLimiterWindowExpires(t *testing.T) {
	l := NewLimiter(1, 20*time.Millisecond)
	l.Fail("k")
	if !l.Blocked("k") {
		t.Fatal("expected block")
	}
	time.Sleep(30 * time.Millisecond)
	if l.Blocked("k") {
		t.Fatal("window should have expired")
	}
}
