#!/bin/sh
echo "--- $(date -u +%T) up $(cut -d" " -f1 /proc/uptime)"
iw dev | grep -E "Interface|type|channel|ssid"
for o in $(ubus list "hostapd.*"); do echo "$o: $(ubus call $o get_status 2>&1 | jsonfilter -e "@.status" -e "@.channel" | tr "\n" " ")"; done
ubus call network.interface.wwan status 2>/dev/null | jsonfilter -e "@.up" -e "@[\"ipv4-address\"][0].address" | tr "\n" " "; echo
dmesg | tail -n 4
