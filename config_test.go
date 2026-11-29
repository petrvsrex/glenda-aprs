package main

import "testing"

func TestSerialProfiles(t *testing.T) {
	thd72, err := serialProfile("thd72")
	if err != nil {
		t.Fatal(err)
	}
	if thd72.Baud != 9600 || thd72.DataBits != 8 || thd72.Parity != "none" || thd72.StopBits != 1 || !thd72.RTSCTS || !thd72.DTR || !thd72.RTS {
		t.Fatalf("unexpected TH-D72 defaults: %#v", thd72)
	}
	tiny, err := serialProfile("tinytrack4")
	if err != nil {
		t.Fatal(err)
	}
	if tiny.Baud != 19200 || tiny.DataBits != 8 || tiny.Parity != "none" || tiny.StopBits != 1 || tiny.RTSCTS || tiny.DTR || tiny.RTS {
		t.Fatalf("unexpected TinyTrak4 defaults: %#v", tiny)
	}
}

func TestParseCoordinateFlags(t *testing.T) {
	lat, lon, err := parseCoordinateFlags("51.95", "5.72")
	if err != nil || lat != 51.95 || lon != 5.72 {
		t.Fatalf("unexpected coordinates %.5f %.5f, %v", lat, lon, err)
	}
	if _, _, err := parseCoordinateFlags("NaN", "5.72"); err == nil {
		t.Fatal("NaN coordinate must be rejected")
	}
}
