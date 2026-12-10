# go-iqos

Go library and CLI that read usage counters from an IQOS ILUMA device over USB and lock or unlock it.

Tested on one device only: **IQOS ILUMA i ONE (M0033), USB VID `0x2759` / PID `0x0003`**, on macOS (Apple Silicon), 2026-12-11. Other models are untested.

Not affiliated with Philip Morris. Writing to the device is at your own risk. In some regions the official way to clear a device lock is a visit to an IQOS store.

## CLI

```sh
go build -o iqosctl ./cmd/iqosctl
./iqosctl status   # serial, lock state, counters
./iqosctl lock     # lock, then verify the lock register
./iqosctl unlock   # unlock, then verify the lock register
```

## Library

```go
t, err := usbhid.Open()          // first attached IQOS device
if err != nil { ... }
defer t.Close()
dev := iqos.New(t)

c, _ := dev.Counters(ctx)        // c.Sticks, c.Attempts, c.Events
_ = dev.Lock(ctx)                // returns an error unless the read-back shows "locked"
_ = dev.Unlock(ctx)
```

`iqos.Transport` is a single method (`Exchange(ctx, frame) ([]byte, error)`), so other transports (Bluetooth, WebHID bridge) can be plugged in.

## Protocol

**USB framing.** Vendor HID interface (usage page `0xFF00`), report ID `0x3F`, 63-byte reports. Report payload is `[length][frame...]`, the same in both directions.

**Frame.** `[address][flags][...][checksum]`.

| Part | Value |
|---|---|
| Address | `0xC0` main controller of one-piece devices; `0xC9` holder of two-piece devices (a one-piece device answers it with an error from address `0x08`) |
| Flags | `0x80` response, `0x40` write, `0x20` error, `0x10` long frame; for writes the low nibble is the value length |
| Short frame | `[addr][flags][register][data...][CRC-8]` |
| Long frame | `[addr][flags][length][data...][CRC-16 LE]` |
| CRC-8 | poly `0x07`, init `0x00`, no reflection, over every byte after the address |
| CRC-16 | poly `0x755B`, init `0x0000`, no reflection, little-endian on the wire, over every byte after the address |

**Commands verified on the device.**

| Purpose | Request | Reply |
|---|---|---|
| Serial number | `C0 00 03 09` | `C0 88 03 <ASCII serial> <crc>` |
| Read lock register | `C0 00 04 1C` | `C0 84 04 00 00 00 00 C7` unlocked, `C0 84 04 02 FF 00 00 C0` locked |
| Lock | `C0 44 04 02 FF 00 00 5A` | `C0 C0 04 F1` (write ack) |
| Unlock | `C0 44 04 00 00 00 00 5D` | `C0 C0 04 F1` |
| Usage counters | `C0 10 02 01 01 75 D6` | long frame: `01 01` + four 8-byte blocks `[index 00 00 00][u16 LE value][00][tag]` |
| Register 0x21 | `C0 00 21 E7` | 4 bytes, meaning unknown (changes while charging) |

**Counter meaning** (from deltas observed on the device):

| Block | Blocked attempt | Stick heated, removed at once | Stick fully used |
|---|---|---|---|
| 0 `Sticks` | +0 | +1 | +1 |
| 1 `Attempts` | +1 | +1 | +1 |
| 2 `Events` | +2 | +3 | +3 |
| 3 | 0 | 0 | 0 |

`Attempts` is lower than `Sticks` in absolute terms (47 vs 130), so only its deltas are meaningful.

## Where this came from

- Lock values, the telemetry request and the BLE side of the protocol come from the `iqos` Rust crate ([V-VX/iqos](https://github.com/V-VX/iqos), GPL-3.0). Its lock sequence also sends a "confirmation" frame `C0 01 00 F6` whose checksum does not match the scheme above; this library does not send it.
- The USB report layout (`3F` + length + frame without the BLE `00` prefix) was read from the public IQOS web app bundle (`iqos-connect.rrp-backend.com`), which talks to devices over WebHID.
- Checksums were recovered by brute force against known frames and validated against every reply captured from the device (see `iqos_test.go`).

Because constants come from a GPL-3.0 project, keep this repository private or release it under GPL-3.0.

## Chrome page

```sh
go run ./cmd/iqosweb   # then open http://127.0.0.1:8766 in Chrome or Edge
```

Pair the device once with "Подключить IQOS"; afterwards the page reattaches on plug-in, locks the device on connect (configurable), counts sticks per day, and unlocks only after an arithmetic challenge that gets harder and slower as the daily limit fills up. Protocol tests: `node --test web/`.

## Limits

- The ILUMA i ONE has no Bluetooth, so lock and unlock need a USB connection.
- iPhone cannot drive it: Safari has no WebHID and iOS apps cannot open generic USB HID devices.
- Desktop Chrome/Edge can, through WebHID, with the same frames.
