// Package iqos talks to IQOS ILUMA devices using the SCP request/response protocol.
//
// A frame is [address][flags][payload...][checksum]. Frames whose flags byte has
// FlagLong set carry a length byte after the flags and end with a CRC-16
// (little-endian); all other frames end with a CRC-8. Checksums cover every byte
// after the address.
package iqos

import (
	"errors"
	"fmt"
)

// Device addresses.
const (
	// AddrDevice addresses the main controller of one-piece devices (ILUMA i ONE).
	AddrDevice byte = 0xC0
	// AddrHolder addresses the holder of two-piece devices. One-piece devices answer it with an error.
	AddrHolder byte = 0xC9
)

// Flag bits of the second frame byte.
const (
	FlagWrite    byte = 0x40
	FlagResponse byte = 0x80
	FlagError    byte = 0x20
	FlagLong     byte = 0x10
)

var (
	// ErrChecksum means a received frame failed checksum validation.
	ErrChecksum = errors.New("iqos: bad frame checksum")
	// ErrShortFrame means a received frame is too short to be valid.
	ErrShortFrame = errors.New("iqos: frame too short")
)

// Encode builds a request frame for addr from body (flags byte first) and appends the checksum.
func Encode(addr byte, body []byte) []byte {
	out := make([]byte, 0, len(body)+3)
	out = append(out, addr)
	out = append(out, body...)
	if len(body) > 0 && body[0]&FlagLong != 0 {
		c := CRC16(body)
		return append(out, byte(c), byte(c>>8))
	}
	return append(out, CRC8(body))
}

// Response is a decoded, checksum-validated frame received from the device.
type Response struct {
	Addr  byte
	Flags byte
	// Cmd is the command/register byte for short frames; zero for long frames.
	Cmd byte
	// Data is the payload without header and checksum.
	Data []byte
}

// IsError reports whether the device flagged the response as an error.
func (r Response) IsError() bool { return r.Flags&FlagError != 0 }

// IsWriteAck reports whether the response acknowledges a write.
func (r Response) IsWriteAck() bool { return r.Flags&FlagWrite != 0 && !r.IsError() }

// Matches reports whether raw response resp answers request req: same address (or an error
// reply, which one-piece devices send from address 0x08), same register for short frames,
// and for long frames a payload that starts with the request arguments.
// Transports use it to skip stale or unrelated reports instead of returning them as the reply.
func Matches(req, resp []byte) bool {
	if len(req) < 4 || len(resp) < 4 {
		return false
	}
	respFlags := resp[1]
	if resp[0] != req[0] && respFlags&FlagError == 0 {
		return false
	}
	if req[1]&FlagLong == 0 {
		return respFlags&FlagLong == 0 && resp[2] == req[2]
	}
	if respFlags&FlagLong == 0 || len(req) < 3+int(req[2]) {
		return false
	}
	args := req[3 : 3+int(req[2])]
	data := resp[3:]
	if len(data) < len(args) {
		return false
	}
	for i, b := range args {
		if data[i] != b {
			return false
		}
	}
	return true
}

// Decode validates the checksum of a raw frame and splits it into parts.
func Decode(raw []byte) (Response, error) {
	if len(raw) < 4 {
		return Response{}, ErrShortFrame
	}
	addr, flags := raw[0], raw[1]
	if flags&FlagLong != 0 {
		if len(raw) < 5 {
			return Response{}, ErrShortFrame
		}
		body := raw[1 : len(raw)-2]
		want := uint16(raw[len(raw)-2]) | uint16(raw[len(raw)-1])<<8
		if CRC16(body) != want {
			return Response{}, ErrChecksum
		}
		n := int(raw[2])
		if 3+n > len(raw)-2 {
			return Response{}, fmt.Errorf("iqos: long frame length %d exceeds frame", n)
		}
		return Response{Addr: addr, Flags: flags, Data: raw[3 : 3+n]}, nil
	}
	body := raw[1 : len(raw)-1]
	if CRC8(body) != raw[len(raw)-1] {
		return Response{}, ErrChecksum
	}
	return Response{Addr: addr, Flags: flags, Cmd: raw[2], Data: raw[3 : len(raw)-1]}, nil
}
