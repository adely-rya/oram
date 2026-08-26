package encrypt

import (
	"fmt"

	"github.com/XXXX-1/oram/core"
	encryptcore "github.com/XXXX-1/oram/security/encrypt/core"
	"github.com/XXXX-1/oram/storage"
)

const (
	cipherNonceSize = 12
	cipherOverhead  = 16
)

type Ciphertext[T encryptcore.Encryptable] struct {
	Ciphertext []byte
}

func NewCiphertext[T encryptcore.Encryptable](ciphertext []byte) Ciphertext[T] {
	out := make([]byte, len(ciphertext))
	copy(out, ciphertext)

	return Ciphertext[T]{
		Ciphertext: out,
	}
}

func (v Ciphertext[T]) Size() uint64 {
	var plaintext T
	return plaintext.ContentSize() + cipherNonceSize + cipherOverhead
}

func (v Ciphertext[T]) Encode() ([]byte, error) {
	return v.Serialize()
}

func (v Ciphertext[T]) Decode(buf []byte) (storage.FileValue, error) {
	return deserializeCiphertext[T](buf)
}

func (v Ciphertext[T]) Serialize() ([]byte, error) {
	if uint64(len(v.Ciphertext)) != v.Size() {
		return nil, fmt.Errorf(
			"encrypt: ciphertext size mismatch: got=%d, want=%d",
			len(v.Ciphertext),
			v.Size(),
		)
	}

	out := make([]byte, len(v.Ciphertext))
	copy(out, v.Ciphertext)

	return out, nil
}

func (v Ciphertext[T]) Deserialize(buf []byte) (core.Serializable, error) {
	return deserializeCiphertext[T](buf)
}

func deserializeCiphertext[T encryptcore.Encryptable](buf []byte) (Ciphertext[T], error) {
	var zero Ciphertext[T]
	if uint64(len(buf)) != zero.Size() {
		return zero, fmt.Errorf(
			"encrypt: ciphertext size mismatch: got=%d, want=%d",
			len(buf),
			zero.Size(),
		)
	}

	ciphertext := make([]byte, len(buf))
	copy(ciphertext, buf)

	return Ciphertext[T]{
		Ciphertext: ciphertext,
	}, nil
}
