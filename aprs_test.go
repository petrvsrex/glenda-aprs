package main

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"
)

func TestDecodeUncompressedPosition(t *testing.T) {
	p := AX25Packet{Control: 0x03, PID: 0xF0, Payload: []byte("!5213.25N/00539.10E#home")}
	d := DecodeAPRS(p, time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC))
	if !d.HasPosition {
		t.Fatalf("expected position, got detail %q", d.Detail)
	}
	if math.Abs(d.Latitude-52.2208333) > 0.00001 || math.Abs(d.Longitude-5.6516667) > 0.00001 {
		t.Fatalf("unexpected coordinates: %.7f, %.7f", d.Latitude, d.Longitude)
	}
	if d.Type != "POSITION" || !strings.Contains(d.Detail, "home") {
		t.Fatalf("unexpected decoded report: %#v", d)
	}
}

func TestDecodeMicEReferenceExample(t *testing.T) {
	p := AX25Packet{
		Destination: AX25Address{Callsign: "S32U6T"},
		Control:     0x03,
		PID:         0xF0,
		Payload:     []byte{'\'', '(', '_', 'f', 'n', '"', 'O', '>', '/', 'M', 'i', 'c', '-', 'E'},
	}
	d := DecodeAPRS(p, time.Now())
	if !d.HasPosition {
		t.Fatalf("Mic-E position was not decoded: %q", d.Detail)
	}
	if math.Abs(d.Latitude-33.4273333) > 0.0001 || math.Abs(d.Longitude-(-12.129)) > 0.0001 {
		t.Fatalf("unexpected Mic-E position: %.7f, %.7f (%s)", d.Latitude, d.Longitude, d.Detail)
	}
	if !strings.Contains(d.Detail, "20 kn") || !strings.Contains(d.Detail, "251°") {
		t.Fatalf("Mic-E speed/course not decoded: %q", d.Detail)
	}
}

func TestDecodeMicELongitudeOffsetEastNearZeroFromPD2RLD(t *testing.T) {
	// APRS.fi packet from PD2RLD-4:
	// PD2RLD-4>U1USW7: `{5"l<0x1c>-/...`
	// Destination U1USW7 selects +100 degrees and east. The longitude
	// decodes to 5 degrees 25.06 minutes east.
	packet := AX25Packet{
		Destination: AX25Address{Callsign: "U1USW7"},
		Control:     0x03,
		PID:         0xF0,
		Payload:     []byte{'`', '{', '5', '"', 'l', 0x1c, '-', '/', '`'},
	}

	decoded := DecodeAPRS(packet, time.Now())
	if !decoded.HasPosition {
		t.Fatalf("valid Mic-E packet was rejected: %q", decoded.Detail)
	}
	wantLat := 51 + 53.77/60.0
	wantLon := 5 + 25.06/60.0
	if math.Abs(decoded.Latitude-wantLat) > 0.00001 || math.Abs(decoded.Longitude-wantLon) > 0.00001 {
		t.Fatalf("unexpected PD2RLD-4 position: got %.6f, %.6f; want %.6f, %.6f (%s)",
			decoded.Latitude, decoded.Longitude, wantLat, wantLon, decoded.Detail)
	}
}

func TestDecodeMicELongitudeOffsetEastNearZeroFromPD7EDI(t *testing.T) {
	// APRS.fi packet from PD7EDI-14:
	// PD7EDI-14>UQ1WR5: `z,<0x1e>l!Hk/...`
	// Destination UQ1WR5 selects +100 degrees and east. The longitude
	// decodes to 4 degrees 16.02 minutes east.
	packet := AX25Packet{
		Destination: AX25Address{Callsign: "UQ1WR5"},
		Control:     0x03,
		PID:         0xF0,
		Payload:     []byte{'`', 'z', ',', 0x1e, 'l', '!', 'H', 'k', '/', '`', '"', '3', 'u', '}', '_', '4'},
	}

	decoded := DecodeAPRS(packet, time.Now())
	if !decoded.HasPosition {
		t.Fatalf("valid Mic-E packet was rejected: %q", decoded.Detail)
	}
	wantLat := 51 + 17.25/60.0
	wantLon := 4 + 16.02/60.0
	if math.Abs(decoded.Latitude-wantLat) > 0.00001 || math.Abs(decoded.Longitude-wantLon) > 0.00001 {
		t.Fatalf("unexpected PD7EDI-14 position: got %.6f, %.6f; want %.6f, %.6f (%s)",
			decoded.Latitude, decoded.Longitude, wantLat, wantLon, decoded.Detail)
	}
}

