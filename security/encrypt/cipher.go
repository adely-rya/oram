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

type Ciphertext struct {
	Ciphertext []byte
}

func NewCiphertext(ciphertext []byte) Ciphertext {
	out := make([]byte, len(ciphertext))
	copy(out, ciphertext)

	return Ciphertext{
		Ciphertext: out,
	}
}

func (v Ciphertext) Size() uint64 {
	return uint64(basicBucketCipherPayloadSize)
}

func (v Ciphertext) Encode() ([]byte, error) {
	return v.Serialize()
}

func (v Ciphertext) Decode(buf []byte) (storage.FileValue, error) {
	return deserializeCiphertext(buf)
}

func (v Ciphertext) Serialize() ([]byte, error) {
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

func (v Ciphertext) Deserialize(buf []byte) (core.Serializable, error) {
	return deserializeCiphertext(buf)
}

func deserializeCiphertext(buf []byte) (Ciphertext, error) {
	if len(buf) != basicBucketCipherPayloadSize {
		return Ciphertext{}, fmt.Errorf(
			"encrypt: ciphertext size mismatch: got=%d, want=%d",
			len(buf),
			basicBucketCipherPayloadSize,
		)
	}

	ciphertext := make([]byte, len(buf))
	copy(ciphertext, buf)

	return Ciphertext{
		Ciphertext: ciphertext,
	}, nil
}
