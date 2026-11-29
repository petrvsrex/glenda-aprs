package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

type APRSDecoded struct {
	Type         string
	Object       string
	Detail       string
	Weather      WeatherData
	HasWeather   bool
	Latitude     float64
	Longitude    float64
	HasPosition  bool
	Timestamp    time.Time
	HasTimestamp bool
	SymbolTable  byte
	SymbolCode   byte
}

// WeatherData stores conventional APRS weather values in their native
// protocol units. Conversion to metric units belongs in the output formatter.
// Wind speed and gust are mph, temperature is Fahrenheit, precipitation is
// inches, pressure is hPa, and humidity is percent.
type WeatherData struct {
	WindDirectionDeg int
	HasWindDirection bool
	WindSpeedMPH     float64
	HasWindSpeed     bool
	GustMPH          float64
	HasGust          bool
	TemperatureF     float64
	HasTemperature   bool
	RainLastHourIn   float64
	HasRainLastHour  bool
	RainLast24HIn    float64
	HasRainLast24H   bool
	RainTodayIn      float64
	HasRainToday     bool
	HumidityPercent  int
	HasHumidity      bool
	PressureHPA      float64
	HasPressure      bool
	StationTimestamp string // MMDDHHMM from a positionless weather report; no timezone is specified.
	RawText          string // Retained for weather-symbol packets without decodable measurements.
}

func (w WeatherData) HasMeasurements() bool {
	return w.HasWindDirection || w.HasWindSpeed || w.HasGust || w.HasTemperature ||
		w.HasRainLastHour || w.HasRainLast24H || w.HasRainToday || w.HasHumidity || w.HasPressure
}

// HasNonWindMeasurements is used when identifying weather packets from
// otherwise ordinary position comments. A course/speed extension alone must
// not turn a vehicle position packet into a weather report.
func (w WeatherData) HasNonWindMeasurements() bool {
	return w.HasGust || w.HasTemperature || w.HasRainLastHour || w.HasRainLast24H ||
		w.HasRainToday || w.HasHumidity || w.HasPressure
}

// DecodeAPRS interprets the APRS information field. It handles the main APRS
// packet families, including uncompressed/compressed positions and Mic-E.
// Unknown or malformed payloads remain visible as OTHER instead of being lost.
func DecodeAPRS(packet AX25Packet, received time.Time) APRSDecoded {
	result := APRSDecoded{Type: "OTHER", Detail: printablePayload(packet.Payload), Timestamp: received}
	if packet.Control != 0x03 || packet.PID != 0xF0 || len(packet.Payload) == 0 {
		result.Detail = packet.APRSLine()
		return result
	}
	data := packet.Payload

	// Third-party traffic carries a complete inner TNC2 packet after '}'.
	if data[0] == '}' {
		inner := strings.TrimSpace(string(data[1:]))
		if colon := strings.IndexByte(inner, ':'); colon >= 0 {
			result.Type = "THIRDPTY"
			result.Detail = inner
			innerPacket := AX25Packet{Control: 0x03, PID: 0xF0, Payload: []byte(inner[colon+1:])}
			header := inner[:colon]
			if gt := strings.IndexByte(header, '>'); gt >= 0 {
				from, route := header[:gt], header[gt+1:]
				result.Object = from
				to := strings.SplitN(route, ",", 2)[0]
				if source, err := ParseAX25Call(from); err == nil {
					innerPacket.Source = source
				}
				if destination, err := ParseAX25Call(to); err == nil {
					innerPacket.Destination = destination
				}
			}
			nested := DecodeAPRS(innerPacket, received)
			result.HasPosition, result.Latitude, result.Longitude = nested.HasPosition, nested.Latitude, nested.Longitude
			result.Weather, result.HasWeather = nested.Weather, nested.HasWeather
			if nested.HasTimestamp {
				result.Timestamp, result.HasTimestamp = nested.Timestamp, true
			}
		}
		return result
	}

	switch data[0] {
	case '!', '=':
		result.Type = "POSITION"
		decodePositionBody(&result, data[1:], received)
	case '/', '@':
		result.Type = "POSITION"
		if len(data) >= 8 {
			if ts, ok := parseAPRSTimestamp(data[1:8], received); ok {
				result.Timestamp, result.HasTimestamp = ts, true
				decodePositionBody(&result, data[8:], received)
			} else {
				result.Detail = "invalid timestamp; " + result.Detail
			}
		} else {
			result.Detail = "short timestamped position: " + result.Detail
		}
	case '`', '\'', 0x1c, 0x1d:
		result.Type = "MIC-E"
		decodeMicE(&result, packet.Destination.Callsign, data)
	case ';':
		result.Type = "OBJECT"
		decodeObject(&result, data, received)
	case ')':
		result.Type = "ITEM"
		decodeItem(&result, data, received)
	case ':':
		result.Type = "MESSAGE"
		result.Detail = decodeMessage(data)
	case '>':
		result.Type = "STATUS"
		result.Detail = printablePayload(data[1:])
	case 'T':
		if len(data) > 1 && data[1] == '#' {
			result.Type = "TELEMETRY"
			result.Detail = decodeTelemetry(data)
		}
	case '_':
		result.Type = "WEATHER"
		result.Detail = "" // Render the decoded weather summary, not the raw APRS payload.
		result.Weather = decodePositionlessWeather(data[1:])
		result.HasWeather = true
	case '$':
		result.Type = "NMEA"
		decodeNMEA(&result, data, received)
	case '<':
		result.Type = "CAPABILITIES"
		result.Detail = printablePayload(data[1:])
	case '?':
		result.Type = "QUERY"
		result.Detail = printablePayload(data[1:])
	case '{':
		result.Type = "USER-DEFINED"
		result.Detail = printablePayload(data)
	default:
		result.Detail = printablePayload(data)
	}
	return result
}

