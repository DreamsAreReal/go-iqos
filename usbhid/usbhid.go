// Package usbhid is an iqos.Transport over the vendor USB HID interface of IQOS ILUMA devices.
//
// Requests go out as HID report 0x3F with payload [length][frame...]; responses come
// back in the same layout.
package usbhid

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/bearsh/hid"
)

// USB identifiers of IQOS ILUMA i ONE (Philip Morris Products S.A.).
const (
	VendorID  uint16 = 0x2759
	ProductID uint16 = 0x0003
)

const (
	reportID   = 0x3F
	reportSize = 64
	// maxFrame is the largest frame that fits a single report ([id][len][frame]).
	maxFrame       = reportSize - 2
	defaultTimeout = 1500 * time.Millisecond
	drainTimeout   = 100 * time.Millisecond
)

// ErrNotFound means no IQOS device is attached over USB.
var ErrNotFound = errors.New("usbhid: IQOS device not found on USB")

// Transport is a USB HID connection to one device. It is safe for concurrent use.
type Transport struct {
	mu      sync.Mutex
	dev     *hid.Device
	Timeout time.Duration
}

// Open connects to the first attached IQOS device.
func Open() (*Transport, error) {
	infos := hid.Enumerate(VendorID, ProductID)
	if len(infos) == 0 {
		return nil, ErrNotFound
	}
	dev, err := infos[0].Open()
	if err != nil {
		return nil, fmt.Errorf("usbhid: open: %w", err)
	}
	t := &Transport{dev: dev, Timeout: defaultTimeout}
	t.drain()
	return t, nil
}

// Close releases the device.
func (t *Transport) Close() error { return t.dev.Close() }

func (t *Transport) drain() {
	buf := make([]byte, reportSize)
	for {
		n, err := t.dev.ReadTimeout(buf, int(drainTimeout/time.Millisecond))
		if err != nil || n == 0 {
			return
		}
	}
}

// Exchange writes one frame and returns the next response frame.
func (t *Transport) Exchange(ctx context.Context, frame []byte) ([]byte, error) {
	if len(frame) > maxFrame {
		return nil, fmt.Errorf("usbhid: frame of %d bytes exceeds %d", len(frame), maxFrame)
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	report := make([]byte, reportSize)
	report[0], report[1] = reportID, byte(len(frame))
	copy(report[2:], frame)
	if _, err := t.dev.Write(report); err != nil {
		return nil, fmt.Errorf("usbhid: write: %w", err)
	}

	timeout := t.Timeout
	if dl, ok := ctx.Deadline(); ok && time.Until(dl) < timeout {
		timeout = time.Until(dl)
	}
	buf := make([]byte, reportSize)
	n, err := t.dev.ReadTimeout(buf, int(timeout/time.Millisecond))
	if err != nil {
		return nil, fmt.Errorf("usbhid: read: %w", err)
	}
	if n < 2 {
		return nil, errors.New("usbhid: no response")
	}
	// Some hidapi backends strip the report ID; detect by the length byte position.
	if buf[0] != reportID {
		copy(buf[1:], buf[:n])
		buf[0] = reportID
		n++
	}
	size := int(buf[1])
	if 2+size > n {
		return nil, fmt.Errorf("usbhid: response length %d exceeds report", size)
	}
	return append([]byte(nil), buf[2:2+size]...), nil
}
