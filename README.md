# glenda-aprs

`glenda-aprs` is a Go application for APRS over a KISS TNC connected by serial
port or TCP. It supports Plan 9/9front, macOS, Linux, FreeBSD, NetBSD and
OpenBSD.

The executable is statically built with the Go runtime and has no external Go
module dependencies. The operating system still needs a driver for the serial
adapter.

## Functions

- Receive and transmit APRS packets through a KISS TNC.
- Decode positions, objects, items, messages, status, telemetry, weather,
  NMEA RMC/GGA/GLL and third-party packets.
- Transmit a periodic position beacon.
- Operate as a `WIDE1-1` fill-in digipeater.
- Gate RF packets to APRS-IS, or send an independent position beacon to
  APRS-IS. APRS-IS packets are never retransmitted over RF.
- Display packets in fixed-width columns and append the same output to a log
  file. Distances are shown when a local position is configured. Weather
  measurements are displayed in metric units.

## TNC setup

The TNC must be in KISS mode before starting `glenda-aprs`.

### Kenwood TH-D72

Set the radio to `PACKET12`. In TNC command mode, enter `KISS ON` and then
`RESTART`. Close other programs using the serial port.

The default `thd72` profile is 9600 baud, 8N1, RTS/CTS enabled, with DTR and
RTS asserted. `PACKET12` means 1200 baud over RF; the serial connection remains
at 9600 baud.

```sh
./glenda-aprs -device /dev/cu.usbserial-XXXXXXXX
```

### Byonics TinyTrak4

Set `AMODE KISS` and `ABAUD 19200`. The `tinytrack4` profile uses 19200 baud,
8N1, no hardware flow control and no DTR/RTS control.

```sh
./glenda-aprs -device /dev/ttyUSB0 -tnc tinytrack4
```

### Serial device

Use `-device` to select the serial port. USB Virtual COM Ports and ordinary
hardware serial ports are supported when the operating system provides a
driver. Typical device names are:

| System | Device examples |
|---|---|
| macOS | `/dev/cu.usbserial-*`, `/dev/cu.usbmodem*` |
| Linux | `/dev/ttyUSB0`, `/dev/ttyACM0` |
| OpenBSD | `/dev/cuaU0` (ucom) |
| Raspberry Pi UART | `/dev/serial0` |
| 9front | `/dev/eia0` (control: `/dev/eia0ctl`) |

On macOS, list serial devices with `ls -l /dev/cu.*`. On Debian-based Linux,
the user needs read/write access to the device; this commonly means membership
in the `dialout` group.

The Raspberry Pi Zero W is supported by the Linux ARMv6 build. Its GPIO UART
does not provide DTR or RTS modem-control lines. For that connection, disable
hardware flow control and both control lines:

```sh
./glenda-aprs -device /dev/serial0 -tnc custom \
  -baud 9600 -flow-control none -dtr off -rts off
```

A USB-to-serial adapter may provide hardware flow control and modem-control
lines, depending on the adapter.

### Custom serial settings

Use `-tnc custom` to configure a TNC without a preset:

```sh
./glenda-aprs -device /dev/ttyUSB0 -tnc custom \
  -baud 19200 -data-bits 8 -parity none -stop-bits 1 \
  -flow-control none -dtr off -rts off
```

The serial baud rate is independent of the RF data rate.

## KISS over TCP

Use `-kiss-tcp` to connect to a network KISS TNC:

```sh
./glenda-aprs -kiss-tcp 192.168.1.80:8001
```

The address must be in `host:port` form; bracket IPv6 addresses, for example
`[2001:db8::10]:8001`. The remote service must provide a raw KISS byte stream.
TNC2-over-TCP is not supported. The `-device` and `-kiss-tcp` options are
mutually exclusive. Serial settings and TNC profiles (`-tnc`, `-baud`,
`-data-bits`, `-parity`, `-stop-bits`, `-flow-control`, `-dtr` and `-rts`) apply
only to serial connections and cannot be supplied with `-kiss-tcp`.

A TCP connection is retried after it is lost. Reconnect attempts start after
one second and back off to a maximum interval of 30 seconds. Each connection
starts with a fresh KISS decoder, so an incomplete frame from a disconnected
session is discarded. Packets and beacons are not queued while disconnected;
a failed transmission is dropped rather than replayed after reconnect.

For example, the CA2RXU LoRa APRS iGate firmware can provide a KISS TCP server.
Configure that server for KISS, then use its address and port with `-kiss-tcp`.
The radio link remains LoRa; glenda-aprs receives and sends APRS packets through
the board's KISS interface. If the board also has its own APRS-IS iGate enabled,
disable one of the two iGate paths to avoid duplicate uploads.

