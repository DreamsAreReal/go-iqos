package iqos

import (
	"bytes"
	"fmt"
)

// Registers and request bodies (flags byte first, checksum excluded).
const (
	regSerial  byte = 0x03
	regLock    byte = 0x04
	regBattery byte = 0x21
)

var (
	lockedValue   = []byte{0x02, 0xFF, 0x00, 0x00}
	unlockedValue = []byte{0x00, 0x00, 0x00, 0x00}
	// telemetryBody requests the usage counters block (long frame, 2-byte argument 0x0101).
	telemetryBody = []byte{FlagLong, 0x02, 0x01, 0x01}
)

func readBody(reg byte) []byte { return []byte{0x00, reg} }

func writeLockBody(locked bool) []byte {
	v := unlockedValue
	if locked {
		v = lockedValue
	}
	// The low nibble of a write's flags byte carries the value length (0x44 = write, 4 bytes).
	return append([]byte{FlagWrite | byte(len(v)), regLock}, v...)
}

// LockState is the decoded lock register.
type LockState struct {
	Locked bool
	Raw    []byte
}

func parseLock(r Response) (LockState, error) {
	if r.IsError() || r.Cmd != regLock || len(r.Data) != 4 {
		return LockState{}, fmt.Errorf("iqos: unexpected lock register reply %x", r.Data)
	}
	switch {
	case bytes.Equal(r.Data, unlockedValue):
		return LockState{Locked: false, Raw: r.Data}, nil
	case bytes.Equal(r.Data, lockedValue):
		return LockState{Locked: true, Raw: r.Data}, nil
	default:
		// Unknown non-zero value: treat as locked so callers never assume the device is free.
		return LockState{Locked: true, Raw: r.Data}, nil
	}
}

// Counters are lifetime usage counters stored on the device.
//
// Meaning was established on an ILUMA i ONE by observing deltas:
// a blocked attempt changes Attempts by +1 and Sticks by 0; a stick that started
// heating (aborted or fully used) changes both Sticks and Attempts by +1.
type Counters struct {
	// Sticks counts experiences where heating actually started.
	Sticks int
	// Attempts grows by 1 on every start attempt, including ones rejected while locked.
	// Its absolute value is lower than Sticks on a real device (47 vs 130), so it was reset
	// or started counting later: compare deltas between two reads, never Attempts-Sticks.
	Attempts int
	// Events grows by 2-3 per interaction; exact meaning unknown.
	Events int
	// Raw maps block index to value for every block returned, including unknown ones.
	Raw map[byte]int
}

// BlockedSince returns how many start attempts since prev did not heat a stick.
func (c Counters) BlockedSince(prev Counters) int {
	return (c.Attempts - prev.Attempts) - (c.Sticks - prev.Sticks)
}

const telemetryBlockSize = 8

func parseCounters(r Response) (Counters, error) {
	d := r.Data
	if r.IsError() || len(d) < 2 || d[0] != 0x01 || d[1] != 0x01 {
		return Counters{}, fmt.Errorf("iqos: unexpected telemetry reply %x", d)
	}
	blocks := d[2:]
	if len(blocks)%telemetryBlockSize != 0 {
		return Counters{}, fmt.Errorf("iqos: telemetry payload of %d bytes is not a multiple of %d", len(blocks), telemetryBlockSize)
	}
	c := Counters{Raw: map[byte]int{}}
	for i := 0; i < len(blocks); i += telemetryBlockSize {
		b := blocks[i : i+telemetryBlockSize]
		c.Raw[b[0]] = int(b[4]) | int(b[5])<<8
	}
	c.Sticks, c.Attempts, c.Events = c.Raw[0], c.Raw[1], c.Raw[2]
	return c, nil
}
