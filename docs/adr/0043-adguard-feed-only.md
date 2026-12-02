# 0043 AdGuard Home installs from the OpenWrt feed only

Status: accepted; supersedes [0020](0020-offline-adguard-bundle.md); amends the first-boot sentence of [0006](0006-adguard-package-and-topology.md)

## Context

[0020](0020-offline-adguard-bundle.md) shipped the feed's `adguardhome` package as a release asset so a router with no uplink could install it on first start. [0006](0006-adguard-package-and-topology.md) already installs that package from the OpenWrt feed after the first successful uplink, and the Services page retries the same install with `POST /api/v1/adguard/install`.

## Decision

AdGuard Home is installed only from the OpenWrt feed, through `PackageManager.Install` (`apk add` / `opkg install` of `adguardhome`), and only while the Internet probe is online. A setup with no uplink leaves the package absent until that install can run.

The release uploads the tarball, `checksums.txt` and `checksums.txt.sig` only. `install.sh` has no `--adguard-bundle`, `bootstrap.sh` has no `--with-adguard`, and the daemon has no `--adguard-bundle-pin`, no hash pin, and no staged file under `/tmp/travo-bundle`. The daemon does not download the `.apk` from downloads.openwrt.org.

The automatic attempt after the first uplink, the install guard, the one-attempt marker, the seed written before the package, and the Services install button stay as [0006](0006-adguard-package-and-topology.md) specifies.