func decodePositionBody(out *APRSDecoded, body []byte, received time.Time) {
	if len(body) >= 19 {
		lat, lon, ambiguous, err := parseAPRSPositionCoordinates(string(body[:8]), string(body[9:18]))
		if err == nil && body[8] != 0 && body[18] != 0 {
			out.Latitude, out.Longitude, out.HasPosition = lat, lon, true
			out.SymbolTable, out.SymbolCode = body[8], body[18]
			comment := printablePayload(body[19:])
			weather := parseWeatherFields(comment, true)
			isWeather := body[18] == '_' || weather.HasNonWindMeasurements()
			if isWeather {
				out.Type = "WEATHER"
				out.Weather = weather
				out.HasWeather = true
			}
			out.Detail = fmt.Sprintf("%.5f, %.5f %c%c", lat, lon, body[8], body[18])
			if ambiguous {
				out.Detail += " (ambiguous position; centre estimate)"
			}
			if isWeather && !weather.HasMeasurements() && comment != "" {
				out.Weather.RawText = comment
			}
			if comment != "" && !isWeather {
				out.Detail += " " + describePositionExtras(comment)
			}
			return
		}
	}
	if len(body) >= 13 {
		if lat, lon, table, symbol, ok := decodeCompressedPosition(body); ok {
			out.Latitude, out.Longitude, out.HasPosition = lat, lon, true
			out.SymbolTable, out.SymbolCode = table, symbol
			comment := printablePayload(body[13:])
			out.Detail = fmt.Sprintf("%.5f, %.5f %c%c", lat, lon, table, symbol)
			weather := parseWeatherFields(comment, false)
			isWeather := symbol == '_' || weather.HasNonWindMeasurements()
			if isWeather {
				// In compressed position reports the two bytes at [10:12]
				// encode wind direction and speed. The speed is logarithmic
				// and expressed in knots by the APRS compressed-position format.
				compressedWind := decodeCompressedWeatherWind(body[10], body[11])
				if compressedWind.HasWindDirection {
					weather.WindDirectionDeg = compressedWind.WindDirectionDeg
					weather.HasWindDirection = true
				}
				if compressedWind.HasWindSpeed {
					weather.WindSpeedMPH = compressedWind.WindSpeedMPH
					weather.HasWindSpeed = true
				}
				out.Type = "WEATHER"
				out.Weather = weather
				out.HasWeather = true
				if !weather.HasMeasurements() && comment != "" {
					out.Weather.RawText = comment
				}
			} else if extension := decodeCompressedExtension(body[10], body[11]); extension != "" {
				out.Detail += "; " + extension
			}
			if comment != "" && !isWeather {
				out.Detail += " " + describePositionExtras(comment)
			}
			return
		}
	}
	out.Detail = "unrecognised position: " + printablePayload(body)
}

