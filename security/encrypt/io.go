package encrypt

import (
	"fmt"

	"github.com/adely-rya/oram/core"
	encryptcore "github.com/adely-rya/oram/security/encrypt/core"
)

type EncryptIO[T encryptcore.Encryptable, U core.Serializable, S core.IO[U]] struct {
	Storage    S
	Encryption Encryption[T, U]
	Tags       Tags
}

func New[T encryptcore.Encryptable, U core.Serializable, S core.IO[U]](
	storage S,
	encryption Encryption[T, U],
) *EncryptIO[T, U, S] {
	return &EncryptIO[T, U, S]{
		Storage:    storage,
		Encryption: encryption,
		Tags:       DefaultTags(),
	}
}

func (storage *EncryptIO[T, U, S]) Size() uint64 {
	return storage.Storage.Size()
}

func (storage *EncryptIO[T, U, S]) Read(index uint64) (T, error) {
	var zero T

	cipher, err := storage.Storage.Read(index)
	if err != nil {
		return zero, fmt.Errorf("storage: read index %d: %w", index, err)
	}

	tag := storage.Tags.Read(index)

	value, err := storage.Encryption.Dec(cipher, tag)
	if err != nil {
		return zero, fmt.Errorf("storage: decrypt index %d: %w", index, err)
	}

	return value, nil
}

func (storage *EncryptIO[T, U, S]) Write(value T, index uint64) error {
	tag := storage.Tags.Write(index)

	cipher, err := storage.Encryption.Enc(value, tag)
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
