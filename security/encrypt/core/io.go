package core

import "github.com/adely-rya/oram/core"

type EncryptIO[T Encryptable] interface {
	core.IO[T]
}
