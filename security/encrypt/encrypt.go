package encrypt

import (
	"encoding/binary"
	"fmt"

	"github.com/adely-rya/oram/core"
)

type EncryptIO[T Encryptable, U core.Serializable, S core.IO[U]] struct {
	Storage    S
	Encryption Encryption[T, U]
	Flags      []byte
}

func NewEncryptIO[T Encryptable, U core.Serializable, S core.IO[U]](
	storage S,
	encryption Encryption[T, U],
	Flags []byte,
) *EncryptIO[T, U, S] {
	return &EncryptIO[T, U, S]{
		Storage:    storage,
		Encryption: encryption,
		Flags:      Flags,
	}
}

func (storage *EncryptIO[T, U, S]) Size() uint64 {
	return storage.Storage.Size()
}

func (storage *EncryptIO[T, U, S]) Additonal(index uint64) []byte {
	res := make([]byte, 8)
	binary.LittleEndian.PutUint64(res, index)

	res = append(res, storage.Flags...)

	return res

}

func (storage *EncryptIO[T, U, S]) Read(index uint64) (T, error) {
	var zero T

	additonal := storage.Additonal(index)

	cipher, err := storage.Storage.Read(index)
	if err != nil {
		return zero, err
	}

	value, err := storage.Encryption.Dec(cipher, additonal)
	if err != nil {
		return zero, fmt.Errorf("storage: decrypt index %d: %w", index, err)
	}

	return value, nil
}

func (storage *EncryptIO[T, U, S]) Write(value T, index uint64) error {
	additonal := storage.Additonal(index)

	cipher, err := storage.Encryption.Enc(value, additonal)
	if err != nil {
		return fmt.Errorf("storage: encrypt index %d: %w", index, err)
	}

	return storage.Storage.Write(cipher, index)
}

func (storage *EncryptIO[T, U, S]) Init(value T) error {
	for i := uint64(0); i < storage.Size(); i++ {
		if err := storage.Write(value, i); err != nil {
			return err
		}
	}

	return nil
}