func parseAPRSPositionCoordinates(latitudeText, longitudeText string) (float64, float64, bool, error) {
	lat := []byte(latitudeText)
	lon := []byte(longitudeText)
	ambiguous := false
	switch {
	case lat[6] == '_' && lat[5] != '_' && lat[3] != '_' && lat[2] != '_':
		lat[6], lon[7] = '5', '5'
		ambiguous = true
	case lat[5] == '_' && lat[6] == '_' && lat[3] != '_' && lat[2] != '_':
		copy(lat[5:7], "50")
		copy(lon[6:8], "50")
		ambiguous = true
	case lat[3] == '_' && lat[5] == '_' && lat[6] == '_' && lat[2] != '_':
		lat[3], lon[4] = '5', '5'
		copy(lat[5:7], "00")
		copy(lon[6:8], "00")
		ambiguous = true
	case lat[2] == '_' && lat[3] == '_' && lat[5] == '_' && lat[6] == '_':
		copy(lat[2:4], "30")
		copy(lon[3:5], "30")
		copy(lat[5:7], "00")
		copy(lon[6:8], "00")
		ambiguous = true
	}
	latValue, err := parseAPRSCoordinate(string(lat), true)
	if err != nil {
		return 0, 0, false, err
	}
	lonValue, err := parseAPRSCoordinate(string(lon), false)
	if err != nil {
		return 0, 0, false, err
	}
	return latValue, lonValue, ambiguous, nil
}

func decodeNMEA(out *APRSDecoded, data []byte, received time.Time) {
	text := strings.TrimSpace(printablePayload(data))
	out.Detail = text
	fields := strings.Split(text, ",")
	if len(fields) < 7 {
		return
	}
	typeID := fields[0]
	var lat, lon float64
	var err error
	switch {
	case strings.HasSuffix(typeID, "RMC") && len(fields) >= 10:
		if fields[2] != "A" {
			return
		}
		lat, err = parseNMEACoord(fields[3], fields[4], true)
		if err == nil {
			lon, err = parseNMEACoord(fields[5], fields[6], false)
		}
		if dateTime, ok := parseNMEARMCDateTime(fields[1], fields[9]); ok {
			out.Timestamp, out.HasTimestamp = dateTime, true
		}
	case strings.HasSuffix(typeID, "GGA") && len(fields) >= 10:
		if fields[6] == "0" || fields[6] == "" {
			return
		}
		lat, err = parseNMEACoord(fields[2], fields[3], true)
		if err == nil {
			lon, err = parseNMEACoord(fields[4], fields[5], false)
		}
	case strings.HasSuffix(typeID, "GLL") && len(fields) >= 7:
		if fields[6] != "A" {
			return
		}
		lat, err = parseNMEACoord(fields[1], fields[2], true)
		if err == nil {
			lon, err = parseNMEACoord(fields[3], fields[4], false)
		}
	default:
		return
	}
	if err == nil {
		out.Latitude, out.Longitude, out.HasPosition = lat, lon, true
		out.Detail = fmt.Sprintf("%.5f, %.5f; %s", lat, lon, text)
		if strings.HasSuffix(typeID, "RMC") && len(fields) > 8 {
			out.Detail += fmt.Sprintf("; %.1f kn / %s°", parseFloatOrZero(fields[7]), fields[8])
		}
	}
	_ = received
}

func parseNMEACoord(value, hemisphere string, latitude bool) (float64, error) {
	v, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, fmt.Errorf("invalid NMEA coordinate %q", value)
	}
	degrees := math.Floor(v / 100)
	minutes := v - degrees*100
	limit := 180.0
	if latitude {
		limit = 90
	}
	if minutes < 0 || minutes >= 60 || degrees > limit || (degrees == limit && minutes > 0) {
		return 0, fmt.Errorf("invalid NMEA coordinate %q", value)
	}
	result := degrees + minutes/60
	if (latitude && hemisphere == "S") || (!latitude && hemisphere == "W") {
		result = -result
	} else if (latitude && hemisphere != "N") || (!latitude && hemisphere != "E") {
		return 0, fmt.Errorf("invalid NMEA hemisphere %q", hemisphere)
	}
	return result, nil
}

