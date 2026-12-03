// Package secret encrypts settings at rest with a key derived from a user PIN.
//
// The PIN is never written to disk. Each protected blob records a random salt
// and nonce plus AES-256-GCM ciphertext; the key is PBKDF2-HMAC-SHA256(PIN,
// salt). Without the PIN the ciphertext cannot be opened, so copying the config
// file does not reveal the API key.
//
// This does not protect a secret from a process that can read this process's
// memory while it runs: the key is necessarily present there to call upstream.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
)

const (
	// KDFIterations is the PBKDF2 work factor. High enough to slow offline PIN
	// guessing; tune down only for tests.
	KDFIterations = 210_000
	saltLen       = 16
	keyLen        = 32
)

// ErrBadPIN is returned when decryption fails (wrong PIN or corrupt blob).
var ErrBadPIN = errors.New("secret: wrong PIN or corrupted data")

// Blob is the on-disk JSON shape of an encrypted value.
type Blob struct {
	Salt  string `json:"salt"`
	Nonce string `json:"nonce"`
	Data  string `json:"data"`
	Iter  int    `json:"iter"`
}

// DeriveKey derives a 32-byte key from a PIN and salt using PBKDF2-HMAC-SHA256.
func DeriveKey(pin string, salt []byte, iter int) []byte {
	if iter <= 0 {
		iter = KDFIterations
	}
	key, err := pbkdf2.Key(sha256.New, pin, salt, iter, keyLen)
	if err != nil {
		// Only invalid parameters can reach here; fail closed with zeros so the
		// GCM open still fails rather than proceeding with a bogus key.
		return make([]byte, keyLen)
	}
	return key
}

// Encrypt seals plaintext with a key derived from pin and returns a Blob.
func Encrypt(pin, plaintext string) (*Blob, error) {
	if plaintext == "" {
		return nil, nil
	}
	salt := make([]byte, saltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, err
	}
	key := DeriveKey(pin, salt, KDFIterations)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, []byte(plaintext), nil)
	return &Blob{
		Salt:  base64.StdEncoding.EncodeToString(salt),
		Nonce: base64.StdEncoding.EncodeToString(nonce),
		Data:  base64.StdEncoding.EncodeToString(ct),
		Iter:  KDFIterations,
	}, nil
}

// Decrypt opens a Blob with pin. A wrong PIN yields ErrBadPIN.
func Decrypt(pin string, b *Blob) (string, error) {
	if b == nil || b.Data == "" {
		return "", nil
	}
	salt, err := base64.StdEncoding.DecodeString(b.Salt)
	if err != nil {
		return "", err
	}
	nonce, err := base64.StdEncoding.DecodeString(b.Nonce)
	if err != nil {
		return "", err
	}
	data, err := base64.StdEncoding.DecodeString(b.Data)
	if err != nil {
		return "", err
	}
	key := DeriveKey(pin, salt, b.Iter)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(nonce) != gcm.NonceSize() {
		return "", ErrBadPIN
	}
	plain, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return "", ErrBadPIN
	}
	return string(plain), nil
}

// Verify reports whether pin opens b, without exposing the plaintext.
func Verify(pin string, b *Blob) bool {
	if b == nil || b.Data == "" {
		return true
	}
	_, err := Decrypt(pin, b)
	return err == nil
}