func TestDecodeMicELongitudeSpecialDegreeRanges(t *testing.T) {
	tests := []struct {
		name       string
		degrees    byte
		minutes    byte
		hundredths byte
		offset100  bool
		west       bool
		want       float64
	}{
		{name: "ordinary degrees", degrees: 40, minutes: 53, hundredths: 34, want: 12 + 25.06/60.0},
		{name: "100 to 109 west", degrees: 113, minutes: 53, hundredths: 34, offset100: true, west: true, want: -(105 + 25.06/60.0)},
		{name: "110 to 179 west", degrees: 46, minutes: 53, hundredths: 34, offset100: true, west: true, want: -(118 + 25.06/60.0)},
		{name: "0 to 9 east", degrees: 123, minutes: 53, hundredths: 34, offset100: true, want: 5 + 25.06/60.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := decodeMicELongitude(tt.degrees, tt.minutes, tt.hundredths, tt.offset100, tt.west)
			if !ok {
				t.Fatalf("valid longitude bytes rejected")
			}
			if math.Abs(got-tt.want) > 0.00001 {
				t.Fatalf("longitude = %.7f, want %.7f", got, tt.want)
			}
		})
	}
}

func TestDecodeMicELongitudeRejectsInvalidEncodedBytes(t *testing.T) {
	invalid := []struct {
		name       string
		degrees    byte
		minutes    byte
		hundredths byte
	}{
		{name: "degree byte too low", degrees: 37, minutes: 53, hundredths: 34},
		{name: "degree byte too high", degrees: 128, minutes: 53, hundredths: 34},
		{name: "minute byte too low", degrees: 40, minutes: 37, hundredths: 34},
		{name: "minute byte too high", degrees: 40, minutes: 98, hundredths: 34},
		{name: "hundredths byte too low", degrees: 40, minutes: 53, hundredths: 27},
		{name: "hundredths byte too high", degrees: 40, minutes: 53, hundredths: 128},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			if _, ok := decodeMicELongitude(tt.degrees, tt.minutes, tt.hundredths, false, false); ok {
				t.Fatal("invalid encoded longitude bytes were accepted")
			}
		})
	}
}

func TestDecodeObjectAndTimestamp(t *testing.T) {
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	p := AX25Packet{Control: 0x03, PID: 0xF0, Payload: []byte(";OBJNAME  *181130z5213.25N/00539.10E#test")}
	d := DecodeAPRS(p, now)
	if d.Type != "OBJECT" || d.Object != "OBJNAME" || !d.HasPosition || !d.HasTimestamp {
		t.Fatalf("unexpected object decode: %#v", d)
	}
	if d.Timestamp.Hour() != 11 || d.Timestamp.Minute() != 30 {
		t.Fatalf("unexpected object timestamp: %s", d.Timestamp)
	}
}