func parseNMEARMCDateTime(clock, date string) (time.Time, bool) {
	if len(clock) < 6 || len(date) != 6 {
		return time.Time{}, false
	}
	hour, e1 := strconv.Atoi(clock[0:2])
	minute, e2 := strconv.Atoi(clock[2:4])
	second, e3 := strconv.Atoi(clock[4:6])
	day, e4 := strconv.Atoi(date[0:2])
	month, e5 := strconv.Atoi(date[2:4])
	year, e6 := strconv.Atoi(date[4:6])
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || e6 != nil {
		return time.Time{}, false
	}
	if year >= 80 {
		year += 1900
	} else {
		year += 2000
	}
	t := time.Date(year, time.Month(month), day, hour, minute, second, 0, time.UTC)
	if t.Month() != time.Month(month) || t.Day() != day || hour > 23 || minute > 59 || second > 60 {
		return time.Time{}, false
	}
	return t, true
}

func parseFloatOrZero(value string) float64 {
	v, _ := strconv.ParseFloat(value, 64)
	return v
}

func parseAPRSCoordinate(value string, latitude bool) (float64, error) {
	degreeWidth := 3
	if latitude {
		degreeWidth = 2
	}
	dot := degreeWidth + 2
	if len(value) != dot+4 || value[dot] != '.' {
		return 0, fmt.Errorf("invalid coordinate %q", value)
	}
	for i, c := range value {
		if i == dot || i == len(value)-1 {
			continue
		}
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("invalid coordinate %q", value)
		}
	}
	degrees, _ := strconv.Atoi(value[:degreeWidth])
	minutes, _ := strconv.ParseFloat(value[degreeWidth:len(value)-1], 64)
	if minutes >= 60 {
		return 0, fmt.Errorf("minutes out of range in %q", value)
	}
	limit := 180
	if latitude {
		limit = 90
	}
	if degrees > limit || (degrees == limit && minutes > 0) {
		return 0, fmt.Errorf("degrees out of range in %q", value)
	}
	coordinate := float64(degrees) + minutes/60.0
	hemi := value[len(value)-1]
	if latitude {
		if hemi == 'S' {
			coordinate = -coordinate
		} else if hemi != 'N' {
			return 0, fmt.Errorf("invalid latitude hemisphere in %q", value)
		}
	} else {
		if hemi == 'W' {
			coordinate = -coordinate
		} else if hemi != 'E' {
			return 0, fmt.Errorf("invalid longitude hemisphere in %q", value)
		}
	}
	return coordinate, nil
}

func decodeCompressedPosition(body []byte) (lat, lon float64, table, symbol byte, ok bool) {
	// Compressed report: table(1), latitude(4), longitude(4), symbol(1),
	// compressed course/speed or range(2), compression type(1).
	if len(body) < 13 || !isSymbolTable(body[0]) {
		return 0, 0, 0, 0, false
	}
	y, okY := decodeBase91(body[1:5])
	x, okX := decodeBase91(body[5:9])
	if !okY || !okX {
		return 0, 0, 0, 0, false
	}
	lat = 90.0 - float64(y)/380926.0
	lon = -180.0 + float64(x)/190463.0
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return 0, 0, 0, 0, false
	}
	return lat, lon, body[0], body[9], true
}

func decodeCompressedExtension(courseByte, speedByte byte) string {
	// The two base-91 bytes encode course/speed, or a range when the
	// course byte is '{'. These fields are optional in compressed reports.
	if courseByte < 33 || courseByte > 123 || speedByte < 33 || speedByte > 123 {
		return ""
	}
	courseValue := int(courseByte - 33)
	speedValue := int(speedByte - 33)
	if courseValue == 90 {
		rangeMiles := 2 * math.Pow(1.08, float64(speedValue))
		return fmt.Sprintf("range %.1f mi", rangeMiles)
	}
	if courseValue > 89 || speedValue > 89 {
		return ""
	}
	course := courseValue * 4
	speed := math.Pow(1.08, float64(speedValue)) - 1
	return fmt.Sprintf("course %d°, speed %.1f kn", course, speed)
}

func decodeBase91(data []byte) (int64, bool) {
	var value int64
	for _, b := range data {
		if b < 33 || b > 123 {
			return 0, false
		}
		value = value*91 + int64(b-33)
	}
	return value, true
}

