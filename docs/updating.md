# Updating

## Travo

Travo checks GitHub for a new release at most once a day, or when you press **Check for updates** under **System → Firmware**. **Verify package** downloads and checks the signed release; **Apply update** installs it, restarts Travo and rolls back by itself if the new version does not come up. Sign in again afterwards.

## OpenWrt

**System → Firmware** shows whether a newer OpenWrt release exists and can flash an image you upload, after checking that it fits your router. On a first install, if OpenWrt's Attended Sysupgrade package is installed, Travo also enables its built-in automatic update check on LuCI login (you can disable it in LuCI under **System → Attended Sysupgrade**).
