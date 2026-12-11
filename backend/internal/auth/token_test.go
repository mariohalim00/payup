package auth

import "testing"

func TestNormalizeEmailAcceptsTrimmedCaseInsensitiveAddress(t *testing.T) {
	got, err := NormalizeEmail("  User.Name+trip@Example.com ")
	if err != nil {
		t.Fatal(err)
	}
	if got != "user.name+trip@example.com" {
		t.Fatalf("normalized email = %q", got)
	}
}

func TestNewTokenStoresOnlyOneWayDigest(t *testing.T) {
	token, digest, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if token == "" || digest == "" || token == digest {
		t.Fatal("expected a raw token and a distinct stored digest")
	}
	if HashToken(token) != digest {
		t.Fatal("token digest did not match the stored digest")
	}
}
