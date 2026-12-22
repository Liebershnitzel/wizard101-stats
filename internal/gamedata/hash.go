package gamedata

import "math/bits"

// stringID reproduces KingsIsle's rotating XOR identifier hash used for C++
// type and class names in serialized object-property data.
func stringID(s string) uint32 {
	var state uint32
	for i := 0; i < len(s); i++ {
		v := uint32(int32(s[i]) - 32)
		state ^= bits.RotateLeft32(v, i*5)
	}
	signed := int64(int32(state))
	if signed < 0 {
		signed = -signed
	}
	return uint32(signed)
}

// djb2a is the non-negative djb2 variant used for member names.
func djb2a(s string) uint32 {
	h := uint32(5381)
	for i := 0; i < len(s); i++ {
		h = h*33 + uint32(s[i])
	}
	return h & 0x7fffffff
}

// propertyHash is the full serialized property identifier: djb2(member) +
// string_id(type), modulo 2^32.
func propertyHash(member, typ string) uint32 {
	return djb2a(member) + stringID(typ)
}

// classHash is the object type identifier used at the start of a serialized
// object. KI type descriptors use their fully qualified C++ spelling.
func classHash(className string) uint32 {
	return stringID("class " + className)
}