func TestBuildBeaconAndDecodeAX25(t *testing.T) {
	wire, err := BuildBeacon("PD2ABC-1", "APGLEN", 51.95, 5.72, '/', '#', "glenda-aprs", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParseAX25(wire)
	if err != nil {
		t.Fatal(err)
	}
	if p.Source.String() != "PD2ABC-1" || p.Destination.String() != "APGLEN" {
		t.Fatalf("unexpected beacon addresses: %s>%s", p.Source, p.Destination)
	}
	if string(p.Payload) != "!5157.00N/00543.20E#glenda-aprs" {
		t.Fatalf("unexpected beacon payload: %q", string(p.Payload))
	}
}

func TestFillInDigipeaterOnlyWIDE1FirstUnused(t *testing.T) {
	p := AX25Packet{
		Source:      AX25Address{Callsign: "N0CALL"},
		Destination: AX25Address{Callsign: "APRS"},
		Digipeaters: []AX25Address{{Callsign: "WIDE1", SSID: 1}, {Callsign: "WIDE2", SSID: 1}},
		Control:     0x03,
		PID:         0xF0,
		Payload:     []byte("!5213.25N/00539.10E#"),
	}
	modified, ok := FillInDigipeat(p, "PD2ABC-1")
	if !ok || modified.Digipeaters[0].String() != "PD2ABC-1" || !modified.Digipeaters[0].Repeated {
		t.Fatalf("packet was not digipeated as expected: %#v, ok=%t", modified.Digipeaters, ok)
	}
	if _, ok := FillInDigipeat(modified, "PD2ABC-1"); ok {
		t.Fatal("packet must not be digipeated a second time by the same station")
	}
	p.Digipeaters[0].Repeated = true
	if _, ok := FillInDigipeat(p, "PD2ABC-1"); ok {
		t.Fatal("already used WIDE1-1 must not be digipeated")
	}
}

func TestKISSWriteAndReadFrame(t *testing.T) {
	payload := []byte{0x01, KISSFEND, 0x02, KISSFESC, 0x03}
	wire := EncodeKISS(0, KISSDataFrame, payload)
	frame, err := NewKISSDecoder(bytes.NewReader(wire)).ReadFrame()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(frame.Data, payload) {
		t.Fatalf("KISS round trip mismatch: % X", frame.Data)
	}
}

func TestDecodeCompressedPositionAndCourseSpeed(t *testing.T) {
	lat, lon := 52.2208333, 5.6516667
	y := int64(math.Round((90 - lat) * 380926))
	x := int64(math.Round((lon + 180) * 190463))
	body := []byte{'/'}
	body = append(body, encodeBase91ForTest(y, 4)...)
	body = append(body, encodeBase91ForTest(x, 4)...)
	body = append(body, '#', byte('!'+10), byte('!'+20), '/')
	body = append(body, []byte("compressed test")...)
	p := AX25Packet{Control: 0x03, PID: 0xF0, Payload: append([]byte{'!'}, body...)}
	d := DecodeAPRS(p, time.Now())
	if !d.HasPosition || math.Abs(d.Latitude-lat) > 0.00002 || math.Abs(d.Longitude-lon) > 0.00002 {
		t.Fatalf("unexpected compressed position: %#v", d)
	}
	if !strings.Contains(d.Detail, "course 40°") || !strings.Contains(d.Detail, "speed") {
		t.Fatalf("compressed course/speed missing: %q", d.Detail)
	}
}

func TestDecodeAmbiguousPosition(t *testing.T) {
	p := AX25Packet{Control: 0x03, PID: 0xF0, Payload: []byte("!5213.5_N/00539.1_E#ambiguous")}
	d := DecodeAPRS(p, time.Now())
	if !d.HasPosition || !strings.Contains(d.Detail, "ambiguous") {
		t.Fatalf("expected ambiguous position with centre estimate, got %#v", d)
	}
	wantLat := 52 + 13.55/60
	wantLon := 5 + 39.15/60
	if math.Abs(d.Latitude-wantLat) > 0.00001 || math.Abs(d.Longitude-wantLon) > 0.00001 {
		t.Fatalf("unexpected ambiguity centre: %.7f, %.7f", d.Latitude, d.Longitude)
	}
}

func TestDecodeNMEARMC(t *testing.T) {
	payload := []byte("$GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W*6A")
	p := AX25Packet{Control: 0x03, PID: 0xF0, Payload: payload}
	d := DecodeAPRS(p, time.Now())
	if !d.HasPosition || math.Abs(d.Latitude-48.1173) > 0.00001 || math.Abs(d.Longitude-11.5166667) > 0.00001 {
		t.Fatalf("unexpected NMEA RMC decode: %#v", d)
	}
	if !d.HasTimestamp || d.Timestamp.Year() != 1994 || d.Timestamp.Month() != time.March || d.Timestamp.Day() != 23 {
		t.Fatalf("unexpected NMEA timestamp: %#v", d)
	}
}

func encodeBase91ForTest(value int64, width int) []byte {
	out := make([]byte, width)
	for i := width - 1; i >= 0; i-- {
		out[i] = byte(value%91) + 33
		value /= 91
	}
	return out
}

func TestDistanceKMHandlesIdenticalAndAntipodalPoints(t *testing.T) {
	if got := DistanceKM(52, 5, 52, 5); math.Abs(got) > 1e-9 {
		t.Fatalf("distance to identical point = %f km", got)
	}
	got := DistanceKM(0, 0, 0, 180)
	if math.IsNaN(got) || math.Abs(got-20015.1) > 1 {
		t.Fatalf("unexpected antipodal distance: %f km", got)
	}
}

func TestParseNMEARejectsNonFiniteAndOutOfRangeCoordinates(t *testing.T) {
	for _, input := range []string{"NaN", "+Inf", "9000.001", "18100.000", "1260.000"} {
		if _, err := parseNMEACoord(input, "N", true); err == nil {
			t.Errorf("expected coordinate %q to be rejected", input)
		}
	}
}

func TestDecodePositionlessWeatherAndMetricFormatting(t *testing.T) {
	packet := AX25Packet{
		Control: 0x03,
		PID:     0xF0,
		Payload: []byte("_10090556c220s004g005t077r005p018P008h50b10154wRSW"),
	}
	decoded := DecodeAPRS(packet, time.Date(2026, 11, 24, 17, 0, 0, 0, time.UTC))
	if decoded.Type != "WEATHER" || decoded.HasPosition || !decoded.HasWeather {
		t.Fatalf("unexpected positionless weather classification: %#v", decoded)
	}
	if decoded.Weather.StationTimestamp != "10090556" {
		t.Fatalf("station timestamp = %q, want 10090556", decoded.Weather.StationTimestamp)
	}
	if !decoded.Weather.HasTemperature || decoded.Weather.TemperatureF != 77 {
		t.Fatalf("temperature was not retained in native APRS units: %#v", decoded.Weather)
	}
	if !decoded.Weather.HasWindSpeed || decoded.Weather.WindSpeedMPH != 4 {
		t.Fatalf("wind speed was not retained in mph: %#v", decoded.Weather)
	}

	got := formatAPRSDetail(decoded)
	if strings.Contains(got, "_10090556") {
		t.Fatalf("positionless weather output unexpectedly includes raw APRS payload: %q", got)
	}
	for _, want := range []string{
		"station time 10/09 05:56",
		"wind 220°/6.4 km/h",
		"gust 8.0 km/h",
		"temperature 25.0°C",
		"rain 1h 1.3 mm",
		"rain 24h 4.6 mm",
		"rain today 2.0 mm",
		"humidity 50%",
		"pressure 1015.4 hPa",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("weather detail %q does not contain %q", got, want)
		}
	}
}

