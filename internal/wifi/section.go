package wifi

import (
	"slices"
	"strings"

	"github.com/raydak-labs/travo/internal/device"
)

// sectionNetworks returns every network name bound to section via scalar option or list.
func sectionNetworks(section device.Section) []string {
	return append(strings.Fields(section.Options["network"]), section.Lists["network"]...)
}

// sectionDevices returns every radio name bound to section via scalar option or list.
func sectionDevices(section device.Section) []string {
	return append(strings.Fields(section.Options["device"]), section.Lists["device"]...)
}

// sectionDevice returns the first radio bound to section (scalar before list), or "".
func sectionDevice(section device.Section) string {
	if devices := sectionDevices(section); len(devices) > 0 {
		return devices[0]
	}
	return ""
}

// sectionOnRadio reports whether section is bound to radio via scalar option or list.
func sectionOnRadio(section device.Section, radio string) bool {
	return radio != "" && slices.Contains(sectionDevices(section), radio)
}

// isUplinkSTA reports whether section is a wifi-iface STA bound to the managed wwan network.
func isUplinkSTA(section device.Section) bool {
	return section.Type == "wifi-iface" && section.Options["mode"] == "sta" && slices.Contains(sectionNetworks(section), "wwan")
}

// allRadiosDisabled reports whether section is bound to at least one radio and every bound
// radio is disabled in UCI.
func allRadiosDisabled(wireless []device.Section, section device.Section) bool {
	devices := sectionDevices(section)
	return len(devices) > 0 && !slices.ContainsFunc(devices, func(r string) bool { return !radioDisabled(wireless, r) })
}

// sectionRadioHasSTA reports whether any radio bound to section hosts an enabled STA.
func sectionRadioHasSTA(wireless []device.Section, section device.Section) bool {
	return slices.ContainsFunc(sectionDevices(section), func(r string) bool { return radioHasSTA(wireless, r) })
}
