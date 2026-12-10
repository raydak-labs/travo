#!/bin/sh
cp /etc/travo-spike383/wireless /etc/travo-spike383/network /etc/travo-spike383/firewall /etc/config/
logger -t spike383 "revert ($1)"
reload_config