func isSymbolTable(b byte) bool {
	return b == '/' || b == '\\' || (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z')
}

func decodeMicE(out *APRSDecoded, destination string, data []byte) {
	if len(data) < 9 || len(destination) < 6 {
		out.Detail = "short or invalid Mic-E packet: " + printablePayload(data)
		return
	}
	dest := strings.ToUpper(destination[:6])
	latDigits := make([]byte, 6)
	messageBits := 0
	custom := false
	ambiguous := false
	for i := 0; i < 6; i++ {
		digit, bit, style, isAmbiguous, ok := micEDigit(dest[i])
		if !ok {
			out.Detail = "invalid Mic-E destination " + dest + ": " + printablePayload(data)
			return
		}
		latDigits[i] = byte('0' + digit)
		if i < 3 {
			messageBits = (messageBits << 1) | bit
			if style == "custom" && bit == 1 {
				custom = true
			}
			if style == "standard" && bit == 1 && custom {
				// Mixed styles are not a standard/custom message code.
				custom = false
			}
		}
		if isAmbiguous {
			ambiguous = true
		}
	}

	latDeg, _ := strconv.Atoi(string(latDigits[:2]))
	latMin, _ := strconv.Atoi(string(latDigits[2:4]))
	latHundredths, _ := strconv.Atoi(string(latDigits[4:6]))
	if latMin >= 60 || latDeg > 90 {
		out.Detail = "invalid Mic-E latitude"
		return
	}
	lat := float64(latDeg) + (float64(latMin)+float64(latHundredths)/100.0)/60.0
	if dest[3] >= '0' && dest[3] <= '9' || dest[3] == 'L' {
		lat = -lat
	} else if !(dest[3] >= 'P' && dest[3] <= 'Y') && dest[3] != 'Z' {
		out.Detail = "invalid Mic-E north/south flag"
		return
	}

	longitudeOffset100 := (dest[4] >= 'P' && dest[4] <= 'Y') || dest[4] == 'Z'
	longitudeWest := (dest[5] >= 'P' && dest[5] <= 'Y') || dest[5] == 'Z'
	lon, ok := decodeMicELongitude(data[1], data[2], data[3], longitudeOffset100, longitudeWest)
	if !ok {
		out.Detail = "invalid Mic-E longitude"
		return
	}

	sp := int(data[4]) - 28
	if sp >= 80 {
		sp -= 80
	}
	dc := int(data[5]) - 28
	se := int(data[6]) - 28
	speed := sp*10 + dc/10
	course := (dc%10-4)*100 + se
	if speed >= 800 {
		speed -= 800
	}
	if course >= 400 {
		course -= 400
	}
	message := micEMessage(messageBits, custom)
	out.Latitude, out.Longitude, out.HasPosition = lat, lon, true
	out.SymbolCode, out.SymbolTable = data[7], data[8]
	out.Detail = fmt.Sprintf("%.5f, %.5f %c%c; %s; %d kn / %03d°", lat, lon, data[8], data[7], message, speed, course)
	if ambiguous {
		out.Detail += " (ambiguous position; approximate)"
	}
	status := strings.TrimSpace(printablePayload(data[9:]))
	if status != "" {
		out.Detail += "; " + status
	}
}

// decodeMicELongitude decodes the three Mic-E longitude bytes. The +100
// longitude offset from the destination address MUST be applied before the
// special 180..189 and 190..199 folds. Applying the folds first rejects valid
// positions in the 0..9E/W and 100..109E/W bands.
func decodeMicELongitude(degreesByte, minutesByte, hundredthsByte byte, offset100, west bool) (float64, bool) {
	// These are the encoded byte ranges defined by the Mic-E protocol. The
	// hundredths byte may be a control byte (for example 0x1c), so do not
	// require printable ASCII here.
	if degreesByte < 38 || degreesByte > 127 ||
		minutesByte < 38 || minutesByte > 97 ||
		hundredthsByte < 28 || hundredthsByte > 127 {
		return 0, false
	}

	degrees := int(degreesByte) - 28
	if offset100 {
		degrees += 100
	}
	if degrees >= 190 && degrees <= 199 {
		degrees -= 190
	} else if degrees >= 180 && degrees <= 189 {
		degrees -= 80
	}

	minutes := int(minutesByte) - 28
	if minutes >= 60 {
		minutes -= 60
	}
	hundredths := int(hundredthsByte) - 28

	if degrees < 0 || degrees > 180 || minutes < 0 || minutes >= 60 ||
		hundredths < 0 || hundredths > 99 ||
		(degrees == 180 && (minutes != 0 || hundredths != 0)) {
		return 0, false
	}

	longitude := float64(degrees) + (float64(minutes)+float64(hundredths)/100.0)/60.0
	if west {
		longitude = -longitude
	}
	return longitude, true
}

func micEDigit(c byte) (digit, bit int, style string, ambiguous, ok bool) {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0'), 0, "", false, true
	case c >= 'A' && c <= 'J':
		return int(c - 'A'), 1, "custom", false, true
	case c >= 'P' && c <= 'Y':
		return int(c - 'P'), 1, "standard", false, true
	case c == 'K':
		return 5, 1, "custom", true, true
	case c == 'L':
		return 5, 0, "", true, true
	case c == 'Z':
		return 5, 1, "standard", true, true
	default:
		return 0, 0, "", false, false
	}
}

