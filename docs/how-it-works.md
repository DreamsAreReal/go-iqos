# How it works

This document explains the IQOS ILUMA control protocol as far as it is known, how each piece was established, and how the library and the gate page use it. Facts are marked:

- **verified**: observed on a real IQOS ILUMA i ONE (M0033) on 2026-12-11;
- **from source**: read from the `iqos` Rust crate or the official IQOS web app, not tested here;
- **unknown**: open question.

Worked byte examples below are checked by `example_test.go`.

## 1. The big picture

```
 your code / iqosctl / gate page
            │  iqos.Device: Serial, LockState, Counters, Lock, Unlock
            ▼
 SCP frames  [address][flags][...][checksum]      ← same on every transport
            │
   ┌────────┴─────────┐
   ▼                  ▼
 USB HID            Bluetooth LE
 report 0x3F        GATT write + notify
 [len][frame]       [00][frame]
   │                  │
 ILUMA i ONE        ILUMA / ILUMA i (two-piece)
```

The device speaks one request/response protocol (called SCP in the crate and in the official web app). Every request gets exactly one response frame. Transports only wrap the frame; the library keeps the transport behind `iqos.Transport` so the same `Device` code works over USB today and over Bluetooth later.

## 2. Transports

### USB HID (verified)

- USB IDs: vendor `0x2759` (Philip Morris Products S.A.), product `0x0003`, product string `IQOS ILUMA i ONE`.
- One vendor HID interface, usage page `0xFF00`. Its report descriptor declares two report IDs, `0x3F` and `0x40`, each 63 bytes in and out.
- A request is an output report `0x3F` whose payload is `[frame length][frame bytes][zero padding]`. The response arrives as an input report `0x3F` with the same layout.
- Report `0x40` carries segmented frames for payloads that do not fit one report (from source: `isSegmentedFrameReportId` in the web app). Nothing used here needs it.
- Writing raw BLE-style frames (with the leading `00`) or using report `0x40` for short frames gets error replies (verified, that is how the layout was narrowed down).

`usbhid.Transport` implements this with `github.com/bearsh/hid`, which bundles hidapi, so no system libraries are needed on macOS.

