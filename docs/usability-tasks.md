# Usability tasks

Eight things a traveller does. Try them after a redesign, on a real router, best with someone who has
not seen the UI. Not a release gate: hardware behaviour is in [hardware-playbook.md](hardware-playbook.md).

Say only the task, not where it is. A task **passes** when all three hold:
1. **Found** without help and without opening a wrong page more than once.
2. **Short**: no more steps than listed (opening the page and typing a password count).
3. **Clear**: afterwards the person can say whether it worked, without a second check.

Before starting: be on a cable or the router's own WiFi, and have a phone with its cable at hand. When
a change asks to be kept, not answering puts the old settings back.

| # | Say this | Shortest way (steps) | How it shows that it worked |
|---|---|---|---|
| 1 | "Get online with the hotel WiFi." | Internet → Connect to WiFi → Join → password → Join → Keep change (6; no Keep on a cable) | The WiFi row says Active, not "Login needed" or "No internet" |
| 2 | "The hotel wants you to log in. Do it." | Dashboard → Open hotel login → what the hotel's page asks for (1 + the page's own steps) | The login notice disappears, the Internet badge on the map turns green |
| 3 | "Use your phone's internet as well." | Internet → Add as uplink → confirm → Keep change (4) | The USB row shows an address and Stop using |
| 4 | "Switch to the phone by itself when WiFi fails." | Internet → untick Ethernet, tick USB tethering → Failover on → confirm → Keep change (6; Ethernet stays ticked only while its cable is online) | With the hotel WiFi gone, the phone becomes Active within half a minute |
| 5 | "Prefer the phone over WiFi." | Internet → arrow → Apply order → confirm → Keep change (5) | The phone stands above WiFi, after a reload too |
| 6 | "Send everything through the VPN." | Dashboard → Tunnel switch → Keep change (2) | The VPN says connected |
| 7 | "Tell a friend the WiFi password." | WiFi → Share (2), then the friend scans the code | The friend's phone is online |
| 8 | "Take that device off the internet." | Clients → row menu → Block → confirm → Keep change (5) | The device is marked Blocked |

Write down per task: pass or fail, which of the three failed, and the words the person said when they
hesitated. A fail becomes an issue with those words. Task 6 needs a VPN profile with split tunnel off, task 2 a network with
a login page.
