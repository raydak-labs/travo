package facts

import (
	"encoding/json"
	"fmt"
)

// Traffic is a network device's kernel byte counters since the device was created.
type Traffic struct{ RXBytes, TXBytes uint64 }

// ParseDeviceTraffic reads the counters of `ubus call network.device status {"name":...}`.
func ParseDeviceTraffic(b []byte) (Traffic, error) {
	var raw struct {
		Statistics struct {
			RX *uint64 `json:"rx_bytes"`
			TX *uint64 `json:"tx_bytes"`
		} `json:"statistics"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return Traffic{}, fmt.Errorf("device statistics: %w", err)
	}
	if raw.Statistics.RX == nil || raw.Statistics.TX == nil {
		return Traffic{}, fmt.Errorf("device statistics: %w: need rx_bytes and tx_bytes", ErrShape)
	}
	return Traffic{RXBytes: *raw.Statistics.RX, TXBytes: *raw.Statistics.TX}, nil
}