**Read before write.** The device can NAK an OUT transfer unless an IN transfer is already pending (from source: V-VX/iqos PR #5, found with raw USB access through `nusb`). With hidapi this is handled by the backend: on open it starts listening for input reports and queues them (an IOHIDDevice callback on macOS, the kernel hidraw buffer on Linux, a reader thread with libusb), so an IN is always armed before `Exchange` writes. A raw USB implementation (WebUSB, `nusb`, firmware on a microcontroller) has to submit the IN transfer itself before sending the request.

**Reply matching.** `Exchange` does not trust the first report it reads. It keeps reading until a reply passes `iqos.Matches(request, reply)` or the timeout expires: same address (or an error reply, which one-piece devices send from `0x08`), same register for short frames, and for long frames a payload that starts with the request arguments. This drops stale replies, for example one that arrives late for a request that already timed out, instead of returning them as the answer to the next request. The cases are covered by `TestMatches` with captured frames.

### Bluetooth LE (from source, not tested)

- Service `daebb240-b041-11e4-9e45-0002a5d5c51b`.
- Control characteristic `e16c6e20-b041-11e4-a4c3-0002a5d5c51b`: write the request with response, receive the reply as a notification.
- Battery characteristic `f8a54120-b041-11e4-9be7-0002a5d5c51b` (byte 2 = level in %).
- On BLE a frame is prefixed with `00`: `00 C0 00 04 1C` instead of `C0 00 04 1C`. The web app adds this header for frames whose first byte starts with `C` or `D` (`addHeaderToBleAtomicFrame`).
- Both UUIDs appear in the official web app bundle and in the Rust crate. The official web app uses them from the browser (Web Bluetooth); on iPhone IQOS tells users to open it in the Bluefy browser.
- The ILUMA i ONE has no Bluetooth at all (IQOS documentation), which is why this library starts with USB.

## 3. Frame format (verified)

```
short frame:  [addr] [flags] [register] [data ...] [CRC-8]
long frame:   [addr] [flags] [length]   [data ...] [CRC-16 lo] [CRC-16 hi]
```

| Byte | Meaning |
|---|---|
| `addr` | `0xC0` main controller. `0xC9` holder of two-piece devices. A one-piece device answers `0xC9` with an error reply from address `0x08`. |
| `flags` | bit `0x80` response, `0x40` write, `0x20` error, `0x10` long frame. In a write request the low nibble is the length of the value (`0x44` = write 4 bytes). |
| `register` | what to read or write in a short frame (`0x03` serial, `0x04` lock, `0x21` unknown). |
| `length` | number of data bytes in a long frame. |

**Checksums** cover every byte after the address.

- Short frames: CRC-8, polynomial `0x07`, init `0x00`, no reflection, no final XOR.
- Long frames: CRC-16, polynomial `0x755B`, init `0x0000`, no reflection, no final XOR, sent little-endian.

Worked examples:

```
read lock:   C0 | 00 04          | CRC8(00 04) = 1C              → C0 00 04 1C
lock:        C0 | 44 04 02 FF 00 00 | CRC8(...) = 5A             → C0 44 04 02 FF 00 00 5A
counters:    C0 | 10 02 01 01    | CRC16(10 02 01 01) = 0xD675    → C0 10 02 01 01 75 D6
```

How the checksums were found: the crate and the web app contain about a dozen complete frames. A brute-force search over every CRC-8 polynomial and init value matched all short frames once the address byte was excluded; a search over all 65 535 CRC-16 polynomials found exactly one match (`0x755B`, init 0) for the two long frames, with little-endian byte order. Both were then confirmed against every reply the device sent.

## 4. Registers and commands

| Purpose | Request | Reply | Status |
|---|---|---|---|
| Serial number | `C0 00 03 09` | `C0 88 03` + ASCII serial + CRC, e.g. `T0JF5RBJT6P5FB` | verified, matches the USB serial |
| Lock state | `C0 00 04 1C` | `C0 84 04 00 00 00 00 C7` unlocked / `C0 84 04 02 FF 00 00 C0` locked | verified |
| Lock | `C0 44 04 02 FF 00 00 5A` | `C0 C0 04 F1` (write ack) | verified |
| Unlock | `C0 44 04 00 00 00 00 5D` | `C0 C0 04 F1` | verified |
| Usage counters | `C0 10 02 01 01 75 D6` | long frame, see below | verified |
| Clock | `C0 10 02 00 04 38 EF` | long frame `00 04 DA 07 01 01 FF F2 DD 1F`: year `0x07DA` = 2010, 01-01, i.e. the clock was never set | verified reply, layout partly unknown |
| Register `0x21` | `C0 00 21 E7` | 4 bytes, e.g. `1B 06 00 00`; changes over minutes while charging | meaning unknown |

The Rust crate's lock sequence also sends `C0 01 00 F6` after the write. Its checksum does not fit the scheme above (CRC-8 of `01 00` is `15`; the web app contains `00C0010015`), so the library never sends it.

## 5. Lock

- The lock lives in register `0x04` on the device itself, so it survives unplugging (verified: the device stayed locked off the cable). Whether it survives a full discharge or a 10-second reset is unknown.
- Locked device behaviour (verified): a short press or inserting a stick makes the top and bottom lights flash white; heating does not start. IQOS documents the same symptom as "Device lock mode is activated".
- The library always reads the register back after a write and returns an error if it does not match, and it treats any unknown non-zero value as locked.
- In some regions (Georgia among them) IQOS support says only a store can clear the lock. Keep a working unlock path before locking: the gate page has an emergency unlock for this reason.

Order used when the lock was first tried, and recommended for any new model: read the register → write **unlock** on an already unlocked device and check the ack → only then write lock → check the device by hand → unlock.

## 6. Usage counters

The counters reply carries `01 01` followed by 8-byte blocks:

```
[index] 00 00 00 [value lo] [value hi] 00 [tag]
```

Meaning was established by taking a snapshot, doing one thing with the device, and taking another snapshot (verified):

| Block | Tag | Blocked attempt (locked) | Stick heated, removed at once | Stick fully used |
|---|---|---|---|---|
| 0 → `Sticks` | `8F` | +0 | +1 | +1 |
| 1 → `Attempts` | `1E` | +1 | +1 | +1 |
| 2 → `Events` | `18` | +2 | +3 | +3 |
| 3 | `19` | 0 | 0 | 0 |

- `Sticks` counts experiences where heating started, including aborted ones. This is the number a limiter should use.
- `Attempts` is lower than `Sticks` in absolute terms (47 vs 130 on the test device), so it was reset or started later. Use deltas only: `Counters.BlockedSince(prev)` = attempts that did not heat a stick.
- The library maps blocks by index, not by tag; the crate uses tags `8E`/`17` for the two-piece holder, so tags differ between models.

## 7. How the gate uses it

The page in the separate `iqos-gate` repository runs the same protocol in the browser (WebHID) and adds the rules:

1. Plugging the device in reconnects automatically and locks it.
2. "Хочу покурить": a challenge (arithmetic, plus a wait that grows as the daily limit fills); success unlocks.
3. The first counter reading of a day is the baseline, so "today" = `Sticks` now − baseline.
4. "Ухожу": unlocks for time away; the allowance is what is left of the daily limit. On the next plug-in the counter is compared with it and every extra stick adds 5 minutes to the next unlock wait.
5. Because the ILUMA i ONE can only be locked over USB, it stays unlocked while away from the computer; the counter still records everything.

With a Bluetooth model (ILUMA i) the same page can run on an iPhone in Bluefy: only the transport changes (Web Bluetooth instead of WebHID, `00` header on frames). Expected differences to check first: lock may have to go to the holder address `0xC9`, and the counter tags differ.

## 8. Safety rules

- Never send a write that has not been read back successfully on that model first.
- Do not modify firmware: images are most likely signed, the firmware controls induction heating and battery protection, and a failed update can brick the device.
- Do not send frames copied from elsewhere without checking their checksum against this scheme (see the `C0 01 00 F6` case).

## 9. Open questions

- Meaning of block 2 (`Events`), block 3 and register `0x21`.
- Full layout of the clock reply, and whether setting the clock is useful.
- Which address and counter tags the two-piece ILUMA i uses over Bluetooth, and whether it needs pairing before the control characteristic accepts writes.
- Segmented frames (report `0x40`, BLE extended frames) for long payloads.
