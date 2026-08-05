package encrypt

import (
	"testing"

	"github.com/adely-rya/oram/core"
)

var testKey = []byte("0123456789abcdef0123456789abcdef")

type shortPlaintext struct {
	data [3]byte
}

func (v shortPlaintext) ContentSize() uint64 {
	return 8
}

func (v shortPlaintext) Serialize() ([]byte, error) {
	return append([]byte(nil), v.data[:]...), nil
}

func (v shortPlaintext) Deserialize(buf []byte) (core.Serializable, error) {
	var data [3]byte
	copy(data[:], buf)
	return shortPlaintext{data: data}, nil
}

func TestEncryptionUsesEncryptableContentSize(t *testing.T) {
	enc, err := NewEncryption[shortPlaintext, Ciphertext[shortPlaintext]](testKey)
	if err != nil {
		t.Fatalf("NewEncryption() error = %v", err)
	}

	want := shortPlaintext{data: [3]byte{1, 2, 3}}
	ciphertext, err := enc.Enc(want, nil)
	if err != nil {
		t.Fatalf("Enc() error = %v", err)
	}
	if got, want := len(ciphertext.Ciphertext), 8+cipherNonceSize+cipherOverhead; got != want {
		t.Fatalf("ciphertext size = %d, want %d", got, want)
	}

	got, err := enc.Dec(ciphertext, nil)
	if err != nil {
		t.Fatalf("Dec() error = %v", err)
	}
	if got != want {
		t.Fatalf("Dec() = %v, want %v", got.data, want.data)
	}
}
