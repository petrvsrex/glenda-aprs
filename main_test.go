package main

import (
	"strings"
	"testing"
	"time"
)

func TestFormatAPRSCallColumnKeepsOnlySourceCall(t *testing.T) {
	got := formatAPRSIdentity("AD6NH")
	if want := "AD6NH"; got != want {
		t.Fatalf("formatAPRSIdentity() = %q, want %q", got, want)
	}
}

func TestFormatAPRSDetailIncludesObjectName(t *testing.T) {
	decoded := APRSDecoded{
		Type:   "OBJECT",
		Object: "LA LOAD",
		Detail: "LA LOAD: 33.86967, -117.82950 \\\\? 108 In 10 Minutes",
	}
	got := formatAPRSDetail(decoded)
	if !strings.HasPrefix(got, "LA LOAD:") {
		t.Fatalf("object name should be retained in details: %q", got)
	}
}

func TestFormatAPRSDetailForKilledObject(t *testing.T) {
	decoded := APRSDecoded{Type: "OBJECT", Object: "LA LOAD", Detail: "killed object LA LOAD"}
	if got := formatAPRSDetail(decoded); got != "killed LA LOAD" {
		t.Fatalf("formatAPRSDetail() = %q, want killed LA LOAD", got)
	}
}

func TestFormatAPRSRowAlwaysUsesReceptionTime(t *testing.T) {
	received := time.Date(2026, time.December, 25, 18, 14, 3, 0, time.FixedZone("test", 3600))
	packet := AX25Packet{Source: AX25Address{Callsign: "PA1CD-10"}}
	decoded := APRSDecoded{
		Type:         "POSITION",
		HasTimestamp: true,
		Timestamp:    time.Date(2026, time.December, 24, 21, 27, 0, 0, time.UTC),
		Detail:       "53.06983, 5.53683",
	}

	row := formatAPRSRow(aprsRowFormat, packet, decoded, received, false, 0, 0)
	want := received.Local().Format("2006-01-02 15:04:05")
	if !strings.HasPrefix(row, want) {
		t.Fatalf("row timestamp = %q, want reception time %q", row[:19], want)
	}
}

func TestFormatAPRSRowUsesCompactCallColumn(t *testing.T) {
	received := time.Date(2026, time.November, 24, 17, 44, 0, 0, time.UTC)
	packet := AX25Packet{Source: AX25Address{Callsign: "AD6NH"}}
	decoded := APRSDecoded{
		Type:   "OBJECT",
		Object: "LA LOAD",
		Detail: "LA LOAD: 33.86967, -117.82950 \\\\? 108 In 10 Minutes",
	}
	row := formatAPRSRow(aprsRowFormat, packet, decoded, received, false, 0, 0)
	if !strings.Contains(row, "OBJECT     AD6NH") {
		t.Fatalf("row does not contain compact CALL column: %q", row)
	}
	if !strings.Contains(row, "LA LOAD: 33.86967") {
		t.Fatalf("row does not include object name in DETAILS: %q", row)
	}
}

func TestFormatWeatherMetricConvertsNativeAPRSUnits(t *testing.T) {
	weather := WeatherData{
		WindDirectionDeg: 220, HasWindDirection: true,
		WindSpeedMPH: 4, HasWindSpeed: true,
		GustMPH: 5, HasGust: true,
		TemperatureF: 77, HasTemperature: true,
		RainLastHourIn: 0.05, HasRainLastHour: true,
		RainLast24HIn: 0.18, HasRainLast24H: true,
		RainTodayIn: 0.08, HasRainToday: true,
		HumidityPercent: 50, HasHumidity: true,
		PressureHPA: 1015.4, HasPressure: true,
	}
	got := formatWeatherMetric(weather)
	for _, want := range []string{"wind 220°/6.4 km/h", "gust 8.0 km/h", "temperature 25.0°C", "rain 1h 1.3 mm", "rain 24h 4.6 mm", "rain today 2.0 mm", "humidity 50%", "pressure 1015.4 hPa"} {
		if !strings.Contains(got, want) {
			t.Errorf("formatWeatherMetric() = %q, want substring %q", got, want)
		}
	}
}