func micEMessage(bits int, custom bool) string {
	if custom {
		if bits == 0 {
			return "Emergency"
		}
		return fmt.Sprintf("Custom-%d", 7-bits)
	}
	messages := []string{"Emergency", "Priority", "Special", "Committed", "Returning", "In Service", "En Route", "Off Duty"}
	if bits < 0 || bits >= len(messages) {
		return "Unknown Mic-E message"
	}
	return messages[bits]
}

func decodeObject(out *APRSDecoded, data []byte, received time.Time) {
	if len(data) < 18 {
		out.Detail = "short object: " + printablePayload(data)
		return
	}
	out.Object = strings.TrimSpace(string(data[1:10]))
	if data[10] == '_' {
		out.Detail = "killed object " + out.Object
		return
	}
	if ts, ok := parseAPRSTimestamp(data[11:18], received); ok {
		out.Timestamp, out.HasTimestamp = ts, true
	}
	decodePositionBody(out, data[18:], received)
	out.Type = "OBJECT"
	out.Detail = out.Object + ": " + out.Detail
}

func decodeItem(out *APRSDecoded, data []byte, received time.Time) {
	end := -1
	for i := 1; i < len(data); i++ {
		if data[i] == '!' || data[i] == '_' {
			end = i
			break
		}
	}
	if end < 2 {
		out.Detail = "invalid item: " + printablePayload(data)
		return
	}
	out.Object = strings.TrimSpace(string(data[1:end]))
	if data[end] == '_' {
		out.Detail = "killed item " + out.Object
		return
	}
	decodePositionBody(out, data[end+1:], received)
	out.Type = "ITEM"
	out.Detail = out.Object + ": " + out.Detail
}

func decodeMessage(data []byte) string {
	if len(data) < 11 || data[10] != ':' {
		return printablePayload(data)
	}
	to := strings.TrimSpace(string(data[1:10]))
	body := printablePayload(data[11:])
	kind := "message"
	if strings.HasPrefix(body, "ack") {
		kind = "ack"
	} else if strings.HasPrefix(body, "rej") {
		kind = "rejection"
	} else if strings.HasPrefix(to, "BLN") {
		kind = "bulletin"
	}
	return fmt.Sprintf("%s to %s: %s", kind, to, body)
}

func decodeTelemetry(data []byte) string {
	text := strings.TrimSpace(printablePayload(data))
	if len(text) < 3 || !strings.HasPrefix(text, "T#") {
		return text
	}
	fields := strings.Split(text[2:], ",")
	if len(fields) < 6 {
		return text
	}
	parts := []string{fmt.Sprintf("seq %s", strings.TrimSpace(fields[0]))}
	for i := 1; i <= 5 && i < len(fields); i++ {
		parts = append(parts, fmt.Sprintf("A%d=%s", i, strings.TrimSpace(fields[i])))
	}
	if len(fields) > 6 {
		parts = append(parts, "digital="+strings.TrimSpace(fields[6]))
	}
	return strings.Join(parts, " ") + " [" + text + "]"
}

func decodePositionlessWeather(data []byte) WeatherData {
	text := strings.TrimSpace(printablePayload(data))
	weather := WeatherData{}
	// Positionless weather reports start with an eight-character MMDDHHMM
	// station-local timestamp. It has no timezone, so keep it as text instead
	// of incorrectly converting it to the receiver's local time.
	if len(text) >= 8 && validWeatherTimestamp(text[:8]) {
		weather.StationTimestamp = text[:8]
		text = text[8:]
	}
	parsed := parseWeatherFields(text, false)
	parsed.StationTimestamp = weather.StationTimestamp
	if !parsed.HasMeasurements() {
		parsed.RawText = text
	}
	return parsed
}