A KISS TCP server provides access to the connected TNC's transmit function.
Use it only on a trusted network; do not expose the port directly to the
public internet.

## Command-line options

| Option | Default | Description |
|---|---|---|
| `-device` | — | Serial device path; required unless `-kiss-tcp` is used. |
| `-kiss-tcp` | — | KISS TNC address in `host:port` form; mutually exclusive with `-device`. |
| `-tnc` | `thd72` | Serial TNC profile: `thd72`, `tinytrack4` or `custom`; serial only. |
| `-baud` | profile | Serial baud rate; serial only. |
| `-data-bits` | profile | 5, 6, 7 or 8; serial only. |
| `-parity` | profile | `none`, `even` or `odd`; serial only. |
| `-stop-bits` | profile | 1 or 2; serial only. |
| `-flow-control` | `auto` | `auto`, `rtscts` or `none`; serial only. |
| `-dtr`, `-rts` | `auto` | Modem-control lines: `auto`, `on` or `off`; serial only. |
| `-kiss-port` | `0` | KISS port, 0–15. |
| `-mycall` | empty | Own callsign; required for transmitting and APRS-IS functions. |
| `-lat`, `-lon` | empty | Own position in decimal degrees; specify both. |
| `-beacon-interval` | `0` | RF beacon interval in minutes; 0 disables it. |
| `-tocall` | `APGLEN` | AX.25 destination/TOCALL for the beacon. |
| `-symbol-table`, `-symbol` | automatic | Override the automatically selected APRS symbol; specify both. |
| `-comment` | `glenda-aprs` | Text appended to the beacon. |
| `-beacon-path` | empty | Optional comma-separated AX.25 path for the RF beacon. |
| `-digipeater` | off | Enable fill-in digipeating for `WIDE1-1`. |
| `-igate` | off | Enable RF-to-APRS-IS gating. Requires `-mycall` and an upload passcode. |
| `-is-beacon-interval` | `0` | Send own position to APRS-IS immediately after login and every N minutes. |
| `-aprsis-passcode` | empty | APRS-IS upload passcode; required for `-igate` or `-is-beacon-interval`. |
| `-aprsis-server` | `rotate.aprs2.net:14580` | APRS-IS server in `host:port` form. |
| `-log-file` | `~/aprslog` | Log file path. |
| `-no-log` | off | Disable file logging. |
| `-hex` | off | Display raw AX.25 bytes. |
| `-port` | — | Deprecated alias for `-device`. |

Run `glenda-aprs -h` for the built-in help.

## RF beacon and digipeater

Your position is optional. Supplying both `-lat` and `-lon` enables distance
calculation; it does not enable beaconing.

An RF beacon requires `-mycall`, `-lat`, `-lon` and a positive
`-beacon-interval`. The first beacon is sent when the TNC connection is opened.
For example:

```sh
./glenda-aprs -device /dev/ttyUSB0 \
  -mycall PD2ABC-1 -lat 51.95 -lon 5.72 -beacon-interval 15
```

The default TOCALL is `APGLEN`, and the default comment is `glenda-aprs`. The
station symbol is selected from the enabled functions: `/-` for a normal
station, `1#` for a fill-in digipeater, `R&` for an RX-only iGate and `I#` for
both. Set `-symbol-table` and `-symbol` together to override it. Check that the
TOCALL is appropriate for your use before transmitting.

The fill-in digipeater is independent of beaconing and requires `-mycall`:

```sh
./glenda-aprs -device /dev/ttyUSB0 -mycall PD2ABC-1 -digipeater
```

It repeats UI frames whose first unused digipeater path entry is `WIDE1-1`.
That entry is replaced by the local callsign and marked as used. `WIDE2-n` and
general `WIDEn-N` routing are not implemented. Use digipeating only where
permitted and test it in a controlled setup.

## APRS-IS

APRS-IS access is disabled unless `-igate` or `-is-beacon-interval` is set.
Both functions share one TCP connection. The client waits for the server
identification line and then logs in with `-mycall` and
`-aprsis-passcode`. A valid upload passcode is required; `-1` is not accepted.
The client uses the server's default feed and does not send an APRS-IS filter.
It reads incoming server lines to keep the TCP connection active, but does not
display or log APRS-IS input.

### RF to APRS-IS

```sh
./glenda-aprs -device /dev/ttyUSB0 \
  -mycall PD2ABC-1 -igate -aprsis-passcode 12345
```

The iGate forwards eligible received AX.25 UI/APRS packets with the `qAO`
construct. It rejects, among other things, own packets, general queries and
packets with `TCPIP`, `TCPXX`, `NOGATE`, `RFONLY` or an existing q-construct in
the path. Third-party packets are forwarded only if the inner packet did not
already arrive via APRS-IS; the outer wrapper is removed.

