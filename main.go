package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const aprsRowFormat = "%-19s %-10.10s %-10.10s %10s %s\n"

func main() {
	ignoreTerminalDisconnectSignals()
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "glenda-aprs:", err)
		os.Exit(1)
	}
}

func run() error {
	var device, oldPort string
	var profile, parity, flowControl, dtrSetting, rtsSetting string
	var baud, dataBits, stopBits, kissPort, beaconInterval int
	var myCall, toCall, latitudeText, longitudeText string
	var symbolTableText, symbolText, comment, beaconPath, logPath string
	var aprsISServer, aprsISPasscode string
	var digipeater, igate, showHex, noLog bool
	var isBeaconInterval int

	flag.StringVar(&device, "device", "", "serial device (required), e.g. /dev/cu.usbserial-... or /dev/eia0")
	flag.StringVar(&oldPort, "port", "", "deprecated alias for -device")
	flag.StringVar(&profile, "tnc", "thd72", "serial defaults: thd72, tinytrack4 or custom")
	flag.IntVar(&baud, "baud", 0, "serial baud rate (default from -tnc)")
	flag.IntVar(&dataBits, "data-bits", 0, "serial data bits: 5, 6, 7 or 8 (default from -tnc)")
	flag.StringVar(&parity, "parity", "", "serial parity: none, even or odd (default from -tnc)")
	flag.IntVar(&stopBits, "stop-bits", 0, "serial stop bits: 1 or 2 (default from -tnc)")
	flag.StringVar(&flowControl, "flow-control", "auto", "hardware flow control: auto, rtscts or none")
	flag.StringVar(&dtrSetting, "dtr", "auto", "DTR line: auto, on or off")
	flag.StringVar(&rtsSetting, "rts", "auto", "RTS line: auto, on or off")
	flag.IntVar(&kissPort, "kiss-port", 0, "KISS port number (0..15), used for receive and transmit")
	flag.BoolVar(&showHex, "hex", false, "include raw AX.25 hex on an additional output line")

	flag.StringVar(&myCall, "mycall", "", "your station callsign, e.g. PD2ABC-1 (required for beacon/digipeater/iGate)")
	flag.IntVar(&beaconInterval, "beacon-interval", 0, "transmit a position beacon immediately and every N minutes (0 disables TX)")
	flag.StringVar(&latitudeText, "lat", "", "station latitude in decimal degrees; also enables distance calculation")
	flag.StringVar(&longitudeText, "lon", "", "station longitude in decimal degrees; also enables distance calculation")
	flag.StringVar(&toCall, "tocall", "APGLEN", "AX.25 destination/TOCALL for beacon packets")
	flag.StringVar(&symbolTableText, "symbol-table", "", "APRS symbol table override; default is selected from enabled station roles")
	flag.StringVar(&symbolText, "symbol", "", "APRS symbol code override; default is selected from enabled station roles")
	flag.StringVar(&comment, "comment", "glenda-aprs", "optional beacon comment")
	flag.StringVar(&beaconPath, "beacon-path", "", "optional comma-separated AX.25 path for beacons")
	flag.BoolVar(&digipeater, "digipeater", false, "enable fill-in digipeating of WIDE1-1 only (default off)")
	flag.BoolVar(&igate, "igate", false, "enable receive-only RF-to-APRS-IS gating (default off)")
	flag.IntVar(&isBeaconInterval, "is-beacon-interval", 0, "send own position to APRS-IS immediately and every N minutes (0 disables)")
	flag.StringVar(&aprsISServer, "aprsis-server", defaultAPRSISServer, "APRS-IS server host:port")
	flag.StringVar(&aprsISPasscode, "aprsis-passcode", "", "APRS-IS passcode required for uploads")

	flag.StringVar(&logPath, "log-file", "", "APRS log file (default: ~/aprslog)")
	flag.BoolVar(&noLog, "no-log", false, "disable file logging")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "glenda-aprs - cross-platform KISS/AX.25/APRS monitor and iGate\n\nUsage:\n  glenda-aprs -device SERIAL_DEVICE [options]\n\n")
		flag.PrintDefaults()
		fmt.Fprintf(flag.CommandLine.Output(), "\nExamples:\n  glenda-aprs -device /dev/cu.usbserial-0567000E08CC\n  glenda-aprs -device /dev/eia0 -tnc thd72\n  glenda-aprs -device /dev/cu.usbserial-... -tnc tinytrack4\n  glenda-aprs -device /dev/cu.usbserial-... -mycall PD2ABC-1 -lat 51.95 -lon 5.72 -beacon-interval 15\n  glenda-aprs -device /dev/cu.usbserial-... -mycall PD2ABC-1 -digipeater\n  glenda-aprs -device /dev/cu.usbserial-... -mycall PD2ABC-1 -igate -aprsis-passcode XXXXX\n  glenda-aprs -device /dev/cu.usbserial-... -mycall PD2ABC-1 -lat 51.95 -lon 5.72 -is-beacon-interval 30 -aprsis-passcode XXXXX\n\n")
	}
	flag.Parse()

	if device == "" {
		device = oldPort
	} else if oldPort != "" {
		return errors.New("use either -device or the deprecated -port alias, not both")
	}
	if strings.TrimSpace(device) == "" {
		flag.Usage()
		return errors.New("-device is required")
	}
	if kissPort < 0 || kissPort > 15 {
		return errors.New("-kiss-port must be between 0 and 15")
	}
	if beaconInterval < 0 {
		return errors.New("-beacon-interval cannot be negative")
	}
	if int64(beaconInterval) > (1<<63-1)/int64(time.Minute) {
		return errors.New("-beacon-interval is too large")
	}
	if isBeaconInterval < 0 {
		return errors.New("-is-beacon-interval cannot be negative")
	}
	if int64(isBeaconInterval) > (1<<63-1)/int64(time.Minute) {
		return errors.New("-is-beacon-interval is too large")
	}
	if (beaconInterval > 0 || digipeater || igate || isBeaconInterval > 0) && myCall == "" {
		return errors.New("-mycall is required when beaconing, digipeating or iGate is enabled")
	}
	if isBeaconInterval > 0 && (latitudeText == "" || longitudeText == "") {
		return errors.New("-is-beacon-interval requires both -lat and -lon")
	}
	aprsISActive := igate || isBeaconInterval > 0
	if aprsISActive {
		aprsISPasscode = strings.TrimSpace(aprsISPasscode)
		aprsISServer = strings.TrimSpace(aprsISServer)
		if aprsISPasscode == "" || aprsISPasscode == "-1" {
			return errors.New("-aprsis-passcode is required for APRS-IS uploads; -1 is receive-only")
		}
		if err := validateAPRSISServer(aprsISServer); err != nil {
			return fmt.Errorf("-aprsis-server: %w", err)
		}
	}

	serialCfg, err := serialProfile(profile)
	if err != nil {
		return err
	}
	if baud != 0 {
		serialCfg.Baud = baud
	}
	if dataBits != 0 {
		serialCfg.DataBits = dataBits
	}
	if parity != "" {
		serialCfg.Parity = strings.ToLower(parity)
	}
	if stopBits != 0 {
		serialCfg.StopBits = stopBits
	}
	switch strings.ToLower(flowControl) {
	case "auto":
	case "rtscts", "on":
		serialCfg.RTSCTS = true
	case "none", "off":
		serialCfg.RTSCTS = false
	default:
		return errors.New("-flow-control must be auto, rtscts or none")
	}
	if serialCfg.DTR, err = applyLineSetting(dtrSetting, serialCfg.DTR); err != nil {
		return fmt.Errorf("-dtr: %w", err)
	}
	if serialCfg.RTS, err = applyLineSetting(rtsSetting, serialCfg.RTS); err != nil {
		return fmt.Errorf("-rts: %w", err)
	}
	if err := serialCfg.Validate(); err != nil {
		return err
	}

	hasCoordinates := latitudeText != "" || longitudeText != ""
	var ownLat, ownLon float64
	if hasCoordinates {
		if latitudeText == "" || longitudeText == "" {
			return errors.New("both -lat and -lon must be supplied together")
		}
		ownLat, ownLon, err = parseCoordinateFlags(latitudeText, longitudeText)
		if err != nil {
			return err
		}
	}
	if beaconInterval > 0 && !hasCoordinates {
		return errors.New("-beacon-interval requires both -lat and -lon; coordinates alone do not enable beaconing")
	}
	if (symbolTableText == "") != (symbolText == "") {
		return errors.New("-symbol-table and -symbol must be supplied together when overriding the automatic station symbol")
	}
	if symbolTableText == "" {
		autoTable, autoSymbol := AutomaticBeaconSymbol(digipeater, igate)
		symbolTableText, symbolText = string(autoTable), string(autoSymbol)
	}
	if len([]byte(symbolTableText)) != 1 || len([]byte(symbolText)) != 1 {
		return errors.New("-symbol-table and -symbol must each be exactly one character")
	}
	if !isSymbolTable(symbolTableText[0]) {
		return fmt.Errorf("invalid APRS symbol table %q", symbolTableText)
	}
	if symbolText[0] < 33 || symbolText[0] > 126 {
		return errors.New("-symbol must be a printable ASCII character")
	}

	var ownAddress AX25Address
	if myCall != "" {
		ownAddress, err = ParseAX25Call(myCall)
		if err != nil {
			return fmt.Errorf("-mycall: %w", err)
		}
		myCall = ownAddress.String()
	}

	var logFile *os.File
	if !noLog {
		if logPath == "" {
			home, homeErr := defaultHomeDir()
			if homeErr != nil {
				return fmt.Errorf("find home directory for default log: %w", homeErr)
			}
			logPath = filepath.Join(home, "aprslog")
		}
		logFile, err = os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return fmt.Errorf("open APRS log %q: %w", logPath, err)
		}
		defer logFile.Close()
	}
	// The log is the primary output. Terminal output is best-effort and is
	// disabled after its first write failure; it must never prevent log writes.
	output := newIndependentOutput(logFile, os.Stdout, func(destination string, writeErr error) {
		_, _ = fmt.Fprintf(os.Stderr, "warning: %s output disabled: %v\n", destination, writeErr)
	})

	port, err := openSerial(device, serialCfg)
	if err != nil {
		return fmt.Errorf("open serial device %q: %w", device, err)
	}
	defer func() { _ = port.Close() }()

	fmt.Fprintf(os.Stderr, "Listening on %s (%s profile, %d %d%c%d, RTS/CTS=%t, DTR=%t, RTS=%t)\n",
		device, profile, serialCfg.Baud, serialCfg.DataBits, parityLetter(serialCfg.Parity), serialCfg.StopBits,
		serialCfg.RTSCTS, serialCfg.DTR, serialCfg.RTS)
	fmt.Fprintln(os.Stderr, "TNC must already be in KISS mode. On the TH-D72 select PACKET12, then KISS ON and RESTART.")
	if logFile != nil {
		fmt.Fprintf(os.Stderr, "Appending APRS output to %s\n", logPath)
	}

	fmt.Fprintf(output, aprsRowFormat, "DATE/TIME", "TYPE", "CALL", "DISTANCE", "DETAILS")
	var txMu sync.Mutex
	writeKISS := func(ax25 []byte) error {
		frame := EncodeKISS(byte(kissPort), KISSDataFrame, ax25)
		txMu.Lock()
		defer txMu.Unlock()
		for len(frame) > 0 {
			n, writeErr := port.Write(frame)
			if writeErr != nil {
				return writeErr
			}
			if n == 0 {
				return io.ErrShortWrite
			}
			frame = frame[n:]
		}
		return nil
	}

	var aprsISClient *APRSISClient
	var aprsISNotices <-chan APRSISNotice
	if aprsISActive {
		aprsISClient = NewAPRSISClient(aprsISServer, myCall, aprsISPasscode)
		aprsISNotices = aprsISClient.Notices()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go aprsISClient.Run(ctx)
		fmt.Fprintf(os.Stderr, "APRS-IS enabled: %s (RF-to-IS=%t, own IS beacon=%t; IS-to-RF disabled)\n", aprsISServer, igate, isBeaconInterval > 0)
	}

	if beaconInterval > 0 {
		beacon, buildErr := BuildBeacon(myCall, toCall, ownLat, ownLon, symbolTableText[0], symbolText[0], comment, beaconPath)
		if buildErr != nil {
			return buildErr
		}
		if err := writeKISS(beacon); err != nil {
			return fmt.Errorf("send initial beacon: %w", err)
		}
		writeTransmitRow(output, "TX-BEACON", beacon)
		fmt.Fprintf(os.Stderr, "RF beacon sent; repeat interval: %d minute(s)\n", beaconInterval)
	}

	type readResult struct {
		frame KISSFrame
		err   error
	}
	frames := make(chan readResult, 1)
	go func() {
		decoder := NewKISSDecoder(port)
		for {
			frame, readErr := decoder.ReadFrame()
			frames <- readResult{frame: frame, err: readErr}
			if readErr != nil {
				return
			}
		}
	}()

	var ticker *time.Ticker
	var tick <-chan time.Time
	if beaconInterval > 0 {
		ticker = time.NewTicker(time.Duration(beaconInterval) * time.Minute)
		tick = ticker.C
		defer ticker.Stop()
	}
	var isTicker *time.Ticker
	var isTick <-chan time.Time
	if isBeaconInterval > 0 {
		isTicker = time.NewTicker(time.Duration(isBeaconInterval) * time.Minute)
		isTick = isTicker.C
		defer isTicker.Stop()
	}

	for {
		select {
		case notice := <-aprsISNotices:
			if notice.Type == "sent" {
				writeAPRSISRow(output, notice.Kind, notice.Line)
			} else if notice.Message != "" {
				fmt.Fprintln(os.Stderr, notice.Message)
			}
			if notice.Type == "ready" && isBeaconInterval > 0 {
				// Announce the own station once per verified session. If the
				// connection drops before this write, Send drops the beacon;
				// it is never queued for a later reconnect.
				line, buildErr := APRSISBeaconLine(myCall, toCall, ownLat, ownLon, symbolTableText[0], symbolText[0], comment)
				if buildErr != nil {
					return buildErr
				}
				if !aprsISClient.Send("TX-IS", line) {
					fmt.Fprintln(os.Stderr, "APRS-IS unavailable or busy; initial IS beacon dropped")
				}
			}

		case <-isTick:
			// Do not build a backlog of stale periodic beacons during an outage.
			if !aprsISClient.IsReady() {
				continue
			}
			line, buildErr := APRSISBeaconLine(myCall, toCall, ownLat, ownLon, symbolTableText[0], symbolText[0], comment)
			if buildErr != nil {
				return buildErr
			}
			if !aprsISClient.Send("TX-IS", line) {
				fmt.Fprintln(os.Stderr, "APRS-IS unavailable or busy; periodic IS beacon skipped")
			}

		case <-tick:
			beacon, buildErr := BuildBeacon(myCall, toCall, ownLat, ownLon, symbolTableText[0], symbolText[0], comment, beaconPath)
			if buildErr != nil {
				return buildErr
			}
			if err := writeKISS(beacon); err != nil {
				return fmt.Errorf("send beacon: %w", err)
			}
			writeTransmitRow(output, "TX-BEACON", beacon)

		case result := <-frames:
			if result.err != nil {
				return fmt.Errorf("read KISS frame: %w", result.err)
			}
			frame := result.frame
			if frame.Port != byte(kissPort) {
				continue
			}
			if frame.Command != KISSDataFrame {
				fmt.Fprintf(os.Stderr, "KISS port=%d command=%d data=% X\n", frame.Port, frame.Command, frame.Data)
				continue
			}
			packet, parseErr := ParseAX25(frame.Data)
			if parseErr != nil {
				fmt.Fprintf(os.Stderr, "KISS port=%d AX.25 decode error: %v; raw=% X\n", frame.Port, parseErr, frame.Data)
				continue
			}
			now := time.Now()
			decoded := DecodeAPRS(packet, now)
			row := formatAPRSRow(aprsRowFormat, packet, decoded, now, hasCoordinates, ownLat, ownLon)
			fmt.Fprint(output, row)
			if showHex {
				fmt.Fprintf(output, "  AX.25: % X\n", frame.Data)
			}

			if igate && aprsISClient.IsReady() {
				if line, ok := PrepareRFPacketForAPRSIS(packet, myCall); ok {
					if !aprsISClient.Send("TX-IGATE", line) {
						fmt.Fprintln(os.Stderr, "APRS-IS unavailable or busy; received RF packet dropped from iGate upload")
					}
				}
			}

			if digipeater {
				modified, shouldRepeat := FillInDigipeat(packet, myCall)
				if shouldRepeat {
					ax25, encodeErr := EncodeAX25UI(modified.Source, modified.Destination, modified.Digipeaters, modified.Payload)
					if encodeErr != nil {
						fmt.Fprintf(os.Stderr, "digipeat encode error: %v\n", encodeErr)
						continue
					}
					if writeErr := writeKISS(ax25); writeErr != nil {
						return fmt.Errorf("transmit digipeated packet: %w", writeErr)
					}
					fmt.Fprintf(output, aprsRowFormat, time.Now().Format("2006-01-02 15:04:05"), "TX-DIGI", myCall, "-", modified.APRSLine())
				}
			}
		}
	}
}