func TestDecodeCompleteWeatherWithPosition(t *testing.T) {
	packet := AX25Packet{
		Control: 0x03,
		PID:     0xF0,
		Payload: []byte("!4903.50N/07201.75W_220/004g005t-07r000p015P012h72b09900wRSW"),
	}
	decoded := DecodeAPRS(packet, time.Now())
	if decoded.Type != "WEATHER" || !decoded.HasPosition || !decoded.HasWeather {
		t.Fatalf("complete weather report was not classified correctly: %#v", decoded)
	}
	if math.Abs(decoded.Latitude-(49+3.5/60)) > 0.00001 || math.Abs(decoded.Longitude-(-72-1.75/60)) > 0.00001 {
		t.Fatalf("unexpected weather position: %.6f, %.6f", decoded.Latitude, decoded.Longitude)
	}
	if !decoded.Weather.HasTemperature || decoded.Weather.TemperatureF != -7 {
		t.Fatalf("negative Fahrenheit temperature was not decoded: %#v", decoded.Weather)
	}
	got := formatAPRSDetail(decoded)
	for _, want := range []string{"220°/6.4 km/h", "gust 8.0 km/h", "temperature -21.7°C", "rain 24h 3.8 mm", "rain today 3.0 mm", "humidity 72%", "pressure 990.0 hPa"} {
		if !strings.Contains(got, want) {
			t.Errorf("weather detail %q does not contain %q", got, want)
		}
	}
}