There is no local duplicate filter for RF-to-APRS-IS traffic. Eligible packets
are offered to APRS-IS, which handles network-side duplicate suppression and
can use multiple iGate copies for reception-path analysis.
Packets received while the APRS-IS connection is unavailable or not
authenticated are dropped, not queued for later delivery. APRS-IS traffic is
never forwarded to RF.

### Own position to APRS-IS

This function is independent of the RF beacon and requires a callsign and
coordinates:

```sh
./glenda-aprs -device /dev/ttyUSB0 \
  -mycall PD2ABC-1 -lat 51.95 -lon 5.72 \
  -is-beacon-interval 30 -aprsis-passcode 12345
```

A position is sent after each successful login and then at the configured
interval. If the connection is unavailable, the beacon is skipped. Missed
beacons are not queued. The packet uses `TCPIP*`, not `qAO`.

## Output and logging

Terminal output and the append-only log file use the same columns. `CALL`
contains the source callsign; object and item names appear in `DETAILS`. The log
is formatted text, not a raw TNC2 capture. For example:

```text
DATE/TIME           TYPE       CALL       DISTANCE DETAILS
2026-11-18 12:34:56 POSITION   PD2XYZ-7     12.4 km 52.22083, 5.65167 /# home
```

The default log is `~/aprslog`. Existing files are appended to. Use
`-log-file` to select another path or `-no-log` to disable file logging.

Logging and terminal output are independent. Records are written to the log
first. If stdout fails, terminal output is disabled while packet processing
and file logging continue. If file logging fails, it is disabled and terminal
output continues.

On Unix systems (macOS, Linux, FreeBSD, NetBSD and OpenBSD), the program ignores
`SIGHUP` and `SIGPIPE`. It can therefore continue logging after a terminal or
SSH disconnect. Stop it with `SIGTERM` or `Ctrl-C` while the terminal is
connected.

Weather values are displayed as °C, km/h, mm, percent and hPa. Missing
measurements are omitted; explicit zero values are retained. The log timestamp
always shows the local packet reception time, regardless of any timestamp in
the APRS packet.

## Decoder coverage

The decoder handles uncompressed and compressed positions, timestamped
positions, objects, items, messages, acknowledgements and rejections, status,
telemetry (`T#`), basic weather reports, NMEA RMC/GGA/GLL and third-party
packets. Course, speed and altitude extensions are also recognised.

The decoder is written in Go and does not use FAP, cgo or external native
libraries. It does not implement every APRS payload type: telemetry-definition
messages, all NWS/weather products and some less common reports are not fully
interpreted. Unknown payloads remain visible as `OTHER`/raw data.

## Build and test

Go 1.23 or newer is required to build. No external Go modules are required.
Run tests and static checks with:

```sh
go test ./...
go vet ./...
```

Cross-compile with `CGO_ENABLED=0`. Examples:

```sh
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -o glenda-aprs-macos-arm64 .
CGO_ENABLED=0 GOOS=linux   GOARCH=arm   GOARM=6 go build -trimpath -o glenda-aprs-linux-armv6 .
CGO_ENABLED=0 GOOS=linux   GOARCH=arm   GOARM=7 go build -trimpath -o glenda-aprs-linux-armv7 .
CGO_ENABLED=0 GOOS=linux   GOARCH=arm64          go build -trimpath -o glenda-aprs-linux-arm64 .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64          go build -trimpath -o glenda-aprs-linux-amd64 .
CGO_ENABLED=0 GOOS=freebsd GOARCH=amd64          go build -trimpath -o glenda-aprs-freebsd-amd64 .
CGO_ENABLED=0 GOOS=netbsd  GOARCH=amd64          go build -trimpath -o glenda-aprs-netbsd-amd64 .
CGO_ENABLED=0 GOOS=openbsd GOARCH=amd64          go build -trimpath -o glenda-aprs-openbsd-amd64 .
CGO_ENABLED=0 GOOS=plan9   GOARCH=amd64          go build -trimpath -o glenda-aprs-plan9-amd64 .
```

For 386 NetBSD and Plan 9 builds, use `GO386=softfloat`. The 32-bit Plan 9
build uses soft-float for older x86 processors such as the AMD Geode. On macOS,
`lipo` can combine the amd64 and arm64 binaries into a universal executable.

The repository's `.vscode/tasks.json` contains build tasks for the configured
targets.

## Development Notes
I have a professional background as (Enterprise) Architect, and used to develop
a lot of code. so the specifications and architecture are my own ideas.
AI tools were used during development to assist with Go boilerplate, 
cross-platform serial handling, and documentation. 
The APRS/AX.25 protocol logic, KISS framing, and digipeating behavior were manually 
reviewed and tested against live RF and APRS-IS traffic.
