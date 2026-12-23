package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/raydak-labs/travo/internal/wifi"
)

func TestWiFiShareRoute(t *testing.T) {
	const path, key = "/api/v1/wifi/aps/default_radio1/share", "sentinel-password"
	aps := &fakeAPs{list: []wifi.APConfig{}, share: wifi.APShare{SSID: "TravelAP", Key: key}}
	e := newEnvWithDashboard(t, nil, nil, nil, func(d *Deps) { d.WiFiAPs = aps })
	cookie, _ := e.login()
	get := req{method: http.MethodGet, path: path, cookie: cookie}
	rec := e.do(get)
	if rec.Code != 200 || bodyField(t, rec, "key") != key || aps.shared != "default_radio1" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(rec.Code, rec.Header(), aps.shared)
	}
	if rec := e.do(req{method: http.MethodGet, path: path}); rec.Code != 401 || strings.Contains(rec.Body.String(), key) {
		t.Fatal("no session:", rec.Code)
	}
	for _, tc := range []struct {
		err  error
		http int
		code string
	}{
		{wifi.ErrAPNotFound, 404, "wifi_ap_not_found"},
		{wifi.ErrNoSharedKey, 409, "wifi_no_shared_key"},
		{wifi.ErrUnavailable, 503, "wifi_unavailable"},
	} {
		aps.err = tc.err
		if rec := e.do(get); rec.Code != tc.http || bodyField(t, rec, "code") != tc.code {
			t.Fatal(rec.Code, rec.Body)
		}
	}
}
