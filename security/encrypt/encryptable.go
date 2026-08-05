package encrypt

import "github.com/adely-rya/oram/core"

type Encryptable interface {
	core.Serializable
	// ContentSize returns the fixed size of the serialized plaintext.
	ContentSize() uint64
}
