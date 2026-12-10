package iqos

import "fmt"

// The examples below back the worked examples in docs/how-it-works.md; `go test` checks their output.

func ExampleEncode_short() {
	// Read register 0x04 (lock state) on the main controller.
	fmt.Printf("% x\n", Encode(AddrDevice, []byte{0x00, 0x04}))
	// CRC-8 covers the bytes after the address: 00 04.
	fmt.Printf("%02x\n", CRC8([]byte{0x00, 0x04}))
	// Output:
	// c0 00 04 1c
	// 1c
}

func ExampleEncode_write() {
	// Write 4 bytes (02 ff 00 00 = locked) to register 0x04: flags 0x40 | length 4.
	fmt.Printf("% x\n", Encode(AddrDevice, []byte{0x44, 0x04, 0x02, 0xFF, 0x00, 0x00}))
	// Output:
	// c0 44 04 02 ff 00 00 5a
}

func ExampleEncode_long() {
	// Long frame: flags 0x10, length 2, argument 01 01 (usage counters).
	// CRC-16 0x755B over 10 02 01 01 = 0xd675, sent little-endian as 75 d6.
	fmt.Printf("% x\n", Encode(AddrDevice, []byte{0x10, 0x02, 0x01, 0x01}))
	fmt.Printf("%04x\n", CRC16([]byte{0x10, 0x02, 0x01, 0x01}))
	// Output:
	// c0 10 02 01 01 75 d6
	// d675
}

func ExampleDecode_counters() {
	raw := h("c0 90 22 01 01 00 00 00 00 80 00 00 8f 01 00 00 00 2c 00 00 1e 02 00 00 00 8a 00 00 18 03 00 00 00 04 00 00 19 15 6f")
	r, _ := Decode(raw)
	c, _ := parseCounters(r)
	fmt.Println(c.Sticks, c.Attempts, c.Events, c.Raw[3])
	// Output:
	// 128 44 138 4
}

func ExampleDecode_errorReply() {
	// Holder address on a one-piece device: answered from 0x08 with the error flag (0x20) set.
	r, _ := Decode(h("08 a4 04 02 00 00 00 d0"))
	fmt.Printf("addr=%#x error=%v\n", r.Addr, r.IsError())
	// Output:
	// addr=0x8 error=true
}
