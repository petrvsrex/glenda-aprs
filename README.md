# glenda-aprs

A standalone Go application for receiving and transmitting APRS through a
serial KISS TNC. The application supports Plan 9/9front, macOS, Linux, FreeBSD,
NetBSD and OpenBSD. The same source code is built into a single executable
for each target platform. The executable includes the Go runtime and does not require
external Go modules; no separate Go installation is needed on the target
machine. The normal driver for the serial adapter is still required.

## Features

- Serial KISS reception and transmission, with configurable baud rate, data
  bits, parity, stop bits, RTS/CTS, DTR and RTS.
- Presets for the Kenwood TH-D72 and Byonics TinyTrak4.
- APRS decoding for uncompressed and compressed positions, timestamped
  positions, objects, items, messages, status, telemetry, weather reports,
  NMEA RMC/GGA/GLL and third-party packets.
- Optional periodic position beacon with configurable TOCALL, position, APRS
  symbol, comment and packet path.
- Optional fill-in digipeater for `WIDE1-1` only.
- Optional RX-only iGate: RF to APRS-IS; APRS-IS traffic is never forwarded to
  RF.
- Optional own-position beacon to APRS-IS, independent of the RF beacon. Both
  functions share a single APRS-IS connection.
- Fixed-width terminal columns and identical output in an append-only log file.
- Terminal output is best-effort and independent of file logging; losing an SSH/terminal session does not stop logging on Unix systems.
- Compact `CALL` column; object and item names are included in `DETAILS`.
- Distance calculation in kilometres when the local position is specified.
- Weather reports with and without a position are recognised; weather values
  are displayed in metric units (°C, km/h, mm and hPa).

## Configuring the TNC

### Kenwood TH-D72

Set the TH-D72 to `PACKET12`. Enter TNC command mode and issue `KISS ON`,
followed by `RESTART`. Close any other terminal applications that are using
the serial port.

The default `thd72` profile uses 9600 baud, 8 data bits, no parity, one stop
bit, RTS/CTS enabled, and DTR/RTS asserted. This is the profile used by the
existing version that worked with this TH-D72 setup. `PACKET12` is the radio
mode (1200 baud over the air); the serial connection to the computer remains
at 9600 baud.

```sh
./glenda-aprs -device /dev/cu.usbserial-0567000E08CC
```

### Byonics TinyTrak4

Configure the TinyTrak4 for KISS (`AMODE KISS`) and set the serial KISS speed
to 19200 (`ABAUD 19200`). The `tinytrack4` profile uses 19200 baud, 8N1,
without hardware flow control and without DTR/RTS control.

```sh
./glenda-aprs -device /dev/cu.usbserial-XXXXXXXX -tnc tinytrack4
```

The actual device name depends on the USB-to-serial adapter and operating
system. glenda-aprs supports both traditional hardware serial ports and USB
Virtual COM Ports (USB serial devices presented by the operating system as a
serial device). This includes USB CDC ACM devices and common USB-to-UART
adapters, provided the operating system has a suitable driver. No special
application setting is needed; pass the device path with `-device`.

Examples include the TH-D72 USB virtual serial interface and USB-to-serial
adapters. On macOS, serial devices can be listed with `ls -l /dev/cu.*` and
commonly appear as `/dev/cu.usbserial-*` or `/dev/cu.usbmodem*`. On Linux, USB
serial adapters commonly appear as `/dev/ttyUSB0` or `/dev/ttyACM0`; on
OpenBSD, USB serial ports are provided by the `ucom` driver and the call-out
device is typically `/dev/cuaU0`. The Raspberry Pi UART may be available as
`/dev/serial0`. On 9front, a UART may be available as `/dev/eia0`, with a
corresponding control file `/dev/eia0ctl`.

On Linux, the user running glenda-aprs must have read/write permission for the
serial device. On Debian-derived systems this commonly means membership in the
`dialout` group; log out and back in after changing group membership.

For a Raspberry Pi Zero W running 32-bit Raspberry Pi OS, use the Linux ARMv6
build (`GOARCH=arm GOARM=6`). The built-in UART on the GPIO header does not
provide DTR/RTS modem-control lines. When using that UART, select a profile and
settings that do not require those lines, for example:

```sh
./glenda-aprs -device /dev/serial0 -tnc custom \
  -baud 9600 -flow-control none -dtr off -rts off
```

A USB-to-serial adapter may provide
hardware flow control and modem-control lines, depending on its chipset.

### Custom TNC settings

Use `-tnc custom` and override the settings required by your TNC:

```sh
./glenda-aprs -device /dev/ttyUSB0 -tnc custom \
  -baud 19200 -data-bits 8 -parity none -stop-bits 1 \
  -flow-control none -dtr off -rts off
```

