package ap

import (
	"testing"
	"time"
)

func TestParseIwinfoOutput(t *testing.T) {
	sample := `phy0-ap0  ESSID: "HomeNet-5G"
          Access Point: 02:00:5E:10:AA:01
          Mode: Master  Channel: 149 (5.745 GHz)
          Tx-Power: 23 dBm  Link Quality: 65/70
          Signal: -45 dBm  Noise: -92 dBm

phy1-ap0  ESSID: "HomeNet-IoT"
          Access Point: 02:00:5E:10:AA:02
          Mode: Master  Channel: 6 (2.437 GHz)
          Tx-Power: 20 dBm  Link Quality: 60/70
          Signal: -52 dBm  Noise: -89 dBm
`
	radios := ParseIwinfoOutput(sample)
	if len(radios) != 2 {
		t.Fatalf("expected 2 radios, got %d: %+v", len(radios), radios)
	}
	if radios[0].SSID != "HomeNet-5G" || radios[0].Band != "5G" || radios[0].Channel != 149 {
		t.Fatalf("unexpected 5G radio: %+v", radios[0])
	}
	if radios[0].NoiseDbm == nil || *radios[0].NoiseDbm != -92 {
		t.Fatalf("expected noise -92 dBm, got %+v", radios[0].NoiseDbm)
	}
	if radios[1].SSID != "HomeNet-IoT" || radios[1].Band != "2.4G" || radios[1].Channel != 6 {
		t.Fatalf("unexpected 2.4G radio: %+v", radios[1])
	}
}

func TestParseStationDump(t *testing.T) {
	sample := `Station 02:00:5e:10:00:20 (on phy0-ap0)
	inactive time:	120 ms
	rx bytes:	123456
	signal:  	-48 [-50, -52] dBm
	tx bitrate:	1200.9 MBit/s HE-MCS 11
	rx bitrate:	960.7 MBit/s HE-MCS 9
Station 02:00:5e:10:00:21 (on phy0-ap0)
	signal:  	-67 dBm
	tx bitrate:	433.3 MBit/s
	rx bitrate:	390.0 MBit/s
`
	now := time.Now().UTC()
	stations := ParseStationDump(sample, "ap-1", "Studio AP", "HomeNet-5G", "5G", now)
	if len(stations) != 2 {
		t.Fatalf("expected 2 stations, got %d: %+v", len(stations), stations)
	}
	if stations[0].MAC != "02:00:5e:10:00:20" || stations[0].RSSIdBm != -48 || stations[0].TxRateMbps != 1200 || stations[0].RxRateMbps != 960 {
		t.Fatalf("unexpected station[0]: %+v", stations[0])
	}
	if stations[1].RSSIdBm != -67 || stations[1].APName != "Studio AP" {
		t.Fatalf("unexpected station[1]: %+v", stations[1])
	}
}
