package main

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

func BuildBeacon(sourceCall, toCall string, lat, lon float64, table, symbol byte, comment, path string) ([]byte, error) {
	source, err := ParseAX25Call(sourceCall)
	if err != nil {
		return nil, fmt.Errorf("beacon source callsign: %w", err)
	}
	destination, err := ParseAX25Call(toCall)
	if err != nil {
		return nil, fmt.Errorf("beacon TOCALL: %w", err)
	}
	if !isSymbolTable(table) {
		return nil, fmt.Errorf("invalid APRS symbol table %q", string([]byte{table}))
	}
	if symbol < 33 || symbol > 126 {
		return nil, fmt.Errorf("APRS symbol must be a printable ASCII character")
	}
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 || math.IsNaN(lat) || math.IsNaN(lon) {
		return nil, errors.New("beacon coordinates are outside the valid latitude/longitude range")
	}
	latText := formatDM(lat, 2, 'N', 'S')
	lonText := formatDM(lon, 3, 'E', 'W')
	information := fmt.Sprintf("!%s%c%s%c%s", latText, table, lonText, symbol, strings.TrimSpace(comment))
	digis, err := parseAX25Path(path)
	if err != nil {
		return nil, err
	}
	return EncodeAX25UI(source, destination, digis, []byte(information))
}

func formatDM(value float64, degreeWidth int, positive, negative byte) string {
	hemi := positive
	if math.Signbit(value) {
		hemi = negative
	}
	abs := math.Abs(value)
	degrees := int(math.Floor(abs))
	minutes := math.Round((abs-float64(degrees))*60*100) / 100
	if minutes >= 60 {
		degrees++
		minutes = 0
	}
	return fmt.Sprintf("%0*d%05.2f%c", degreeWidth, degrees, minutes, hemi)
}

func parseAX25Path(path string) ([]AX25Address, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, nil
	}
	parts := strings.Split(path, ",")
	if len(parts) > 8 {
		return nil, errors.New("beacon path may contain at most eight digipeaters")
	}
	addresses := make([]AX25Address, 0, len(parts))
	for _, part := range parts {
		address, err := ParseAX25Call(part)
		if err != nil {
			return nil, fmt.Errorf("invalid beacon path entry %q: %w", part, err)
		}
		addresses = append(addresses, address)
	}
	return addresses, nil
}

// FillInDigipeat replaces the first unused path element with WIDE1-1 by our
// own station callsign and marks it repeated (the AX.25 H bit). It deliberately
// does not implement WIDEn-N decrementing or WIDE2 routing.
func FillInDigipeat(packet AX25Packet, ownCall string) (AX25Packet, bool) {
	if packet.Control != 0x03 || packet.PID != 0xF0 || len(packet.Digipeaters) == 0 {
		return packet, false
	}
	own, err := ParseAX25Call(ownCall)
	if err != nil {
		return packet, false
	}
	if strings.EqualFold(packet.Source.Callsign, own.Callsign) && packet.Source.SSID == own.SSID {
		return packet, false
	}
	for _, digi := range packet.Digipeaters {
		if strings.EqualFold(digi.Callsign, own.Callsign) && digi.SSID == own.SSID {
			return packet, false // do not repeat a packet which already passed this digi
		}
	}

	firstUnused := -1
	for i, digi := range packet.Digipeaters {
		if !digi.Repeated {
			firstUnused = i
			break
		}
	}
	if firstUnused < 0 {
		return packet, false
	}
	alias := packet.Digipeaters[firstUnused]
	if !strings.EqualFold(alias.Callsign, "WIDE1") || alias.SSID != 1 {
		return packet, false
	}
	packet.Digipeaters = append([]AX25Address(nil), packet.Digipeaters...)
	packet.Digipeaters[firstUnused] = AX25Address{Callsign: own.Callsign, SSID: own.SSID, Repeated: true}
	return packet, true
}

func parseCoordinateFlags(latText, lonText string) (float64, float64, error) {
	lat, err := strconv.ParseFloat(strings.TrimSpace(latText), 64)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid latitude %q", latText)
	}
	lon, err := strconv.ParseFloat(strings.TrimSpace(lonText), 64)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid longitude %q", lonText)
	}
	if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lon) || math.IsInf(lon, 0) || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return 0, 0, errors.New("latitude must be -90..90 and longitude -180..180")
	}
	return lat, lon, nil
}