The application expects the TNC to already be in KISS mode. The serial baud
rate does not necessarily match the RF baud rate.

## Command-line options

| Option | Default | Description |
|---|---:|---|
| `-device` | required | Serial device, for example `/dev/cu.*`, `/dev/ttyUSB0`, `/dev/ttyACM0` or `/dev/eia0`. |
| `-tnc` | `thd72` | TNC profile: `thd72`, `tinytrack4` or `custom`. |
| `-baud` | profile | Serial baud rate. |
| `-data-bits` | profile | 5, 6, 7 or 8 data bits. |
| `-parity` | profile | `none`, `even` or `odd`. |
| `-stop-bits` | profile | 1 or 2 stop bits. |
| `-flow-control` | `auto` | `auto`, `rtscts` or `none`. |
| `-dtr` | `auto` | `auto`, `on` or `off`. |
| `-rts` | `auto` | `auto`, `on` or `off`. |
| `-kiss-port` | `0` | KISS port number, 0 through 15. |
| `-mycall` | empty | Own callsign; required for RF beaconing, digipeating and APRS-IS features. |
| `-lat`, `-lon` | empty | Own position in decimal degrees; specify both together. |
| `-beacon-interval` | `0` | Beacon interval in minutes; 0 disables the beacon. |
| `-tocall` | `APGLEN` | AX.25 destination/TOCALL used by the beacon. |
| `-symbol-table` | automatic | APRS symbol table; selected automatically based on digipeater/iGate features. Override together with `-symbol`. |
| `-symbol` | automatic | APRS symbol code; selected automatically based on digipeater/iGate features. |
| `-comment` | `glenda-aprs` | Text appended to the beacon position. |
| `-beacon-path` | empty | Optional comma-separated AX.25 digipeater path. |
| `-digipeater` | off | Enable fill-in digipeating for `WIDE1-1`. |
| `-igate` | off | Enable RX-only RF-to-APRS-IS gating. Requires `-mycall` and `-aprsis-passcode`; coordinates are not required. |
| `-is-beacon-interval` | `0` | Send your own position to APRS-IS immediately and then every N minutes. Requires `-mycall`, `-lat`, `-lon` and `-aprsis-passcode`. |
| `-aprsis-passcode` | empty | APRS-IS passcode for uploads. Required by `-igate` or `-is-beacon-interval`; `-1` is not accepted for uploads. |
| `-aprsis-server` | `rotate.aprs2.net:14580` | APRS-IS server in `host:port` format. |
| `-log-file` | `~/aprslog` | Select a different log file. |
| `-no-log` | off | Disable file logging. |
| `-hex` | off | Display raw AX.25 bytes. |
| `-port` | — | Deprecated alias for `-device`. |

Run `-h` to display the built-in help text.

## Position, distance and beaconing

Your own position is optional. When both `-lat` and `-lon` are specified, the
application calculates the distance to received APRS stations that provide a
decodable position. Specifying coordinates does **not** enable beaconing.

To enable an RF beacon, `-mycall`, `-lat`, `-lon` and a positive
`-beacon-interval` are required. The first beacon is transmitted immediately
after the serial port is opened; subsequent beacons follow the configured
interval. For example:

```sh
./glenda-aprs -device /dev/cu.usbserial-XXXXXXXX \
  -mycall PD2ABC-1 -lat 51.95 -lon 5.72 \
  -beacon-interval 15
```

This uses the default TOCALL `APGLEN`, the automatically selected station
symbol and the comment `glenda-aprs`. Without digipeater or iGate functionality
the symbol is `/-`; with only the fill-in digipeater it is `1#`; with only the
RX-only iGate it is `R&`; with both functions it is `I#`. The APRS overlay is
encoded in the first symbol character. `APGLEN` is a configurable project
default; make sure the TOCALL is registered/authorised according to APRS rules
before using it over the air.

The periodic RF beacon remains disabled while `-beacon-interval` is set to 0.
The separate `-digipeater` function can still repeat RF packets. A beacon path
is added only when `-beacon-path` is specified.

## Fill-in digipeater

Enable the fill-in digipeater separately:

```sh
./glenda-aprs -device /dev/cu.usbserial-XXXXXXXX \
  -mycall PD2ABC-1 -digipeater
```

This function is disabled by default and does not require a beacon or your own
coordinates. It repeats only a UI frame whose **first unused** route entry is
`WIDE1-1`. That entry is replaced with your own callsign and marked as used.
`WIDE2-n` decrementing and general WIDEn-N routing are intentionally not
implemented. Test transmission and digipeating first in a controlled
frequency/setup, and use the feature only where permitted.