func defaultHomeDir() (string, error) {
	if home := os.Getenv("HOME"); home != "" {
		return home, nil
	}
	// 9front commonly exposes the home directory as the lower-case Plan 9
	// environment variable rather than the Unix HOME variable.
	if home := os.Getenv("home"); home != "" {
		return home, nil
	}
	return os.UserHomeDir()
}

func applyLineSetting(setting string, current bool) (bool, error) {
	switch strings.ToLower(setting) {
	case "auto", "":
		return current, nil
	case "on", "true", "1":
		return true, nil
	case "off", "false", "0":
		return false, nil
	default:
		return false, fmt.Errorf("expected auto, on or off, got %q", setting)
	}
}

func parityLetter(parity string) byte {
	switch parity {
	case "even":
		return 'E'
	case "odd":
		return 'O'
	default:
		return 'N'
	}
}

func formatAPRSRow(format string, packet AX25Packet, decoded APRSDecoded, received time.Time, hasOwnPosition bool, ownLat, ownLon float64) string {
	ts := received
	if decoded.HasTimestamp {
		ts = decoded.Timestamp
	}
	distance := "-"
	if hasOwnPosition && decoded.HasPosition {
		distance = fmt.Sprintf("%.1f km", DistanceKM(ownLat, ownLon, decoded.Latitude, decoded.Longitude))
	}
	identity := formatAPRSIdentity(packet.Source.String())
	detail := formatAPRSDetail(decoded)
	return fmt.Sprintf(format, ts.Local().Format("2006-01-02 15:04:05"), decoded.Type, identity, distance, detail)
}

