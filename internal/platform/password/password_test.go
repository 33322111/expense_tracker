package password

import "testing"

func TestHashAndCheck(t *testing.T) {
	raw := "super-secret-password"

	hash, err := Hash(raw)
	if err != nil {
		t.Fatalf("hash failed: %v", err)
	}
	if hash == raw {
		t.Fatalf("hash should differ from raw password")
	}

	if err := Check(hash, raw); err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if err := Check(hash, "wrong"); err == nil {
		t.Fatalf("check should fail for wrong password")
	}
}