func TestWeatherObjectKeepsObjectIdentityAndWeatherDetails(t *testing.T) {
	packet := AX25Packet{
		Source:  AX25Address{Callsign: "N0WX"},
		Control: 0x03,
		PID:     0xF0,
		Payload: []byte(";WX-KRAKOW*282000z5003.50N/01956.75E_220/004g005t068h72b10132"),
	}
	decoded := DecodeAPRS(packet, time.Date(2026, 11, 28, 20, 5, 0, 0, time.UTC))
	if decoded.Type != "OBJECT" || decoded.Object != "WX-KRAKOW" || !decoded.HasPosition || !decoded.HasWeather {
		t.Fatalf("weather object lost its object identity or weather data: %#v", decoded)
	}
	if got := formatAPRSIdentity(packet.Source.String(), decoded); got != "N0WX" {
		t.Fatalf("unexpected weather object CALL: %q", got)
	}
	if got := formatAPRSDetail(decoded); !strings.Contains(got, "WX-KRAKOW:") || !strings.Contains(got, "temperature 20.0°C") {
		t.Fatalf("weather object details do not include metric temperature: %q", got)
	}
}

func TestOrdinaryPositionCourseSpeedIsNotWeather(t *testing.T) {
	packet := AX25Packet{
		Control: 0x03,
		PID:     0xF0,
		Payload: []byte("!4903.50N/07201.75E>220/004"),
	}
	decoded := DecodeAPRS(packet, time.Now())
	if decoded.Type != "POSITION" || decoded.HasWeather {
		t.Fatalf("ordinary course/speed position was misclassified as weather: %#v", decoded)
	}
	if !strings.Contains(decoded.Detail, "course 220°") || !strings.Contains(decoded.Detail, "speed 4 kn") {
		t.Fatalf("ordinary course/speed extension was not preserved: %q", decoded.Detail)
	}
}

func TestWeatherMissingFieldsAreNotDisplayedAsZero(t *testing.T) {
	packet := AX25Packet{
		Control: 0x03,
		PID:     0xF0,
		Payload: []byte("!4903.50N/07201.75W_.../...g...t...r000p...P000h..b....."),
	}
	decoded := DecodeAPRS(packet, time.Now())
	if decoded.Type != "WEATHER" || !decoded.HasWeather {
		t.Fatalf("weather symbol was not recognized: %#v", decoded)
	}
	if decoded.Weather.HasTemperature || decoded.Weather.HasWindSpeed || decoded.Weather.HasHumidity || decoded.Weather.HasPressure {
		t.Fatalf("missing weather fields were treated as values: %#v", decoded.Weather)
	}
	if !decoded.Weather.HasRainLastHour || decoded.Weather.RainLastHourIn != 0 {
		t.Fatalf("explicit zero rain reading was not retained: %#v", decoded.Weather)
	}
	got := formatAPRSDetail(decoded)
	if strings.Contains(got, "temperature") || strings.Contains(got, "humidity") || strings.Contains(got, "pressure") {
		t.Fatalf("missing weather fields appeared in output: %q", got)
	}
	if !strings.Contains(got, "rain 1h 0.0 mm") {
		t.Fatalf("explicit zero rainfall was not shown: %q", got)
	}
}

func TestWeatherSymbolPreservesCommentWhenMeasurementsAreUnavailable(t *testing.T) {
	packet := AX25Packet{
		Control: 0x03,
		PID:     0xF0,
		Payload: []byte("!3409.80N/11820.00W_Home QTH, Burbank, CA."),
	}
	decoded := DecodeAPRS(packet, time.Now())
	if decoded.Type != "WEATHER" || !decoded.HasWeather {
		t.Fatalf("weather symbol was not recognized: %#v", decoded)
	}
	got := formatAPRSDetail(decoded)
	if !strings.Contains(got, "Home QTH, Burbank, CA.") {
		t.Fatalf("weather station comment was lost: %q", got)
	}
}
