package usbhid

import (
	"bytes"
	"testing"
)

func TestUnwrap(t *testing.T) {
	ack := []byte{0xC0, 0xC0, 0x04, 0xF1}
	withID := append([]byte{reportID, byte(len(ack))}, ack...)
	withID = append(withID, make([]byte, reportSize-len(withID))...)
	if got, ok := unwrap(withID); !ok || !bytes.Equal(got, ack) {
		t.Fatalf("with report ID: got %x %v", got, ok)
	}
	if got, ok := unwrap(withID[1:]); !ok || !bytes.Equal(got, ack) {
		t.Fatalf("without report ID: got %x %v", got, ok)
	}
	for _, bad := range [][]byte{nil, {reportID}, {reportID, 0}, {reportID, 10, 1, 2}} {
		if _, ok := unwrap(bad); ok {
			t.Errorf("unwrap(%x) accepted a malformed report", bad)
		}
	}
}
