#!/bin/sh
p=$(cat /etc/travo-spike383/timer.pid 2>/dev/null) || exit 0
kill $(awk -v p="$p" "\$4==p{print \$1}" /proc/[0-9]*/stat 2>/dev/null) 2>/dev/null; kill "$p" 2>/dev/null; rm -f /etc/travo-spike383/timer.pid
/etc/travo-spike383/revert.sh manual
