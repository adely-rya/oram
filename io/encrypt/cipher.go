package encrypt

import (
	"fmt"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/oram/pathoram"
	"github.com/adely-rya/oram/storage"
)

const (
	basicBucketCipherNonceSize = 12
	basicBucketCipherOverhead  = 16

	basicBucketPlaintextSize = pathoram.BUCKET_SIZE * (16 + core.BasicDataSize)

	basicBucketCipherPayloadSize = basicBucketCipherNonceSize +
		basicBucketPlaintextSize +
		basicBucketCipherOverhead
)

type BasicBucketCipher struct {
	Ciphertext []byte
}

func NewBasicBucketCipher(ciphertext []byte) BasicBucketCipher {
	out := make([]byte, len(ciphertext))
	copy(out, ciphertext)

	return BasicBucketCipher{
		Ciphertext: out,
	}
}

func (v BasicBucketCipher) Size() uint64 {
	return uint64(basicBucketCipherPayloadSize)
}

func (v BasicBucketCipher) Encode() ([]byte, error) {
	return v.Serialize()
}

func (v BasicBucketCipher) Decode(buf []byte) (storage.FileValue, error) {
	return deserializeBasicBucketCipher(buf)
}

func (v BasicBucketCipher) Serialize() ([]byte, error) {
	if len(v.Ciphertext) != basicBucketCipherPayloadSize {
		return nil, fmt.Errorf(
			"encrypt: ciphertext size mismatch: got=%d, want=%d",
			len(v.Ciphertext),
			basicBucketCipherPayloadSize,
		)
	}

	out := make([]byte, len(v.Ciphertext))
	copy(out, v.Ciphertext)

	return out, nil
}

func (v BasicBucketCipher) Deserialize(buf []byte) (core.Serializable, error) {
	return deserializeBasicBucketCipher(buf)
}

func deserializeBasicBucketCipher(buf []byte) (BasicBucketCipher, error) {
	if len(buf) != basicBucketCipherPayloadSize {
		return BasicBucketCipher{}, fmt.Errorf(
			"encrypt: ciphertext size mismatch: got=%d, want=%d",
			len(buf),
			basicBucketCipherPayloadSize,
		)
	}

	ciphertext := make([]byte, len(buf))
	copy(ciphertext, buf)

	return BasicBucketCipher{
		Ciphertext: ciphertext,
	}, nil
}
