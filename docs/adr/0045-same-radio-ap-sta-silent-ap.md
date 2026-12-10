# 0045 An AP next to the uplink STA stays rejected because it goes off air silently

Status: accepted (#383); replaces the reason, not the decision, of option 1 in [0035](0035-join-displace-duplicate-ap.md)

## Context

[0035](0035-join-displace-duplicate-ap.md) rejected an AP with channel-following on the STA radio because "committing AP and STA on the same radio crashes ath11k". That claim had no capture or firmware version behind it. #383 committed an AP and an STA on one radio of the GL-AXT1800 (OpenWrt 25.12.6, firmware WLAN.HK.2.5.0.1-03982) on 2.4 GHz ch 6 and ch 11 and on 5 GHz ch 36 and DFS ch 52, and dropped the upstream for 6 min 23 s. The driver and the firmware did not crash in any run ([device-facts](../device-facts.md) §3, `testdata/device/axt1800-25.12.6/spikes/s383-same-radio/`).

The AP on the STA radio failed instead, while hostapd kept reporting `ENABLED`:

- It was off air for the whole upstream outage, and Travo's reconnect retries did not bring it back. It returned only when the STA re-associated.
- With the STA on a DFS channel it never beaconed: it followed the STA without a CAC and hostapd logged `Failed to set beacon parameters` every 6 s.
- The driver advertises `#channels <= 1`, so the AP always follows the STA's channel, and the radio restart on each Join deauthenticates its clients.

## Options considered

1. **Lift invariant §10 now that no crash reproduces.** Rejected: on a travel router the upstream drops often, and each drop would take the AP on that radio off air with no error that Travo or LuCI shows. That is a WiFi lockout.
2. **Keep the rule and record the observed reason.** Chosen.

## Decision

Invariant §10 stays as written: with two or more radios, the STA and the APs go on different radios, and AP plus STA are never committed on one radio. The reason is the silent AP outage recorded in device-facts §3, not a driver crash. 0035's decision is unchanged.

## Consequences

- A future same-radio opt-in (single-radio devices, invariants §10) has to detect a dark AP from the kernel's view (`iw dev` shows the AP without a channel), because hostapd's status stays `ENABLED`.
- A re-test on newer firmware can reuse the scripts in the testdata; the #383 runs needed no serial console.
