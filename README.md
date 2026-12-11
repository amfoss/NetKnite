# NetKnite

A dynamic Linux traffic-shaping daemon written in Go, that detects ping spikes early and smoothly throttles background traffic before bufferbloat disrupts latency-sensitive applications.
  
**Primary Focus:** Process/Socket Tracking, Low-Overhead ICMP RTT Monitoring, Dynamic HTB Queue Shaping, and Privilege Separation  

---

## Table of Contents

1. [Introduction](#1-introduction)
2. [Problem Statement](#2-problem-statement)
3. [Project Objectives](#3-project-objectives)
4. [Proposed Architecture](#4-proposed-architecture)
5. [Complete Project Workflow](#5-complete-project-workflow)
6. [Mathematical Calculations](#6-mathematical-calculations)
7. [Traffic Classification & Isolation Strategy](#7-traffic-classification--isolation-strategy)
8. [Privilege Separation & Safety Strategy](#8-privilege-separation--safety-strategy)
9. [Technologies](#9-technologies)
10. [Repository Structure & Quick Start](#10-repository-structure--quick-start)
11. [Important Technical Considerations](#11-important-technical-considerations)
12. [Development Roadmap](#12-development-roadmap)
13. [Development Environment](#13-development-environment)
14. [Expected Outcome](#14-expected-outcome)
15. [Project Vision](#16-project-vision)
- [Contributing](#contributing)

---

## 1. Introduction

Applications running on a Linux machine frequently share a single network interface (`wlo1`). When a user runs a latency-sensitive session—such as an online match, a Google Meet/Zoom video call, an SSH terminal, or a live stream—while background processes (`pacman`, Steam, `curl`, or other browser windows) download or upload large files, network queues quickly saturate.

Bulk transfers fill up OS and router buffers (**bufferbloat**). Even though real-time voice or game traffic consumes very little bandwidth, its small packets get stuck waiting behind large bulk packets, causing sudden round-trip time (RTT) spikes, jitter, and packet loss.

Static rate limits solve lag by permanently capping background speed, which wastes available bandwidth whenever the priority application is idle. NetKnite addresses this by combining Linux kernel packet classification (`cgroups v2` + `nftables` + `tc` HTB) with a Go control loop that monitors live RTT and adjusts background bandwidth ceilings dynamically—without terminating background connections or modifying permanent system configuration.

---

## 2. Problem Statement

Consider a user in a real-time session while a background application starts a large transfer on the same interface:

```text
Background App (pacman / Steam / browser download)
        |
        v
Saturates Wi-Fi / router buffers (Bufferbloat)
        |
        v
Queueing delay increases on wlo1
        |
        v
Priority App packets wait behind bulk packets
        |
        v
ICMP / game / call RTT spikes suddenly
        |
        v
Lag, audio/video stutter, or session disruption
```

Linux provides powerful queueing disciplines (`tc`), packet filters (`nftables`), and process isolation (`cgroups v2`), but out of the box they are static and disconnected from live application latency. NetKnite bridges these kernel subsystems into an automated closed-loop controller.

---

## 3. Project Objectives

The main objectives of NetKnite are:

1. Isolate latency-sensitive processes or isolated browser profiles inside a dedicated `cgroups v2` hierarchy (`/sys/fs/cgroup/priority_group`).
2. Tag outgoing packets from `priority_group` at the socket/output layer using `nftables` (`fwmark 100`).
3. Route marked priority packets into a dedicated high-priority Hierarchical Token Bucket (HTB) class (`1:10`) while automatically defaulting all untagged traffic into a background class (`1:20`).
4. Automatically discover the priority application's active remote server IP by inspecting `/proc/[pid]/fd` and `/proc/net/{tcp,udp,tcp6,udp6}` without external CLI dependencies.
5. Continuously measure RTT to both the priority application's live server IP and a reliable reference target (`1.1.1.1`) using lightweight ICMP Echo probes.
6. Smooth raw latency readings using an Exponential Moving Average (EMA) to avoid false-positive throttling on single-packet jitter.
7. Dynamically adjust `class 1:20`'s bandwidth ceiling (`ceil`) directly in the kernel via `vishvananda/netlink` (no `os/exec` shelling out to `tc`).
8. Shape incoming background downloads (ingress) using an Intermediate Functional Block device (`ifb0`) so TCP congestion control smoothly slows remote servers down.
9. Separate root Netlink operations from the non-root web dashboard over a local UNIX domain socket (`/tmp/shaper.sock`).
10. Keep all rules strictly in volatile kernel RAM so cleanup or reboot restores default full-speed networking immediately.

---

## 4. Proposed Architecture

NetKnite is designed around three distinct planes of communication so user application traffic is never proxied or routed through user space:

* **Data Plane:** Applications communicate directly with remote servers; traffic is shaped purely inside the Linux kernel (`cgroups v2` → `nftables` → `tc` HTB).
* **Probe Plane:** Tiny 64-byte ICMP Echo packets measure live RTT to the priority app's active remote IP and `1.1.1.1`.
* **Control Plane:** 100% local telemetry and actuation via `/proc`, `AF_NETLINK`, `/tmp/shaper.sock`, and loopback WebSockets (`ws://127.0.0.1`).

### Main Components

1. **Cgroup & Packet Tagging Layer (`cgroups v2` + `nftables`)**
   - Places only latency-sensitive processes into `/sys/fs/cgroup/priority_group`.
   - Uses an `inet` `output` hook in `nftables` to stamp matching `sk_buff` packets with `fwmark 100` (`0x64`).
2. **Hierarchical Queueing Layer (`tc` HTB + `ifb0`)**
   - Attaches root HTB qdisc `1:` on `wlo1` with `default 20`.
   - Assigns `fwmark 100` traffic to `class 1:10` (`prio 1`, `rate 90mbit ceil 100mbit`) and all untagged traffic to `class 1:20` (`prio 2`).
   - Redirects ingress traffic through `ifb0` in later phases so download bandwidth can also be shaped.
3. **`/proc` Process & Socket Tracker (`internal/tracker`)**
   - Reads PIDs from `cgroup.procs` (or by process name in `/proc/[pid]/comm`).
   - Walks `/proc/[pid]/fd` for `socket:[inode]` symlinks and maps them against `/proc/net/{udp,udp6,tcp,tcp6}` to extract the live remote server IP.
4. **ICMP RTT Probe Engine**
   - Runs a low-allocation Go goroutine sending periodic ICMP Echo requests to the tracked remote server IP and `1.1.1.1`.
   - Tracks baseline latency and current RTT without introducing Go garbage-collection stalls.
5. **Netlink Closed-Loop Controller (`vishvananda/netlink`)**
   - Computes EMA-smoothed RTT and updates `class 1:20`'s `ceil` directly via binary Netlink messages.
6. **Privilege-Separated Server & React/Vite Dashboard**
   - Splits execution into a root Netlink daemon writing telemetry to `/tmp/shaper.sock` and a non-root Go HTTP/WebSocket server feeding live charts to the React/Vite UI.

---

## 5. Complete Project Workflow

```text
               Linux Network Stack (wlo1)
                           |
                           v
           Tag Priority App in priority_group
                           |
                           v
        nftables stamps packets with fwmark 100
                           |
                           v
      tc HTB routes fwmark 100 -> 1:10 | default -> 1:20
                           |
                           v
      Go Tracker resolves live remote IP from /proc
                           |
                           v
       ICMP Probe measures RTT (Server IP + 1.1.1.1)
                           |
                           v
           Compute EMA-Smoothed RTT & Delta
                           |
                 Is Latency Spiking?
                   /             \
                 No               Yes
                 |                 |
                 v                 v
      Keep 1:20 ceil wide    Lower 1:20 ceil via
      open (~95mbit borrow)  vishvananda/netlink
                 |                 |
                 |                 v
                 |         TCP Congestion Control
                 |         slows background servers
                 |                 |
                 +--------+--------+
                          |
                          v
                 Continue Monitoring
```

NetKnite specifically mitigates local queueing delay and bufferbloat on the host link. It cannot eliminate latency caused by upstream ISP backbone congestion or distant game server routing issues.

---

## 6. Mathematical Calculations

To prevent rapid bandwidth oscillation from single-packet jitter, NetKnite smooths raw RTT samples and scales background ceiling limits smoothly.

### 6.1 Exponential Moving Average (EMA)

Formula:

$$\text{EMA}_t = \alpha \cdot \text{RTT}_t + (1 - \alpha) \cdot \text{EMA}_{t-1}$$

Where:
* $\text{EMA}_t$ = Smoothed latency at sample $t$.
* $\text{RTT}_t$ = Latest raw ICMP round-trip time sample.
* $\text{EMA}_{t-1}$ = Previous smoothed latency value.
* $\alpha$ = Smoothing factor ($0 < \alpha \le 1$, e.g., $\alpha = 0.3$).

Example:
If the previous smoothed RTT is $20\text{ ms}$, $\alpha = 0.3$, and a single packet spikes to $80\text{ ms}$:

$$\text{EMA}_t = (0.3 \times 80) + (0.7 \times 20) = 24 + 14 = 38\text{ ms}$$

This filters out isolated spikes while still reacting quickly if high latency persists across consecutive probes.

### 6.2 Latency Delta & Baseline Comparison

Formula:

$$\Delta \text{RTT} = \text{EMA}_t - \text{RTT}_{\text{baseline}}$$

Where:
* $\text{RTT}_{\text{baseline}}$ = Minimum or low-percentile rolling RTT measured during uncongested periods.
* $\Delta \text{RTT}$ = Excess queueing delay above baseline.

### 6.3 Dynamic Background Ceiling (`class 1:20`)

The background class ceiling $C_{1:20}$ is bounded between a guaranteed floor and an open borrowing ceiling:

$$C_{\min} \le C_{1:20} \le C_{\max}$$

* **Uncongested state ($\Delta \text{RTT} \le \text{Threshold}_{\text{warn}}$):** $C_{1:20}$ ramps smoothly back toward $C_{\max}$ (~$95\text{ Mbit/s}$), letting background downloads use full available bandwidth.
* **Congested state ($\Delta \text{RTT} > \text{Threshold}_{\text{warn}}$):** $C_{1:20}$ steps down toward $C_{\min}$ ($2\text{–}5\text{ Mbit/s}$), shrinking TCP receive windows on background flows without dropping active connections.

---

## 7. Traffic Classification & Isolation Strategy

NetKnite uses a **Priority-First (Whitelist)** model rather than trying to maintain a blocklist of every possible background downloader.

| Traffic Category | Isolation Mechanism | Kernel Mark | HTB Class | Shaping Behavior |
| :--- | :--- | :--- | :--- | :--- |
| **Latency-sensitive app** (game, SSH, Discord) | Launched inside `priority_group` | `fwmark 100` | `1:10` (`prio 1`) | Guaranteed priority bandwidth (`90mbit` rate / `100mbit` ceil) |
| **Isolated video call tab** (Meet/Zoom) | Separate browser profile (`--user-data-dir`) inside `priority_group` | `fwmark 100` | `1:10` (`prio 1`) | Protected from normal browser downloads |
| **Bulk downloads & updates** (`pacman`, Steam, `curl`) | Untagged (stays in root cgroup) | None (`0x0`) | `1:20` (`default 20`) | Borrows full bandwidth when idle; throttled during RTT spikes |
| **General background browser tabs** | Untagged default browser instance | None (`0x0`) | `1:20` (`default 20`) | Automatically captured without manual tagging |

---

## 8. Privilege Separation & Safety Strategy

1. **Volatile RAM-Only State:**
   - `/sys/fs/cgroup/priority_group`, `nftables` table `traffic_shaper`, and `tc` qdiscs exist only in kernel memory.
   - Running `./scripts/cleanup.sh` or rebooting immediately restores default networking.
2. **No Connection Termination:**
   - NetKnite never kills background processes or drops packets aggressively; lowering `1:20`'s HTB `ceil` lets TCP congestion control reduce transfer rates gracefully.
3. **Least-Privilege Split (Week 6):**
   - Modifying `tc` classes via Netlink and opening raw ICMP sockets require root capabilities (`CAP_NET_ADMIN` / `CAP_NET_RAW`).
   - Serving the React/Vite frontend and WebSocket telemetry does not require root, so the web server runs as an unprivileged user reading JSON telemetry from `/tmp/shaper.sock`.

---

## 9. Technologies

| Technology | Purpose |
| :--- | :--- |
| **Linux (`cgroups v2`)** | Grouping target processes for kernel-level socket identification |
| **`nftables` (`inet`)** | Stamping outgoing packets from `priority_group` with `fwmark 100` |
| **`tc` (HTB) & `ifb0`** | Hierarchical bandwidth queueing and ingress-to-egress redirection |
| **`/proc` Virtual Filesystem** | Discovering live PIDs, socket inodes, and hex remote IP/port pairs |
| **Go** | Core daemon, `/proc` parser, ICMP probe loop, and IPC server |
| **`vishvananda/netlink`** | Direct binary Netlink communication with kernel `tc` classes |
| **UNIX Domain Sockets** | Local IPC (`/tmp/shaper.sock`) between root daemon and web server |
| **React + Vite & WebSockets** | Real-time local dashboard visualizing RTT and background bandwidth |
| **`systemd` & `journalctl`** | Service lifecycle management and structured daemon logging |

---

## 10. Repository Structure & Quick Start

### Current Repository Layout

```text
NetKnite/
├── cmd/
│   └── netknite/
│       └── main.go            # CLI entry point for process/socket tracking
├── internal/
│   └── tracker/
│       ├── proc.go            # Reads PIDs (cgroup.procs / /proc) & socket inodes
│       └── sockets.go         # Parses /proc/net/{tcp,udp,tcp6,udp6} (in progress)
├── scripts/
│   ├── setup01_cgroup.sh      # Creates priority_group & adds parent shell ($PPID)
│   ├── apply_nftables.sh      # Marks priority_group packets with fwmark 100
│   ├── Traffic_control.sh     # Configures HTB qdisc, classes (1:10, 1:20), and filters
│   └── cleanup.sh             # Removes tc qdisc and nftables table cleanly
└── go.mod                     # Go module definition
```

### Running Week 1 Kernel Setup

Run `setup01_cgroup.sh` **without** a leading `sudo` so your current shell (`$PPID`) is added to `priority_group` and inherited by child commands:

```bash
./scripts/setup01_cgroup.sh
./scripts/apply_nftables.sh
./scripts/Traffic_control.sh
```

Verify directly against live kernel state:

```bash
cat /sys/fs/cgroup/priority_group/cgroup.procs
sudo nft list table inet traffic_shaper
sudo tc -s class show dev wlo1
```

Reset networking back to default at any time:

```bash
./scripts/cleanup.sh
```

### Running Week 2 Process & Socket Tracker

```bash
go run ./cmd/netknite brave
```

---

## 11. Important Technical Considerations

1. **Shell Parent Inheritance (`$PPID`):** Running `sudo ./scripts/setup01_cgroup.sh` puts the temporary `sudo` subshell into `priority_group` instead of the user's interactive terminal. Running without leading `sudo` ensures `$PPID` points to the active shell.
2. **Short-Lived Sockets in `/proc`:** Browsers and real-time apps open and close file descriptors rapidly; `/proc` traversal must safely ignore `ENOENT` races when a socket closes mid-scan.
3. **Little-Endian Hex Parsing:** `/proc/net/tcp` and `/proc/net/udp` expose IPv4 addresses in host byte order (reversed byte pairs) and IPv6 addresses as four individually byte-reversed 32-bit words, while ports are in standard big-endian hex.
4. **Go Garbage Collection Pauses:** High memory allocation inside the ICMP ping goroutine can trigger GC pauses that distort RTT timestamps; packet buffers must be reused to keep measurements accurate.
5. **Egress vs. Ingress Asymmetry:** Standard `tc` qdiscs on `wlo1` only shape outgoing (egress) packets; shaping incoming background downloads requires redirecting ingress traffic through `ifb0`.
6. **Preventing Control Oscillation:** Updating `1:20` `ceil` on raw RTT without EMA smoothing or rate-of-change bounds causes sawtooth bandwidth swings.

---

## 12. Development Roadmap

- [x] **Week 1: `cgroups v2` & Static `tc`** — Priority-first cgroup setup, `nftables` `fwmark 100`, static HTB shaping on `wlo1`, cleanup script, and live kernel verification.
- [ ] **Week 2: Process & Socket Tracking (In Progress)** — Go module reading PIDs and `/proc/[pid]/fd` socket inodes, decoding `/proc/net/{tcp,udp,tcp6,udp6}` hex IPs/ports/states.
- [ ] **Week 3: ICMP & RTT Calculation** — Low-allocation Go goroutine pinging the priority app's remote server IP and `1.1.1.1` with rolling RTT calculation.
- [ ] **Week 4: The Control Loop (Netlink Edition)** — Closed-loop dynamic `1:20` `ceil` adjustment via `vishvananda/netlink` with EMA smoothing.
- [ ] **Week 5: Ingress Traffic Shaping** — `ifb0` redirection so incoming background downloads visibly throttle during lag.
- [ ] **Week 6: Root Privilege Separation** — Split into root Netlink daemon + non-root Go web server communicating via `/tmp/shaper.sock`.
- [ ] **Week 7: React, Vite & WebSockets** — Local React/Vite dashboard rendering real-time ping stability and background bandwidth charts.
- [ ] **Week 8: `systemd` & Load Testing** — Boot-persistent `systemd` unit file, `journalctl` logging, process-exit edge handling, and live load demo.

---

## 13. Development Environment

* **OS:** Linux (with `cgroups v2` mounted at `/sys/fs/cgroup`)
* **Network Interface:** `wlo1`
* **Kernel Tools:** `iproute2` (`tc`, `ss`, `ip`), `nftables`
* **Backend Toolchain:** Go (`go1.21+`)
* **Frontend Toolchain:** Node.js & Vite (for Week 7 dashboard)

---

## 14. Expected Outcome

A lightweight, privilege-separated Linux daemon and local dashboard capable of automatically protecting real-time sessions from background bandwidth congestion:

* Automatically tracks the priority application's live remote server IP.
* Detects local queueing latency spikes via continuous ICMP probes.
* Smoothly throttles background traffic via binary Netlink HTB updates without dropping connections.
* Restores full default network speed immediately upon cleanup or exit.

---

## 15. Project Vision

Build a clean, transparent Linux traffic shaper that uses native kernel primitives instead of heavy proxies—keeping latency low when you need responsiveness and letting background transfers run at full speed when you don't.

*Isolate cleanly. Probe lightly. Shape smoothly. Restore instantly.*

---

## Contributing

Contributions, bug reports, and suggestions are welcome. Fork the repository, create a feature branch using Conventional Commits (`feat(scope): ...`, `fix(scope): ...`), verify changes against live kernel state, and open a pull request.
