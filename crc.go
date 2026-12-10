package iqos

// CRC8 is CRC-8 with polynomial 0x07, init 0x00, no reflection, no final XOR.
func CRC8(data []byte) byte {
	var c byte
	for _, b := range data {
		c ^= b
		for range 8 {
			if c&0x80 != 0 {
				c = c<<1 ^ 0x07
			} else {
				c <<= 1
			}
		}
	}
	return c
}

// CRC16 is CRC-16 with polynomial 0x755B, init 0x0000, no reflection, no final XOR.
// It is sent on the wire little-endian.
func CRC16(data []byte) uint16 {
	var c uint16
	for _, b := range data {
		c ^= uint16(b) << 8
		for range 8 {
			if c&0x8000 != 0 {
				c = c<<1 ^ 0x755B
			} else {
				c <<= 1
			}
		}
	}
	return c
}