## APRS-IS and RX-only iGate

APRS-IS features are disabled by default. A TCP connection is opened only when
`-igate` or `-is-beacon-interval` is specified. Both features share one
connection to `rotate.aprs2.net:14580` (configurable with `-aprsis-server`).
The client first waits for the server identification line and then logs in
using `-mycall` and `-aprsis-passcode`. `TCP_NODELAY` is enabled for timely
packet uploads. A valid upload passcode is required; `-1` is only for receive-
only clients and is therefore rejected for these upload features.

No additional APRS-IS filter command is sent. Port 14580 uses the server's
restricted default feed. glenda-aprs reads incoming server lines to keep the
TCP connection healthy, but does not display or log APRS-IS input and never
forwards APRS-IS traffic back to the radio. Outbound packets are accepted only
for the current verified connection. A one-packet handoff buffer belongs to
that connection only and is discarded when the session ends. Packets received
from RF while APRS-IS is disconnected or not yet verified are dropped; no
packets are replayed after reconnect. The client maintains only one active
APRS-IS connection.

### RF to APRS-IS

Enable this feature with:

```sh
./glenda-aprs -device /dev/cu.usbserial-XXXXXXXX \
  -mycall PD2ABC-1 -igate -aprsis-passcode 12345
```

The RX-only iGate forwards valid received AX.25 UI/APRS packets using
`,qAO,PD2ABC-1`. The filter rejects, among other things, own packets, general
queries, and packets whose path contains `TCPIP`, `TCPXX`, `NOGATE`, `RFONLY`
or an existing q-construct. Third-party frames are forwarded only when the
inner packet did not already arrive via APRS-IS; the outer RF wrapper is then
removed. glenda-aprs does not apply its own duplicate filter to RF-to-APRS-IS
traffic: every eligible locally received packet is offered to APRS-IS, which
performs network-side duplicate suppression and can use multiple iGate copies
for reception-path analysis.

### Own beacon to APRS-IS

This is independent of the RF beacon and also requires coordinates:

```sh
./glenda-aprs -device /dev/cu.usbserial-XXXXXXXX \
  -mycall PD2ABC-1 -lat 51.95 -lon 5.72 \
  -is-beacon-interval 30 -aprsis-passcode 12345
```

The first beacon is sent immediately after each successful APRS-IS login;
subsequent beacons are sent every N minutes while the connection is
authenticated. The packet uses `TCPIP*`, not `qAO` (`qAO` is reserved for
RF-to-IS gated traffic). If the connection is unavailable, the beacon is
skipped rather than queued. A fresh beacon is sent after the next successful
login; missed periodic beacons are never replayed.

### Combinations

- `-igate` only: RF to APRS-IS; no own position or RF beacon is required.
- `-is-beacon-interval` only: own position to APRS-IS; no iGate is required.
- Both: one shared APRS-IS connection for both features.
- `-beacon-interval` remains independent and sends your own beacon over RF.
- `-digipeater` remains a separate RF feature; APRS-IS to RF forwarding is not
  supported.

When an own RF or APRS-IS beacon is sent, glenda-aprs automatically selects
the APRS symbol based on the enabled features: `/-` for a normal station,
`1#` for a fill-in digipeater, `R&` for an RX-only iGate and `I#` for a
digipeater with an iGate. Specifying both `-symbol-table` and `-symbol`
overrides this automatic choice.

The passcode is accepted as a command-line value. Be aware that command-line
arguments may be visible in process listings and shell history on some systems.

## Output and logging

The terminal and log file use the same compact, human-readable columns. `CALL`
always contains only the source callsign. Object and item names are included
in `DETAILS`, so the rarely used object feature does not require a wide
separate column. Third-party packets show the inner source in `DETAILS`.

```text
DATE/TIME           TYPE       CALL       DISTANCE DETAILS
2026-11-18 12:34:56 POSITION   PD2XYZ-7     12.4 km 52.22083, 5.65167 /# home
2026-11-18 12:35:10 OBJECT     AD6NH      9008.9 km LA LOAD: 33.86967, -117.82950 \\? 108 In 10 Minutes
```

The log file contains the same readable output as the terminal and can be
opened directly in a text editor, for example Acme. It is not a raw TNC2
capture.

File logging and terminal display are independent. Each record is written to
the log file first; terminal output is best-effort. If stdout becomes
unavailable (for example, when an SSH terminal is closed), terminal output is
disabled after the first write error while file logging and packet processing
continue. If the log file itself becomes unwritable, file logging is disabled
and the error is reported to stderr when possible; terminal output continues.

