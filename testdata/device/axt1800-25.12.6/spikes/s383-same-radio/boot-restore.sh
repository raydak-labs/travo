#!/bin/sh
[ -d /etc/travo-spike383 ] || exit 0
cp /etc/travo-spike383/wireless /etc/travo-spike383/network /etc/travo-spike383/firewall /etc/config/
logger -t spike383 "boot restore applied"
exit 1
