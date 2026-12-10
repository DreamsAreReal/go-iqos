package iqos

import (
	"context"
	"fmt"
)

// Transport sends one request frame and returns the raw response frame.
type Transport interface {
	Exchange(ctx context.Context, frame []byte) ([]byte, error)
}

// Device is a high-level client for one IQOS device.
type Device struct {
	t    Transport
	addr byte
}

// New returns a client that talks to the main controller (AddrDevice) over t.
func New(t Transport) *Device { return &Device{t: t, addr: AddrDevice} }

func (d *Device) request(ctx context.Context, body []byte) (Response, error) {
	raw, err := d.t.Exchange(ctx, Encode(d.addr, body))
	if err != nil {
		return Response{}, err
	}
	r, err := Decode(raw)
	if err != nil {
		return Response{}, fmt.Errorf("%w (frame %x)", err, raw)
	}
	return r, nil
}

// Serial reads the device serial number.
func (d *Device) Serial(ctx context.Context) (string, error) {
	r, err := d.request(ctx, readBody(regSerial))
	if err != nil {
		return "", err
	}
	if r.IsError() || r.Cmd != regSerial {
		return "", fmt.Errorf("iqos: unexpected serial reply %x", r.Data)
	}
	return string(r.Data), nil
}

// LockState reads the lock register.
func (d *Device) LockState(ctx context.Context) (LockState, error) {
	r, err := d.request(ctx, readBody(regLock))
	if err != nil {
		return LockState{}, err
	}
	return parseLock(r)
}

// Counters reads the lifetime usage counters.
func (d *Device) Counters(ctx context.Context) (Counters, error) {
	r, err := d.request(ctx, telemetryBody)
	if err != nil {
		return Counters{}, err
	}
	return parseCounters(r)
}

// BatteryRaw returns the undecoded payload of register 0x21. Its meaning is not established.
func (d *Device) BatteryRaw(ctx context.Context) ([]byte, error) {
	r, err := d.request(ctx, readBody(regBattery))
	if err != nil {
		return nil, err
	}
	if r.IsError() {
		return nil, fmt.Errorf("iqos: battery register error %x", r.Data)
	}
	return r.Data, nil
}

// Lock locks the device and verifies the lock register afterwards.
func (d *Device) Lock(ctx context.Context) error { return d.setLock(ctx, true) }

// Unlock unlocks the device and verifies the lock register afterwards.
func (d *Device) Unlock(ctx context.Context) error { return d.setLock(ctx, false) }

func (d *Device) setLock(ctx context.Context, locked bool) error {
	r, err := d.request(ctx, writeLockBody(locked))
	if err != nil {
		return err
	}
	if !r.IsWriteAck() || r.Cmd != regLock {
		return fmt.Errorf("iqos: lock write rejected (flags %#x, data %x)", r.Flags, r.Data)
	}
	st, err := d.LockState(ctx)
	if err != nil {
		return fmt.Errorf("iqos: lock write sent but read-back failed: %w", err)
	}
	if st.Locked != locked {
		return fmt.Errorf("iqos: lock register is %x after write, want locked=%v", st.Raw, locked)
	}
	return nil
}
