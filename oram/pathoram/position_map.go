package pathoram

import (
	positionmap "github.com/adely-rya/oram/oram/pathoram/positionmap"
	ct_positionmap "github.com/adely-rya/oram/oram/pathoram/positionmap/constant-time"
	nda_positonmap "github.com/adely-rya/oram/oram/pathoram/positionmap/no-depend-access"
)

type OptionPositionMap[P positionmap.PositionMap] func(_ uint64) P

func OptionCTPositionMap(_ uint64) *ct_positionmap.PositionMap {
	return ct_positionmap.New()
}

func OptionNDAPositionMap(n uint64) *nda_positonmap.PositionMap {
	return nda_positonmap.New(int(n))
}
