package storage

type Node[Value any, Extension any] struct {
	Value     Value
	Extension Extension
}

func NewNode[Value any, Extension any](value Value, extension Extension) *Node[Value, Extension] {
	return &Node[Value, Extension]{
		Value:     value,
		Extension: extension,
	}
}
