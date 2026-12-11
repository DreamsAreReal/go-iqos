// Package usbhid is an iqos.Transport over the vendor USB HID interface of IQOS ILUMA devices.
//
// Requests go out as HID report 0x3F with payload [length][frame...]; responses come
// back in the same layout.
//
// The device may NAK an OUT transfer unless an IN transfer is already pending (reported
// for raw USB access in V-VX/iqos PR #5). hidapi covers this: on open it keeps an input
// listener running and queues incoming reports (IOHIDDevice callback on macOS, the kernel
// hidraw buffer on Linux, a reader thread with libusb), so a read is always armed before
// Exchange writes. Exchange then reads queued reports until one answers the request.
package usbhid

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/bearsh/hid"

	iqos "github.com/DreamsAreReal/go-iqos"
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

	deadline := time.Now().Add(t.Timeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	buf := make([]byte, reportSize)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return nil, errors.New("usbhid: no matching response before timeout")
		}
		n, err := t.dev.ReadTimeout(buf, int(left/time.Millisecond)+1)
		if err != nil {
			return nil, fmt.Errorf("usbhid: read: %w", err)
		}
		resp, ok := unwrap(buf[:n])
		if !ok {
			continue
		}
		// Skip stale replies (e.g. to an earlier request that timed out) instead of
		// handing them to the caller as the answer to this one.
		if iqos.Matches(frame, resp) {
			return resp, nil
		}
	}
}

// unwrap strips the report ID and length byte; ok is false for empty or malformed reports.
func unwrap(report []byte) ([]byte, bool) {
	if len(report) == 0 {
		return nil, false
	}
	// Some hidapi backends strip the report ID; detect it by the first byte.
	if report[0] == reportID {
		report = report[1:]
	}
	if len(report) < 1 {
		return nil, false
	}
	size := int(report[0])
	if size == 0 || 1+size > len(report) {
		return nil, false
	}
	return append([]byte(nil), report[1:1+size]...), true
}