On Unix targets (macOS, Linux, FreeBSD, NetBSD and OpenBSD), glenda-aprs ignores
`SIGHUP` and `SIGPIPE`. This lets it continue after an SSH/terminal disconnect
and prevents a broken stdout pipe from terminating the process. Stop it
explicitly with `SIGTERM` (or through the service manager if running as a
service). `Ctrl-C` remains available while the terminal is connected.

Weather output uses metric units: temperature in °C, wind speed and gusts in
km/h, precipitation in mm, humidity in percent, and pressure in hPa. The
decoder retains the original APRS values internally; unit conversion is only
performed when formatting the output. Complete weather reports with a position
are displayed as `WEATHER` and retain their coordinates for distance
calculation. Weather objects retain their `OBJECT` type and object identity,
while their weather details are also displayed in metric units. Missing
measurements are omitted rather than displayed as zero; explicit zero values
remain visible.

The default log file is `aprslog` in the user's home directory. The file is
created if necessary and appended to; existing lines are not overwritten. Use
`-log-file` to select another location or `-no-log` to write only to stdout.

For timestamped APRS packets, the packet timestamp is displayed; otherwise,
the reception time is used. Times are displayed in the local time zone.
Distance is displayed only when both the local position and a position in the
received packet are available.

## Decoder scope

The built-in decoder supports commonly used APRS packet families, including
uncompressed and compressed position reports, timestamped positions, objects,
items, messages, acknowledgements/rejections, status, telemetry reports
(`T#`), basic weather reports, NMEA RMC/GGA/GLL and third-party packets.
Common position extensions such as course/speed and altitude are also
recognised.

This is a native Go decoder without FAP or cgo. An existing Go wrapper for FAP
requires the external native `libfap` library, which does not fit the goal of
running on Plan 9, macOS, Linux, FreeBSD, NetBSD and OpenBSD without additional
runtime libraries. The built-in decoder is broadly useful, but it is not a formal
implementation of every historical APRS payload type and specialised
extension. In particular, the full family of telemetry-definition messages,
all NWS/weather products and some less common reports are not yet fully
interpreted. Unknown or unrecognised payloads remain visible as `OTHER`/raw
payload; they are not silently discarded.

## Building and testing

No external Go modules are required. Go 1.23 or newer is required to build; the
target machine only needs the resulting executable.

Test on the development machine:

```sh
go test ./...
go vet ./...
```

Examples of cross-compilation from macOS (or another Go host):

```sh
mkdir -p dist
CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/glenda-aprs-macos-amd64 .
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o dist/glenda-aprs-macos-arm64 .
CGO_ENABLED=0 GOOS=linux   GOARCH=arm   GOARM=6 go build -trimpath -ldflags="-s -w" -o dist/glenda-aprs-linux-armv6 .
CGO_ENABLED=0 GOOS=linux   GOARCH=arm   GOARM=7 go build -trimpath -ldflags="-s -w" -o dist/glenda-aprs-linux-armv7 .
CGO_ENABLED=0 GOOS=linux   GOARCH=arm64          go build -trimpath -ldflags="-s -w" -o dist/glenda-aprs-linux-arm64 .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64          go build -trimpath -ldflags="-s -w" -o dist/glenda-aprs-linux-amd64 .
CGO_ENABLED=0 GOOS=freebsd GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/glenda-aprs-freebsd-amd64 .
CGO_ENABLED=0 GOOS=netbsd  GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/glenda-aprs-netbsd-amd64 .
CGO_ENABLED=0 GOOS=openbsd GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/glenda-aprs-openbsd-amd64 .
CGO_ENABLED=0 GOOS=netbsd  GOARCH=386   GO386=softfloat go build -trimpath -ldflags="-s -w" -o dist/glenda-aprs-netbsd-386 .
CGO_ENABLED=0 GOOS=plan9   GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/glenda-aprs-plan9-amd64 .
CGO_ENABLED=0 GOOS=plan9   GOARCH=386   GO386=softfloat go build -trimpath -ldflags="-s -w" -o dist/glenda-aprs-plan9-386 .
```

On a Mac, the two macOS builds can optionally be combined into one universal
binary:

```sh
lipo -create -output dist/glenda-aprs-macos-universal \
  dist/glenda-aprs-macos-amd64 dist/glenda-aprs-macos-arm64
```

macOS, Linux, FreeBSD, NetBSD, OpenBSD and Plan 9 each require their own native
executable; a single file cannot run directly on all supported operating
systems.

## VS Code

`.vscode/tasks.json` contains tasks for tests and the main cross-builds. In
VS Code, select **Terminal → Run Task** and choose the desired task.