func validWeatherTimestamp(text string) bool {
	if len(text) != 8 || !allDigits(text) {
		return false
	}
	month, _ := strconv.Atoi(text[0:2])
	day, _ := strconv.Atoi(text[2:4])
	hour, _ := strconv.Atoi(text[4:6])
	minute, _ := strconv.Atoi(text[6:8])
	return month >= 1 && month <= 12 && day >= 1 && day <= 31 && hour <= 23 && minute <= 59
}

// parseWeatherFields decodes conventional APRS weather fields. If windPrefix
// is true, a complete weather report's leading ddd/sss extension is parsed
// before the letter-prefixed weather fields. Conventional APRS units are kept
// here; conversion to metric takes place only in the presentation layer.
func parseWeatherFields(text string, windPrefix bool) WeatherData {
	text = strings.TrimSpace(text)
	weather := WeatherData{}
	if windPrefix && len(text) >= 7 && text[3] == '/' {
		if allDigits(text[:3]) {
			if direction, err := strconv.Atoi(text[:3]); err == nil && direction <= 360 {
				weather.WindDirectionDeg = direction
				weather.HasWindDirection = true
			}
		}
		if allDigits(text[4:7]) {
			if speed, err := strconv.Atoi(text[4:7]); err == nil {
				weather.WindSpeedMPH = float64(speed)
				weather.HasWindSpeed = true
			}
		}
		text = text[7:]
	}

	for i := 0; i < len(text); {
		key := text[i]
		if key == 'w' {
			// Optional weather-unit/software identifier and any trailing text.
			break
		}
		width := weatherFieldWidth(key)
		if width == 0 || i+1+width > len(text) {
			i++
			continue
		}
		raw := text[i+1 : i+1+width]
		set := false
		switch key {
		case 'c':
			if value, ok := parseUnsignedWeatherField(raw); ok && value <= 360 {
				weather.WindDirectionDeg, weather.HasWindDirection = value, true
				set = true
			}
		case 's':
			if value, ok := parseUnsignedWeatherField(raw); ok {
				weather.WindSpeedMPH, weather.HasWindSpeed = float64(value), true
				set = true
			}
		case 'g':
			if value, ok := parseUnsignedWeatherField(raw); ok {
				weather.GustMPH, weather.HasGust = float64(value), true
				set = true
			}
		case 't':
			if value, err := strconv.ParseFloat(raw, 64); err == nil {
				weather.TemperatureF, weather.HasTemperature = value, true
				set = true
			}
		case 'r':
			if value, ok := parseUnsignedWeatherField(raw); ok {
				weather.RainLastHourIn, weather.HasRainLastHour = float64(value)/100, true
				set = true
			}
		case 'p':
			if value, ok := parseUnsignedWeatherField(raw); ok {
				weather.RainLast24HIn, weather.HasRainLast24H = float64(value)/100, true
				set = true
			}
		case 'P':
			if value, ok := parseUnsignedWeatherField(raw); ok {
				weather.RainTodayIn, weather.HasRainToday = float64(value)/100, true
				set = true
			}
		case 'h':
			if value, ok := parseUnsignedWeatherField(raw); ok && value <= 100 {
				if value == 0 {
					value = 100 // APRS encodes 100% humidity as h00.
				}
				weather.HumidityPercent, weather.HasHumidity = value, true
				set = true
			}
		case 'b':
			if value, ok := parseUnsignedWeatherField(raw); ok {
				weather.PressureHPA, weather.HasPressure = float64(value)/10, true
				set = true
			}
		}
		// Consume the whole fixed-width field even when its value is missing
		// (for example t... or g   ). This prevents its contents being
		// interpreted as unrelated field markers.
		_ = set
		i += width + 1
	}
	return weather
}

func weatherFieldWidth(key byte) int {
	switch key {
	case 'c', 's', 'g', 't', 'r', 'p', 'P':
		return 3
	case 'h':
		return 2
	case 'b':
		return 5
	default:
		return 0
	}
}

func parseUnsignedWeatherField(raw string) (int, bool) {
	if !allDigits(raw) {
		return 0, false
	}
	value, err := strconv.Atoi(raw)
	return value, err == nil
}

