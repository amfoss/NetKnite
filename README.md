# NetKnite



A dynamic Linux traffic shaper written in Go that stops ping spikes caused by background downloads—without killing your downloads or permanently slowing down your Wi-Fi.



## Why I'm Building This



Whenever you're in a game, a Google Meet/Zoom call, or an SSH session and something starts downloading in the background (`pacman`, Steam, `curl`, another browser tab), your ping shoots up.



This happens because bulk downloads fill up the network queues (bufferbloat). Even though a game or voice call barely uses any bandwidth, its small packets get stuck waiting behind megabytes of download traffic.



## How It Works (Priority-First Approach)



Instead of trying to manually blacklist every background app on the system, NetKnite flips it around and uses a whitelist:



1. **Tag only the app you care about:** Put your latency-sensitive app (or an isolated browser session) into `/sys/fs/cgroup/priority_group`.

2. **Mark packets with `nftables`:** Any outgoing packet from `priority_group` gets stamped with `fwmark 100` in kernel memory.

3. **Split traffic with `tc` (HTB):** On `wlo1`, traffic is split into two lanes:

    - `1:10` (Priority lane, `prio 1`): gets all `fwmark 100` traffic.

    - `1:20` (Background lane, `prio 2`, `default 20`): automatically catches everything else on the system.

4. **Dynamic throttling in Go:**

    - Reads `/proc` to find the remote server IP the priority app is talking to.

    - Pings that server IP and `1.1.1.1` continuously to track latency (RTT).

    - When ping is normal, `1:20` can borrow full bandwidth. When ping spikes, the Go daemon uses `vishvananda/netlink` (with EMA smoothing) to smoothly lower `1:20`'s ceiling so TCP slows down the background downloads without dropping them.



All rules live in kernel RAM, so running `./scripts/cleanup.sh` or rebooting resets everything back to normal.



## Tech Used



- **Linux networking:** `cgroups v2`, `nftables`, `tc` (HTB), `ifb0` (for download/ingress shaping), `/proc`, Netlink

- **Backend:** Go (`vishvananda/netlink`, raw ICMP sockets, UNIX domain sockets)

- **Service:** `systemd`



