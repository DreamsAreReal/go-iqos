package iqos

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

// Frames below were captured from a real IQOS ILUMA i ONE (M0033) over USB on 2026-12-11.

func h(s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		panic(err)
	}
	return b
}

func TestEncodeKnownRequests(t *testing.T) {
	cases := []struct {
		addr byte
		body []byte
		want string
	}{
		{AddrDevice, readBody(regLock), "c0 00 04 1c"},
		{AddrDevice, readBody(regSerial), "c0 00 03 09"},
		{AddrDevice, readBody(regBattery), "c0 00 21 e7"},
		{AddrDevice, writeLockBody(true), "c0 44 04 02 ff 00 00 5a"},
		{AddrDevice, writeLockBody(false), "c0 44 04 00 00 00 00 5d"},
		{AddrDevice, telemetryBody, "c0 10 02 01 01 75 d6"},
		{AddrHolder, telemetryBody, "c9 10 02 01 01 75 d6"},
		{AddrDevice, []byte{0x10, 0x02, 0x00, 0x04}, "c0 10 02 00 04 38 ef"},
	}
	for _, c := range cases {
		if got := Encode(c.addr, c.body); !bytes.Equal(got, h(c.want)) {
			t.Errorf("Encode(%#x, %x) = %x, want %s", c.addr, c.body, got, c.want)
		}
	}
}

func TestDecodeCapturedResponses(t *testing.T) {
	for _, s := range []string{
		"c0 84 04 00 00 00 00 c7",
		"c0 84 04 02 ff 00 00 c0",
		"c0 c0 04 f1",
		"c0 84 21 1b 06 00 00 de",
		"c0 88 03 54 30 4a 46 35 52 42 4a 54 36 50 35 46 42 37",
		"08 a4 04 02 00 00 00 d0",
		"c0 90 0a 00 04 da 07 01 01 ff f2 dd 1f c5 4c",
		"08 b0 04 01 01 02 00 22 2a",
		"c0 90 22 01 01 00 00 00 00 80 00 00 8f 01 00 00 00 2c 00 00 1e 02 00 00 00 8a 00 00 18 03 00 00 00 04 00 00 19 15 6f",
	} {
		if _, err := Decode(h(s)); err != nil {
			t.Errorf("Decode(%s): %v", s, err)
		}
	}
}

func TestDecodeRejectsCorruption(t *testing.T) {
	raw := h("c0 84 04 00 00 00 00 c7")
	raw[4] ^= 0x01
	if _, err := Decode(raw); !errors.Is(err, ErrChecksum) {
		t.Fatalf("want ErrChecksum, got %v", err)
	}
	long := h("c0 90 0a 00 04 da 07 01 01 ff f2 dd 1f c5 4c")
	long[5] ^= 0x01
	if _, err := Decode(long); !errors.Is(err, ErrChecksum) {
		t.Fatalf("want ErrChecksum for long frame, got %v", err)
	}
}

func TestDecodeErrorFrames(t *testing.T) {
	r, err := Decode(h("08 a4 04 02 00 00 00 d0"))
	if err != nil || !r.IsError() {
		t.Fatalf("holder address on one-piece device should be an error reply, got %+v %v", r, err)
	}
	ack, _ := Decode(h("c0 c0 04 f1"))
	if !ack.IsWriteAck() || ack.Cmd != regLock {
		t.Fatalf("write ack not recognised: %+v", ack)
	}
}

func TestParseCounters(t *testing.T) {
	// Snapshots around a blocked attempt, an aborted stick and a full stick.
	snaps := []string{
		"c0 90 22 01 01 00 00 00 00 80 00 00 8f 01 00 00 00 2c 00 00 1e 02 00 00 00 8a 00 00 18 03 00 00 00 04 00 00 19 15 6f",
		"c0 90 22 01 01 00 00 00 00 7f 00 00 8f 01 00 00 00 2a 00 00 1e 02 00 00 00 85 00 00 18 03 00 00 00 04 00 00 19 83 37",
		"c0 90 22 01 01 00 00 00 00 7e 00 00 8f 01 00 00 00 29 00 00 1e 02 00 00 00 82 00 00 18 03 00 00 00 04 00 00 19 d6 b6",
	}
	want := []Counters{{Sticks: 128, Attempts: 44, Events: 138}, {Sticks: 127, Attempts: 42, Events: 133}, {Sticks: 126, Attempts: 41, Events: 130}}
	for i, s := range snaps {
		r, err := Decode(h(s))
		if err != nil {
			t.Fatal(err)
		}
		c, err := parseCounters(r)
		if err != nil {
			t.Fatal(err)
		}
		if c.Sticks != want[i].Sticks || c.Attempts != want[i].Attempts || c.Events != want[i].Events || c.Raw[3] != 4 {
			t.Errorf("snapshot %d: got %+v, want %+v", i, c, want[i])
		}
	}
}