func decodeCompressedWeatherWind(directionByte, speedByte byte) WeatherData {
	weather := WeatherData{}
	if directionByte < 33 || directionByte > 122 || speedByte < 33 || speedByte > 122 {
		return weather
	}
	directionCode := int(directionByte - 33)
	speedCode := int(speedByte - 33)
	if directionCode > 89 || speedCode > 89 {
		return weather
	}
	weather.WindDirectionDeg = directionCode * 4
	weather.HasWindDirection = true
	// APRS compressed-position speed is logarithmically encoded in knots.
	speedKnots := math.Pow(1.08, float64(speedCode)) - 1
	weather.WindSpeedMPH = speedKnots * 1.150779448
	weather.HasWindSpeed = true
	return weather
}

func describePositionExtras(comment string) string {
	comment = strings.TrimSpace(comment)
	if comment == "" {
		return ""
	}
	parts := make([]string, 0, 4)
	if len(comment) >= 7 && comment[3] == '/' && allDigits(comment[:3]) && allDigits(comment[4:7]) {
		course, _ := strconv.Atoi(comment[:3])
		speed, _ := strconv.Atoi(comment[4:7])
		parts = append(parts, fmt.Sprintf("course %d°, speed %d kn", course, speed))
		comment = strings.TrimSpace(comment[7:])
	}
	if at := strings.Index(comment, "/A="); at >= 0 && len(comment) >= at+9 {
		altitude := comment[at+3 : at+9]
		if allDigits(altitude) {
			parts = append(parts, "altitude "+altitude+" ft")
		}
	}
	if comment != "" {
		parts = append(parts, comment)
	}
	return strings.Join(parts, "; ")
}

func allDigits(text string) bool {
	if text == "" {
		return false
	}
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	return true
}

func printablePayload(data []byte) string {
	var b strings.Builder
	for _, c := range data {
		if c == '\r' || c == '\n' || c == '\t' || (c >= 32 && c <= 126) {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "\\x%02X", c)
		}
	}
	return strings.TrimSpace(b.String())
}

func parseAPRSTimestamp(raw []byte, reference time.Time) (time.Time, bool) {
	if len(raw) != 7 {
		return time.Time{}, false
	}
	s := string(raw)
	ref := reference.UTC()
	if s[6] == 'z' || s[6] == '/' {
		day, e1 := strconv.Atoi(s[0:2])
		hour, e2 := strconv.Atoi(s[2:4])
		minute, e3 := strconv.Atoi(s[4:6])
		if e1 != nil || e2 != nil || e3 != nil || day < 1 || day > 31 || hour > 23 || minute > 59 {
			return time.Time{}, false
		}
		var best time.Time
		bestDelta := time.Duration(1<<63 - 1)
		for monthOffset := -1; monthOffset <= 1; monthOffset++ {
			base := time.Date(ref.Year(), ref.Month()+time.Month(monthOffset), 1, 0, 0, 0, 0, time.UTC)
			candidate := time.Date(base.Year(), base.Month(), day, hour, minute, 0, 0, time.UTC)
			if candidate.Month() != base.Month() {
				continue
			}
			delta := candidate.Sub(ref)
			if delta < 0 {
				delta = -delta
			}
			if delta < bestDelta {
				best, bestDelta = candidate, delta
			}
		}
		return best, !best.IsZero()
	}
	if s[6] == 'h' {
		hour, e1 := strconv.Atoi(s[0:2])
		minute, e2 := strconv.Atoi(s[2:4])
		second, e3 := strconv.Atoi(s[4:6])
		if e1 != nil || e2 != nil || e3 != nil || hour > 23 || minute > 59 || second > 59 {
			return time.Time{}, false
		}
		candidate := time.Date(ref.Year(), ref.Month(), ref.Day(), hour, minute, second, 0, time.UTC)
		if candidate.Sub(ref) > 6*time.Hour {
			candidate = candidate.AddDate(0, 0, -1)
		} else if ref.Sub(candidate) > 18*time.Hour {
			candidate = candidate.AddDate(0, 0, 1)
		}
		return candidate, true
	}
	return time.Time{}, false
}

func DistanceKM(lat1, lon1, lat2, lon2 float64) float64 {
	const earthRadiusKM = 6371.0088
	toRad := math.Pi / 180
	dLat := (lat2 - lat1) * toRad
	dLon := (lon2 - lon1) * toRad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*toRad)*math.Cos(lat2*toRad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	// Floating-point rounding can move the haversine term a few ULPs
	// outside [0,1], especially for antipodal points.
	a = math.Max(0, math.Min(1, a))
	return earthRadiusKM * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