// formatAPRSIdentity returns the sender callsign for the compact CALL column.
func formatAPRSIdentity(source string) string {
	// CALL is deliberately kept narrow; object/item names belong in DETAILS.
	return source
}

// formatAPRSDetail keeps object names and exceptional packet context in the
// variable-width details column rather than reserving a mostly empty column.
func formatAPRSDetail(decoded APRSDecoded) string {
	detail := strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(decoded.Detail)
	name := strings.TrimSpace(decoded.Object)
	if name != "" {
		switch decoded.Type {
		case "OBJECT", "ITEM":
			if detail == "killed object "+name || detail == "killed item "+name {
				return "killed " + name
			}
		case "THIRDPTY":
			if header, information, ok := splitTNC2Line(detail); ok {
				_ = header
				detail = "via " + name + ": " + information
			}
		}
	}
	if decoded.HasWeather {
		weather := formatWeatherMetric(decoded.Weather)
		if weather != "" {
			if detail != "" {
				detail += "; "
			}
			detail += weather
		} else if detail == "" {
			detail = "weather report (no recognised measurements)"
		}
	}
	return detail
}

func formatWeatherMetric(weather WeatherData) string {
	const (
		kmPerMile = 1.609344
		mmPerInch = 25.4
	)
	parts := make([]string, 0, 10)
	if weather.StationTimestamp != "" {
		stamp := weather.StationTimestamp
		parts = append(parts, fmt.Sprintf("station time %s/%s %s:%s", stamp[0:2], stamp[2:4], stamp[4:6], stamp[6:8]))
	}
	if !weather.HasMeasurements() && strings.TrimSpace(weather.RawText) != "" {
		parts = append(parts, strings.TrimSpace(weather.RawText))
		return strings.Join(parts, ", ")
	}
	if weather.HasWindDirection && weather.HasWindSpeed {
		parts = append(parts, fmt.Sprintf("wind %d°/%.1f km/h", weather.WindDirectionDeg, weather.WindSpeedMPH*kmPerMile))
	} else if weather.HasWindDirection {
		parts = append(parts, fmt.Sprintf("wind direction %d°", weather.WindDirectionDeg))
	} else if weather.HasWindSpeed {
		parts = append(parts, fmt.Sprintf("wind %.1f km/h", weather.WindSpeedMPH*kmPerMile))
	}
	if weather.HasGust {
		parts = append(parts, fmt.Sprintf("gust %.1f km/h", weather.GustMPH*kmPerMile))
	}
	if weather.HasTemperature {
		celsius := (weather.TemperatureF - 32) * 5 / 9
		parts = append(parts, fmt.Sprintf("temperature %.1f°C", celsius))
	}
	if weather.HasRainLastHour {
		parts = append(parts, fmt.Sprintf("rain 1h %.1f mm", weather.RainLastHourIn*mmPerInch))
	}
	if weather.HasRainLast24H {
		parts = append(parts, fmt.Sprintf("rain 24h %.1f mm", weather.RainLast24HIn*mmPerInch))
	}
	if weather.HasRainToday {
		parts = append(parts, fmt.Sprintf("rain today %.1f mm", weather.RainTodayIn*mmPerInch))
	}
	if weather.HasHumidity {
		parts = append(parts, fmt.Sprintf("humidity %d%%", weather.HumidityPercent))
	}
	if weather.HasPressure {
		parts = append(parts, fmt.Sprintf("pressure %.1f hPa", weather.PressureHPA))
	}
	return strings.Join(parts, ", ")
}

func writeTransmitRow(output io.Writer, kind string, ax25 []byte) {
	packet, err := ParseAX25(ax25)
	if err != nil {
		fmt.Fprintf(os.Stderr, "could not format transmitted AX.25 packet: %v\n", err)
		return
	}
	fmt.Fprintf(output, aprsRowFormat, time.Now().Format("2006-01-02 15:04:05"), kind,
		packet.Source.String(), "-", packet.APRSLine())
}

func writeAPRSISRow(output io.Writer, kind, line string) {
	header, _, ok := splitTNC2Line(line)
	if !ok {
		fmt.Fprintf(os.Stderr, "could not format transmitted APRS-IS line: %q\n", line)
		return
	}
	fmt.Fprintf(output, aprsRowFormat, time.Now().Format("2006-01-02 15:04:05"), kind,
		tnc2Source(header), "-", line)
}
