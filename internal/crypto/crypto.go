package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
)

// Encryptor performs authenticated AES-256-GCM encryption for sensitive tenant secrets at rest.
type Encryptor struct {
	key []byte // 32 bytes
}

// NewEncryptor derives a 32-byte AES-256 key from the configured master passphrase or 64-char hex key.
func NewEncryptor(masterKey string) *Encryptor {
	if decoded, err := hex.DecodeString(masterKey); err == nil && len(decoded) == 32 {
		return &Encryptor{key: decoded}
	}
	sum := sha256.Sum256([]byte(masterKey))
	return &Encryptor{key: sum[:]}
}

// EncryptMap serializes a secret map to JSON and encrypts it with AES-256-GCM (random 12-byte nonce).
func (e *Encryptor) EncryptMap(secrets map[string]string) (string, error) {
	if len(secrets) == 0 {
		return "", nil
	}
	plaintext, err := json.Marshal(secrets)
	if err != nil {
		return "", err
	}
	return e.Encrypt(plaintext)
}

// DecryptMap decrypts an AES-256-GCM ciphertext back into a map[string]string.
func (e *Encryptor) DecryptMap(encoded string) (map[string]string, error) {
	if encoded == "" {
		return map[string]string{}, nil
	}
	pt, err := e.Decrypt(encoded)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string)
	if err := json.Unmarshal(pt, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (e *Encryptor) Encrypt(plaintext []byte) (string, error) {
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nonce, nonce, plaintext, nil)
	return base64.StdEncoding.EncodeToString(ct), nil
}

func (e *Encryptor) Decrypt(encoded string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("invalid ciphertext encoding: %w", err)
	}
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(raw) < gcm.NonceSize() {
		return nil, fmt.Errorf("ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	pt, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return nil, fmt.Errorf("aes-gcm decryption failed: %w", err)
	}
	return pt, nil
}

// GenerateAPIKey generates a prefixed API key (e.g. `sk_live_<48-hex>`), its SHA-256 hash,
// and a safe display hint (e.g. `sk_live_ab12...ef90`).
func GenerateAPIKey(prefix string) (plaintext, hashHex, hint string, err error) {
	buf := make([]byte, 24)
	if _, err = io.ReadFull(rand.Reader, buf); err != nil {
		return "", "", "", err
	}
	secret := hex.EncodeToString(buf)
	plaintext = prefix + secret
	hashHex = HashAPIKey(plaintext)
	hint = prefix + secret[:4] + "••••" + secret[len(secret)-4:]
	return plaintext, hashHex, hint, nil
}

// HashAPIKey computes the SHA-256 hex digest stored in `svc_control_plane.api_keys`.
func HashAPIKey(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

// NewUUID generates a RFC 4122 v4 UUID using crypto/rand.
func NewUUID() string {
	var b [16]byte
	_, _ = io.ReadFull(rand.Reader, b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
