Container capture (not hardware): `openwrt/rootfs:aarch64_generic-25.12.6` (digest in `scripts/lib/openwrt-images.sh`, `--cap-add NET_ADMIN`, Docker VM kernel 6.18.58), 2026-12-23, #426. The router was not touched. It proves the kernel's record format only, never how a router's ports behave.

Setup: bridge `br-fdb` with one veth port `fdb0`; its peer `veth0` (MAC `06:65:cd:97:d2:55`) has 10.99.0.2/24 and sent one ARP request through it (`ping -c1 10.99.0.9`), so the bridge learned that MAC on `fdb0`.

- brforward.bin: `cat /sys/class/net/br-fdb/brforward`, 16 bytes per entry (`struct __fdb_entry`, linux/if_bridge.h). Verbatim.
- brctl-showmacs.txt: `brctl showmacs br-fdb` right after it (BusyBox 1.37.0), the same table as text. Verbatim.
- port_no-fdb0.txt: `cat /sys/class/net/br-fdb/brif/fdb0/port_no`. Verbatim.
