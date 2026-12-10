#!/bin/sh
radio=$1 ssid=$2 bssid=$3 revert=$4
read -r key
uci -q delete network.wwan
uci set network.wwan=interface
uci set network.wwan.proto=dhcp
uci -q del_list firewall.@zone[1].network=wwan
uci add_list firewall.@zone[1].network=wwan
uci -q delete wireless.spike_sta
uci set wireless.spike_sta=wifi-iface
uci set wireless.spike_sta.device="$radio"
uci set wireless.spike_sta.mode=sta
uci set wireless.spike_sta.network=wwan
uci set wireless.spike_sta.ssid="$ssid"
uci set wireless.spike_sta.encryption=psk2
uci set wireless.spike_sta.key="$key"
[ "$bssid" != "-" ] && uci set wireless.spike_sta.bssid="$bssid"
uci commit
logger -t spike383 "apply radio=$radio ssid=$ssid bssid=$bssid revert=${revert}s"
setsid sh -c "sleep $revert; /etc/travo-spike383/revert.sh timer" >/dev/null 2>&1 </dev/null &
echo $! > /etc/travo-spike383/timer.pid
reload_config
