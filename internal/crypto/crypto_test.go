package crypto_test

import (
	"strings"
	"testing"

	"control-plane/internal/crypto"
)

func TestAES256GCM_RoundTripAndTamperDetection(t *testing.T) {
	enc := crypto.NewEncryptor("super-secret-master-key-2026")
	orig := map[string]string{
		"smtp_password": "app-password-123",
		"payos_key":     "checksum-xyz",
	}

	ct, err := enc.EncryptMap(orig)
	if err != nil {
		t.Fatalf("EncryptMap failed: %v", err)
	}
	if strings.Contains(ct, "app-password-123") {
		t.Fatal("plaintext leaked in ciphertext")
	}

	dec, err := enc.DecryptMap(ct)
	if err != nil {
		t.Fatalf("DecryptMap failed: %v", err)
	}
	if dec["smtp_password"] != "app-password-123" || dec["payos_key"] != "checksum-xyz" {
		t.Fatalf("decrypted map mismatch: %+v", dec)
	}

	// Wrong key must fail GCM authentication
	wrongEnc := crypto.NewEncryptor("different-master-key")
	if _, err := wrongEnc.DecryptMap(ct); err == nil {
		t.Fatal("expected decryption failure with wrong key")
	}
}

func TestAPIKey_GenerateAndHash(t *testing.T) {
	pt, hash, hint, err := crypto.GenerateAPIKey("sk_live_")
	if err != nil {
		t.Fatalf("GenerateAPIKey failed: %v", err)
	}
	if !strings.HasPrefix(pt, "sk_live_") || !strings.HasPrefix(hint, "sk_live_") {
		t.Fatalf("unexpected prefix: pt=%s hint=%s", pt, hint)
	}
	if crypto.HashAPIKey(pt) != hash {
		t.Fatal("SHA-256 hash verification mismatch")
	}
}
