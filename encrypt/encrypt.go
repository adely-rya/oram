package encrypt

import (
	"fmt"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/storage"
)

type EncryptionStorage[T core.Serializable, U core.Serializable, S storage.Storage[U]] struct {
	Storage    S
	Encryption Encryption[T, U]
}

func NewEncryptionStorage[T core.Serializable, U core.Serializable, S storage.Storage[U]](
	storage S,
	encryption Encryption[T, U],
) *EncryptionStorage[T, U, S] {
	return &EncryptionStorage[T, U, S]{
		Storage:    storage,
		Encryption: encryption,
	}
}

func (storage *EncryptionStorage[T, U, S]) Size() uint64 {
	return storage.Storage.Size()
}

func (storage *EncryptionStorage[T, U, S]) Read(index uint64) (T, error) {
	var zero T

	cipher, err := storage.Storage.Read(index)
	if err != nil {
		return zero, err
	}

	value, err := storage.Encryption.Dec(cipher)
	if err != nil {
		return zero, fmt.Errorf("storage: decrypt index %d: %w", index, err)
	}

	return value, nil
}

func (storage *EncryptionStorage[T, U, S]) Write(value T, index uint64) error {
	cipher, err := storage.Encryption.Enc(value)
	if err != nil {
		return fmt.Errorf("storage: encrypt index %d: %w", index, err)
	}

	return storage.Storage.Write(cipher, index)
}

func (storage *EncryptionStorage[T, U, S]) Init(value T) error {
	for i := uint64(0); i < storage.Size(); i++ {
		if err := storage.Write(value, i); err != nil {
			return err
		}
	}

	return nil
}
