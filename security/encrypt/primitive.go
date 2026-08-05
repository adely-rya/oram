package encrypt

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"

	"github.com/adely-rya/oram/core"
	encryptcore "github.com/adely-rya/oram/security/encrypt/core"
)

type Encryption[T encryptcore.Encryptable, U core.Serializable] interface {
	Enc(T T, additonal []byte) (U, error)
	Dec(U U, additonal []byte) (T, error)
}

type encryption[T encryptcore.Encryptable, U core.Serializable] struct {
	gcm cipher.AEAD
}

func NewEncryption[T encryptcore.Encryptable, U core.Serializable](key []byte) (Encryption[T, U], error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("encrypt: new AES cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("encrypt: new GCM: %w", err)
	}

	return &encryption[T, U]{
		gcm: gcm,
	}, nil
}

func (e *encryption[T, U]) Enc(v T, additonal []byte) (U, error) {
	var zero U

	plain, err := v.Serialize()
	if err != nil {
		return zero, fmt.Errorf("encrypt: serialize: %w", err)
	}

	contentSize := v.ContentSize()
	if uint64(len(plain)) > contentSize {
		return zero, fmt.Errorf(
			"encrypt: plaintext too large: got=%d, max=%d",
			len(plain),
			contentSize,
		)
	}
	padded := make([]byte, contentSize)
	copy(padded, plain)
	plain = padded

	nonce := make([]byte, e.gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return zero, fmt.Errorf("encrypt: generate nonce: %w", err)
	}

	out := make([]byte, 0, len(nonce)+len(plain)+e.gcm.Overhead())
	out = append(out, nonce...)
	out = e.gcm.Seal(out, nonce, plain, additonal)

	deserialized, err := zero.Deserialize(out)
	if err != nil {
		return zero, fmt.Errorf("encrypt: deserialize ciphertext: %w", err)
	}

	typed, ok := deserialized.(U)
	if !ok {
		return zero, fmt.Errorf("encrypt: encrypted value has type %T, want %T", deserialized, zero)
	}

	return typed, nil
}

func (e *encryption[T, U]) Dec(v U, additonal []byte) (T, error) {
	var zero T

	b, err := v.Serialize()
	if err != nil {
		return zero, fmt.Errorf("encrypt: serialize ciphertext: %w", err)
	}

	nonceSize := e.gcm.NonceSize()
	if len(b) < nonceSize {
		return zero, errors.New("encrypt: ciphertext too short")
	}

	nonce := b[:nonceSize]
	ciphertext := b[nonceSize:]

	plain, err := e.gcm.Open(nil, nonce, ciphertext, additonal)
	if err != nil {
		return zero, fmt.Errorf("encrypt: decrypt: %w", err)
	}

	deserialized, err := zero.Deserialize(plain)
	if err != nil {
		return zero, fmt.Errorf("encrypt: deserialize plaintext: %w", err)
	}

	typed, ok := deserialized.(T)
	if !ok {
		return zero, fmt.Errorf("encrypt: decrypted value has type %T, want %T", deserialized, zero)
	}

	return typed, nil
}