// fakeDevice emulates the lock register using the captured byte-level replies.
type fakeDevice struct {
	locked   bool
	rejectWr bool
	sent     [][]byte
}

func (f *fakeDevice) Exchange(_ context.Context, frame []byte) ([]byte, error) {
	f.sent = append(f.sent, frame)
	switch hex.EncodeToString(frame) {
	case "c000041c":
		if f.locked {
			return h("c0 84 04 02 ff 00 00 c0"), nil
		}
		return h("c0 84 04 00 00 00 00 c7"), nil
	case "c0440402ff00005a":
		if !f.rejectWr {
			f.locked = true
		}
		return h("c0 c0 04 f1"), nil
	case "c04404000000005d":
		if !f.rejectWr {
			f.locked = false
		}
		return h("c0 c0 04 f1"), nil
	case "c0000309":
		return h("c0 88 03 54 30 4a 46 35 52 42 4a 54 36 50 35 46 42 37"), nil
	}
	return nil, errors.New("unexpected frame " + hex.EncodeToString(frame))
}

func TestLockUnlockRoundTrip(t *testing.T) {
	ctx := context.Background()
	f := &fakeDevice{}
	d := New(f)
	if err := d.Lock(ctx); err != nil {
		t.Fatal(err)
	}
	if !f.locked {
		t.Fatal("device not locked")
	}
	if err := d.Unlock(ctx); err != nil {
		t.Fatal(err)
	}
	if f.locked {
		t.Fatal("device still locked")
	}
	if s, err := d.Serial(ctx); err != nil || s != "T0JF5RBJT6P5FB" {
		t.Fatalf("serial %q %v", s, err)
	}
}

func TestLockDetectsIgnoredWrite(t *testing.T) {
	f := &fakeDevice{rejectWr: true}
	if err := New(f).Lock(context.Background()); err == nil {
		t.Fatal("expected read-back mismatch error")
	}
}

func TestBlockedSince(t *testing.T) {
	// Captured: before lock (128/44), after a blocked attempt (128/45), after an aborted stick (129/46).
	start := Counters{Sticks: 128, Attempts: 44}
	blocked := Counters{Sticks: 128, Attempts: 45}
	aborted := Counters{Sticks: 129, Attempts: 46}
	if n := blocked.BlockedSince(start); n != 1 {
		t.Errorf("blocked attempt: got %d, want 1", n)
	}
	if n := aborted.BlockedSince(blocked); n != 0 {
		t.Errorf("aborted stick: got %d, want 0", n)
	}
}

func TestMatches(t *testing.T) {
	cases := []struct {
		req, resp string
		want      bool
	}{
		{"c0 00 04 1c", "c0 84 04 00 00 00 00 c7", true}, // lock read
		{"c0 44 04 02 ff 00 00 5a", "c0 c0 04 f1", true}, // write ack
		{"c0 00 03 09", "c0 88 03 54 30 4a 46 35 52 42 4a 54 36 50 35 46 42 37", true},
		{"c9 00 04 1c", "08 a4 04 02 00 00 00 d0", true},                                // error reply from 0x08
		{"c9 10 02 01 01 75 d6", "08 b0 04 01 01 02 00 22 2a", true},                    // long error reply
		{"c0 10 02 01 01 75 d6", "c0 90 0a 00 04 da 07 01 01 ff f2 dd 1f c5 4c", false}, // clock reply to a counters request
		{"c0 10 02 00 04 38 ef", "c0 90 0a 00 04 da 07 01 01 ff f2 dd 1f c5 4c", true},
		{"c0 00 04 1c", "c0 84 21 1b 06 00 00 de", false}, // stale register 0x21 reply
		{"c0 00 21 e7", "c0 c0 04 f1", false},             // stale write ack
	}
	for _, c := range cases {
		if got := Matches(h(c.req), h(c.resp)); got != c.want {
			t.Errorf("Matches(%s, %s) = %v, want %v", c.req, c.resp, got, c.want)
		}
	}
}
