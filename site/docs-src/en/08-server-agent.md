---
id: agent
title: Server agent and check locations
nav: Server agent and check locations
description: Install, update and remove the agent that collects your servers' CPU, RAM, disk and network metrics, and the check location that checks monitors from other places.
section: Usage
order: 8
slug: server-agent
---

Bekci's program can run on other servers in two different roles. They are separate records in the panel and don't show up on each other's screens:

| | Server agent | Check location |
|---|---|---|
| What it does | Sends the CPU, RAM, disk, network, temperature and Docker container metrics of the server it runs on, once a minute | Checks the monitors assigned to it from its own location and sends the results |
| In the panel | **Servers → Add server** | **Settings → Check locations → New check location** |
| Install methods | Docker, Linux (systemd), Windows | Docker |
| Supported systems | Linux amd64 and arm64, Windows amd64 | Linux amd64 and arm64 |

The agent uses no database. If it can't reach the main server (your Bekci panel), it holds its results and sends them once the connection is back.

## Before you start {#before}

- **`BASE_URL` must be right.** The install command takes the address the agent connects to from `BASE_URL`. If the panel is at `https://bekci.example.com`, `BASE_URL` must be that too ([how to set it](/en/docs/environment-variables/)).
- **HTTPS is recommended.** By default the agent refuses to connect to an unencrypted (`http://`) address; if the panel uses `http://`, the install command adds that permission (`PROBE_ALLOW_INSECURE=1`) itself, but the token then travels over the network unencrypted.
- **The server you install the agent on must be able to reach your panel's address** (an outgoing HTTPS connection is enough; you don't need to open any incoming port for the agent).

## Install the server agent {#server-agent}

1. In the panel, click **Add server** on the **Servers** page.
2. Enter a **Server name** that will appear in the list and in notifications (e.g. “Web server Frankfurt”) and click **Create**.
3. Choose the **Docker**, **Native (systemd)** or **Windows** tab under **Install method** and copy the command.
4. Run the command on the server you want to watch, as described below.

> [!IMPORTANT] The token is shown only once
> The token inside the command is this server's own key and is not shown again after you close the window. If you lose it, you can get a new command from the server's page (the old token stops working).

:::tabs key=agent-os label="Install method"
@tab Docker
For Linux servers with Docker. The command spans several lines and starts with `sh <<'UPTIME_KURULUM'`. Connect to the terminal as **root** and paste the **whole** command. If you aren't root, change the first line to `sudo sh <<'UPTIME_KURULUM'`.

The command:

- Creates `/etc/uptime-agent.env` readable only by root (mode 600) and writes the token into it. The token never appears on any command line (in `ps` output).
- Starts a container named `uptime-agent`. The container sees the server's disks and `/proc`, `/sys` information **read-only**, all Linux capabilities are dropped (only `SYS_CHROOT` is kept for the Security tab, see [Docker agent](#security-docker)) and memory is limited to 256 MB.
- Downloads the program once, verifies it against the **SHA-256** digest in the command and keeps it in the `uptime-agent-bin` volume.
- Does **not** mount the Docker socket by default. If you want the container list and per-container CPU/memory charts, tick **Also monitor Docker containers** in the setup window; the command then adds `-v /var/run/docker.sock:/var/run/docker.sock:ro` (see [Docker socket](#docker-socket)).

> [!CHECK]
> `docker logs uptime-agent` should show these lines:
>
> ```text
> /opt/uptime/uptime.dl: OK
> level=INFO msg="kontrol noktası başladı" sunucu=https://bekci.example.com sürüm=…
> level=INFO msg="sunucu metrikleri gönderiliyor" aralik=60
> ```
>
> The first line means the program passed the SHA-256 check. The next ones mean “agent started” and “sending server metrics every 60 seconds” (the start message reads the same in both roles).
@tab Linux (systemd)
For Linux servers without Docker (the **Native (systemd)** tab). Connect to the terminal as **root** and paste the **whole** command; if you aren't root, change the first line to `sudo sh <<'UPTIME_KURULUM'`.

The command:

- Downloads the program for the server's architecture (`x86_64` or `aarch64`), verifies it with SHA-256 and saves it as `/usr/local/bin/uptime`.
- Writes the token to `/etc/uptime-agent.env`, readable only by root.
- Creates a systemd service named `uptime-agent` (`/etc/systemd/system/uptime-agent.service`), enables it at boot and starts it.

> [!CHECK]
> The command should end with the line `Bekci agent installed and started (status: systemctl status uptime-agent)`.
>
> ```bash
> systemctl status uptime-agent      # you should see "active (running)"
> journalctl -u uptime-agent -n 20   # the last log lines
> ```
@tab Windows
For Windows servers (Windows amd64).

1. Search for PowerShell in the **Start** menu, right-click it and choose **Run as administrator**.
2. Paste the one-line command you copied from the **Windows** tab in the panel and press <kbd>Enter</kbd>.

The command:

- Downloads the program, verifies it with SHA-256 and installs it as `C:\Program Files\Uptime\uptime.exe`.
- Writes the token to `C:\Program Files\Uptime\agent.env`. Only SYSTEM and Administrators can access this folder.
- Installs a service named `uptime-agent` that starts automatically with Windows and restarts itself on failure.

> [!CHECK]
> The command finishes without errors. The `uptime-agent` service shows as **Running** in the **Services** list (services.msc). Log file: `C:\Program Files\Uptime\agent.log`. Startup errors also appear in the Windows **Event Viewer** (Application log, source `uptime-agent`).

On Windows the load average is an approximation (derived from the processor queue); temperature and Docker containers aren't collected.
:::

> [!CHECK]
> Within a minute or two the install window in the panel changes from **Waiting for connection…** to **Connected**. Open the server's page with **Go to server**; the charts start to fill.

## Alert rules {#alert-rules}

The **Alert rules** section on a server's page decides when a notification is sent. A new server gets default rules: offline after 3 min without data, CPU and RAM 10-min average at 90%, fullest disk at 85%, and reboot. Each rule can be enabled or disabled on its own; a server without rules never sends alerts.

**Warning and critical thresholds.** CPU, RAM, swap, load, temperature, network and disk rules take an optional **warning** threshold (it must be below the critical one). When the value crosses the warning threshold a *warning* is sent, when it crosses the critical threshold a *critical* alert; when the level drops you get a "downgraded from critical to warning" note, and when the value falls below the threshold a resolved notification. The incident stays a single record; the **Incidents** page shows level changes on its timeline. In the server's **Notification channels** section you can pick a level per channel: *all*, *warnings only* or *critical only* — for example Slack gets everything while your phone only rings for critical. The resolved notification goes to the channels that received the incident's highest level.

**Container alarm.** The *Container* metric alerts when a Docker container stops running. Leave the name empty and the alarm fires when **any** container previously seen on the server stops; type a name (names seen on the server are suggested) and only that container is watched — the alarm also opens when the name no longer appears at all (the container was removed). The duration is how many minutes the container must be not running; a container that restarts within seconds doesn't trigger it. On servers without Docker data (Windows, an agent without the Docker socket mounted) the rule stays silent and never produces a false alarm. Stopped containers are listed in the server page's container table with a **stopped** badge; the agent shipped with this version reports stopped containers too; older agents only report running ones, and the rule then fires when the name disappears (see [updating](#update)).

**Reboot detection.** The *Reboot* rule sends "*Name* was rebooted" when the server's boot time moves forward (by at least 60 seconds) and adds a row with the new boot time to the **Events** list on the server page. This is an instant notification: it doesn't open an incident and there is no resolved message. If you want the record but not the notification, disable the rule — reboots are still written to the list.

### Server maintenance {#server-maintenance}

Before a planned reboot or upgrade open a window on the **Maintenance windows** page and pick the servers (or *All servers*) in the **Affected servers** section; selecting monitors in the same window is optional. While the window is active no new alerts open on the selected servers and no offline or reboot notifications are sent; the server list and detail page show a **Maintenance** badge. An alert opened earlier can still resolve during maintenance (the notification is sent). When the window ends monitoring resumes where it left off; metrics still above a threshold open an alert after the normal duration.

## Install a check location {#check-location}

A check location checks your monitors from another city or network too. That way you can tell whether an outage is seen from one place only or from everywhere.

1. Under **Settings → Check locations**, click **New check location**.
2. Give it a short name describing the place (e.g. “Frankfurt”) and save.
3. Run the command shown on the server that will be the check location (it needs Docker), as **root**, pasting the whole command. It creates `/etc/uptime-probe.env` and a container named `uptime-probe`.
4. Close the window with **I've copied it, close**.
5. On a monitor's edit page, select this check location under **Locations** and choose the **Outage rule**: any location, the majority of locations or **Partial reachability split** (an outage only when all locations fail). With **Also notify on partial reachability outages** enabled, a separate notification is sent when a location goes down or becomes unreachable while the monitor stays up, and again when it recovers; uptime is not affected. On a new monitor, selecting a second location switches the rule to **Partial reachability split** and turns this notification on; you can change both before saving. Details: [Partial reachability outage](#partial-reachability).

> [!CHECK]
> Within a few seconds the check location shows as **Online** in the list. The check location sends the panel a heartbeat every **panel interval** (5 s by default); when **loss threshold** (3 by default) heartbeats in a row are missed, i.e. within 15 seconds by default, it counts as offline. A location whose connection drops (stopped, crashed) shows as offline immediately. Older agents that send no heartbeat keep the old rule (a request in the last 90 seconds). `docker logs uptime-probe` should contain a `msg="kontrol noktası başladı"` (“agent started”) line.

### Connections between check locations (mesh) {#mesh}

Check locations also connect to each other and measure the path between them: each pair keeps a single persistent TCP connection and both directions ping over it every **mesh ping interval** (5 s by default). When loss threshold replies in a row are missed, that direction counts as down. Measurements are reported to the panel in batches every panel interval. Connections are signed with a per-pair key generated by the panel (HMAC-SHA256); frames carry no secrets, so no TLS is used. Regenerating a check location's token or disabling it also rotates its keys.

- **Port:** The agent listens on `7480/TCP` by default (`MESH_ADDR`, `-` turns listening off). Open it in the firewall so other check locations can reach it, but only for the IP addresses of the other check locations, not for everyone. The agent limits unauthenticated connections per source IP and keeps a separate share for known peers, but leaving the port open to the internet only adds needless load.
- **Behind NAT:** A location that cannot listen (not reachable from outside) still connects to the listening peers itself and is measured. Tell the panel by entering `-` in the **Mesh address** field of the check location's edit dialog; a pair where neither end listens counts as “not measurable”, not as down.
- **Mesh address:** When empty, peers connect to port 7480 of the IP the check location uses to reach the panel. Enter `host:port` if a different address or port is needed.
- **Settings:** **Settings > Check locations** has the mesh ping interval (1-60 s), the loss threshold (1-10 misses in a row) and the panel interval (1-60 s). Threshold times interval must be at least 3 seconds (a single lost packet must not raise an alarm). Each check location can override these in its edit dialog; with **Use global value** selected the global setting applies.

**Verdict and notification.** When at least two check locations send heartbeats, the panel interprets all links together (including the main server) and sends a single mesh notification instead of separate "offline" ones:

- **Network partition:** the locations split into at least two groups that cannot reach each other.
- **General reachability problem:** one location is unreachable on at least two links while the others reach each other (the problem is on that location).
- **Path problem:** two locations cannot reach each other but are reachable through other locations.
- **One-way link:** one direction works, the reverse is down.
- **Insufficient observation:** a link is down but there are not enough measurements to interpret it.

The verdict waits one panel interval and is issued only if it persists (a momentary blip sends nothing). The notification includes the message owner (main server), the state of every link and the interpretation; it goes to the channels of the affected locations that have **notify when offline** selected. The incident is visible on the **Incidents** page to administrators only; when the links recover it closes and a recovery notification is sent.

**When the main server is unreachable: fallback channels.** If the main server is down or the check locations cannot reach it, the mesh notification is sent by the check locations. On the **Notifications** page edit a channel and turn on **Fallback channel** (it shows a **Fallback** label in the list; web push and iOS channels cannot be fallback channels). The panel distributes these channels' settings, encrypted, only to check locations marked as **fallback notifier** (check location edit dialog, on by default): each location gets them encrypted with a key derived from its own token (HKDF-SHA256 + AES-256-GCM); the agent keeps them encrypted in a 0600 file under `PROBE_STATE_DIR` and holds the decrypted form only in memory. When a channel changes the agent updates within one heartbeat; when the token is regenerated the old file is deleted. Distribution is written to the audit log.

- **Who sends:** among the locations that cannot reach the main server but reach each other, the fallback notifier with the smallest ID goes first and the others wait in turn, 15 s apart. The sender broadcasts a "sent" marker over the mesh connections; a location that sees it does not send. So one notification goes out per outage. If the network is partitioned, each part sends its own notification (by design). A location left on its own stays silent (the problem is most likely on its side).
- **The notification shows:** "Reported by: <check location>", the links that location sees and the interpretation.
- **When the main server is back:** the agent uploads what it sent over the fallback channel (`POST /api/probe/mesh/outbox`). The panel does not notify the same outage again; it adds "<check location> notified via fallback channel" to the incident history. An outage the main server never saw (for example while the panel was down) is recorded as a closed incident; in that case no "restored" notification is sent.
- **E-mail as a fallback channel:** the SMTP server must also be reachable from the check locations' networks; the form reminds you of this.

**Cost.** There is one TCP connection per pair; a ping frame is a few dozen bytes. With N locations there are N(N-1)/2 connections (10 locations: 45 connections) and, at the default 5 s interval, traffic per location is a few KB per minute. A shorter panel communication interval detects outages faster but increases requests to the panel by the same factor.

**Topology diagram.** **Settings > Check locations** shows a live diagram above the connection matrix: the main server on top, check locations around it. A solid line with a check mark means two-way reachability, a cross means the link is down, an arrow shows the only working direction (one-way link), and a dashed grey line means the link cannot be measured. Hover over or keyboard-focus a link to see both directions' state, round-trip time (RTT), consecutive losses and the last successful measurement. The mesh incident detail page draws the same diagram with the state at the time of the incident. Telegram notifications include the diagram as a PNG (if sending the image fails, the text is still sent), and e-mail notifications include it as an inline image; plain-text clients read the text unchanged.

### Partial reachability outage {#partial-reachability}

When the target is reachable from some locations but not from others (for example, its firewall blocks a country), it is not a full outage. With the **Partial reachability split** rule:

- If every location fails, the monitor goes **Down** and the usual outage notification is sent.
- If only some fail, the monitor stays **Up** and uptime is not affected; a “Partial reachability outage” incident opens on the **Incidents** page. If notifications are on, the title reads “Partial reachability outage: <monitor>” and each location gets a “Successful” or “Failed” line.
- A partial reachability decision needs at least one location with a healthy connection reporting “up”. If no check location can be reached, the decision rests only on the main server's result; the notification and the incident detail say so.
- If, during a partial reachability outage, the connection to the location reporting “up” drops, the outage is held for 3 more check intervals; if the connection does not come back, the monitor goes **Down**.

The main server's location name (default “Main server”) can be changed under **Settings → General**; notifications and incidents show that name.

Existing monitors keep their rule. To move a few monitors to the new rule, pick it on each edit page; for many monitors use the API (`PUT /api/monitors/{id}/locations` per monitor with `down_when: "all"` and `notify_partial: true`; also send the selected locations as `include_local` and `probe_ids`). See [Integrations](/en/docs/integrations/) for API keys and sample requests.

### Offline notification {#check-location-notification}

To be told when a check location goes down, open **Edit** from the row menu, enable **Notify when offline** and pick the notification channels. When loss threshold heartbeats in a row are missed (3 x 5 s = 15 seconds by default), a “*Name*: check location unreachable” notification is sent and an incident of type “Check location offline” is opened on the **Incidents** page; when it reconnects, a “… back online” notification closes the incident with the downtime. A restart shorter than that does not notify; raise the threshold or the interval for more tolerance. If you disable the check location yourself, nothing is sent and an open incident is closed quietly. These notifications are independent of the monitors' own channels: they go to the channels selected for the check location.

### Second line (OOB) {#oob}

If the check location's server has a second network connection (OOB, management line, backup line), the agent moves its panel connection to that line when it can't reach the panel over the primary line. The check location then doesn't show as “offline” when the primary line fails; the panel knows which line it is on and notifies you.

Only the agent's **connection to the panel** (job list, results, heartbeat, metrics, updates) switches lines. The checks the agent runs (HTTP, ping, DNS etc.) and the mesh connections always follow the operating system's routing.

**Enter the OOB IP.** In the **Settings → Check locations** list, open **Edit** from the row's menu and in the **OOB (second line)** section enter the second line's IP address in **OOB IP address**, and optionally a name shown in notifications in **Line name** (default “OOB”, at most 40 characters). Clearing the IP turns the feature off. Loopback (`127.0.0.1`, `::1`), multicast and `0.0.0.0` style addresses are rejected.

**IP lock.** When the [IP lock](#ip-lock) is on, the panel accepts requests from the OOB IP in addition to the locked primary IP. A request from the OOB IP never changes the lock; the lock is pinned only by the first request over the primary line. The OOB IP is compared as a full address (not a /64 block for IPv6).

**Finding the interface.** The agent looks for the OOB IP given by the panel among the server's network interfaces and binds the panel connection to that interface (source address = OOB IP). If the OOB IP lives on a NAT device in front of the server (a public IP) rather than on the server, no interface is found: the panel shows an **OOB interface not found** warning and the agent doesn't switch to OOB. In that case add the interface name to the agent's settings file (`/etc/uptime-probe.env`), e.g. `PROBE_OOB_IFACE=eth1`; that interface's address of the same family (IPv4/IPv6) as the panel address is used as the source. Restart the agent; in Docker recreate the container (`docker restart` doesn't re-read the settings file).

**Linux.** The connection is bound to the interface with `SO_BINDTODEVICE` and to the OOB IP. This needs the `CAP_NET_RAW` capability (or root); the Docker install command already grants it (`--cap-add NET_RAW`). Without it only the source address is bound, and the policy routing rule below is **required** for packets to leave through the OOB interface. Even with the capability, set up the same rule if the OOB interface has no gateway of its own (the default route is only on the primary line):

```bash
# separate routing table for the OOB interface (e.g. eth1, gateway 10.20.0.1, OOB IP 10.20.0.15)
echo "100 oob" >> /etc/iproute2/rt_tables
ip route add default via 10.20.0.1 dev eth1 table oob
ip rule add from 10.20.0.15 table oob
# check
ip rule
ip route show table oob
curl --interface eth1 -sI https://bekci.example.com/healthz
```

These commands are lost on reboot. To make them permanent, add them to your distribution's network configuration (netplan: `routing-policy` and `routes` with `table: 100`; NetworkManager: `ipv4.routing-rules` and `ipv4.routes ... table=100`; ifupdown: `post-up` lines on the interface).

**Docker.** On the default bridge network the container doesn't see the server's OOB interface. Run a check location that uses OOB on the host network: replace `-p 7480:7480` in the install command with `--network host` (no port publishing is needed on the host network; mesh listens on port 7480 directly). With Compose, add `network_mode: host` to the service and remove its `ports:` lines.

**Windows.** The connection is bound to the OOB interface with `IP_UNICAST_IF`; no extra privileges are needed. The OOB interface must have a gateway (otherwise Windows can't send the packets). For NAT, add the interface name (`PROBE_OOB_IFACE=Ethernet 2`) to `C:\Program Files\Uptime\agent.env`.

**Switching.** The agent switches to OOB when both conditions hold:

- Loss threshold (Settings → Check locations, default 3) requests in a row to the panel over the primary line failed with a connection error (could not connect, timeout). `4xx`/`5xx` responses from the panel don't count; if the panel answers, the line is fine.
- The panel's `GET /healthz` answered successfully over the OOB line.

If mesh is on and the agent still reaches at least one peer over the primary line, it doesn't switch: the problem is on the panel's side, not the line. Open connections are closed on the switch and re-established over OOB. With default settings the switch happens about loss threshold x panel interval (3 x 5 s = 15 s) after the primary line fails. The log shows `ana hattan Main'e ulaşılamıyor; OOB hattına geçildi` (“panel unreachable over the primary line; switched to the OOB line”).

**Switching back.** After at least **5 minutes** on OOB, the agent returns to the primary line once it gets **3 successful** `/healthz` responses in a row over it (log: `ana hatta dönüldü`, “back on the primary line”). If the OOB line fails too, there is no wait: a single successful `/healthz` over the primary line is enough.

**Notifications.** On the switch “*Name* cannot connect over the primary line, now connected via *OOB name*” is sent, on the return “*Name* is back on the primary line” (with the time spent on the second line). They go to the check location's **Notify when offline** channels ([Offline notification](#check-location-notification)); for a server agent, to the server's notification channels. The badge in the check locations list shows the active line (**Primary line** or “Via *OOB name*”) and when it switched.

**Check results while on OOB.** While on OOB the agent's checks still leave over the primary (broken) path, so that location's results don't count towards the outage decision and the location is treated as “unknown” (shown as a note on the location card). Even if a location on OOB reports “Failed”, no partial reachability outage or outage is opened.

The agent reports the active line on every request with the `X-Probe-Uplink` header (`primary` or `oob`) and the interface state with `X-Probe-OOB-Iface` (`ok` or `missing`); a reverse proxy in front of the panel must not strip these headers.

## Files the install creates {#files}

| Install | Program | Token (settings file) | Service / container |
|---|---|---|---|
| Server agent, Docker | `uptime-agent-bin` volume | `/etc/uptime-agent.env` | `uptime-agent` container |
| Server agent, systemd | `/usr/local/bin/uptime` | `/etc/uptime-agent.env` | `uptime-agent` service |
| Server agent, Windows | `C:\Program Files\Uptime\uptime.exe` | `C:\Program Files\Uptime\agent.env` | `uptime-agent` service |
| Check location, Docker | `uptime-probe-bin` volume | `/etc/uptime-probe.env` | `uptime-probe` container |

### Staying connected during a DNS outage {#dns-cache}

When the agent resolves the panel's domain, it writes the IP addresses to `uptime.dns.json` in the program directory (readable by the owner only; change the directory with `PROBE_STATE_DIR`). The name is resolved again every hour. If the DNS server does not answer or the name is not found, the agent keeps connecting with the **last known IP**; there is no time limit, and the agent uses the IP from the file even if it restarts meanwhile. Once DNS works again the new IP is picked up immediately.

- This only applies to the agent's connection to the panel; the checks the agent runs (HTTP, DNS, etc.) resolve names as usual.
- The connection is still verified against the panel's domain (TLS certificate and SNI); if a different server now sits at the old IP, the connection is refused.
- If the program directory is not writable, the cache is kept in memory only (it is empty after the agent restarts).

## Server inventory {#inventory}

Every five minutes the agent collects the server's inventory and sends it to the panel when something changes, and at least once an hour. It appears on the **Inventory** tab of the server page, with search and filters:

- **Services:** systemd units, their state and whether they start at boot.
- **Containers:** name, image, state, health and restart count. Opening a row shows CPU and memory charts for the last 24 hours.
- **Ports:** listening TCP/UDP ports and their process. Ephemeral UDP ports are left out.
- **Certificates:** local files (`/etc/letsencrypt/live`, `/etc/ssl/private`, web server folders, the Caddy Docker volume) and certificates read from listening ports with a TLS handshake.
- **Disk partitions:** mount point, device, file system and size. Opening a row shows a usage chart.

Environment variables and private keys are **not collected**. Passwords, tokens and connection string passwords in command lines are masked on the agent before sending, and again by the panel when saving.

An incident opens and the server's notification channels are alerted 14, 7 and 1 days before a certificate expires. Change the thresholds under **Settings > General > SSL alert days**; leave the field empty to turn alerts off. The incident closes by itself when the certificate is renewed. To leave a certificate out of alerts, use **Ignore** on the Inventory tab.

| Variable | Default | Purpose |
|---|---|---|
| `INVENTORY` | `1` | `0` turns the inventory off on this agent. |
| `SECURITY` | `1` | `0` turns the security report (see [Security](#security)) off on this agent. |
| `PROBE_CERT_DIRS` | empty | Extra certificate folders (separated by `:`). |
| `PROBE_TLS_SCAN` | `on` | `off` stops connecting to listening ports. |
| `PROBE_TLS_SNI` | empty | Domain names to try when scanning ports (comma separated). |

On Windows only disk partitions are collected for now; services and ports are not supported. An agent running in Docker sees services and ports when the host file system is mounted (`HOST_ROOT`, `HOST_PROC`, `HOST_SYS`). Older agents do not send an inventory; the tab then asks you to update the agent.

## Server events and disk forecast {#events}

The **Events** tab on the server page lists, in time order: reboots, processes killed for lack of memory (OOM), failed or recovered services, stopped, restarted or updated containers, opened or closed ports, and alerts starting and ending. Records are kept for one year.

For OOM the agent watches the `/proc/vmstat` counter and reads the process name from `/dev/kmsg`. If the kernel log cannot be read the event is still stored, without a process name. Service, container and port events come from the inventory round (every 5 minutes).

**Kernel error lines.** From the same `/dev/kmsg` stream the Linux agent also picks up and records on the Events tab: disk I/O errors (`I/O error, dev sda`, `Buffer I/O error`), file system errors (`EXT4-fs error`, XFS corruption or metadata I/O errors, `BTRFS error`), processes hung waiting for I/O (`blocked for more than ... seconds`), hardware errors (Machine Check) and processes crashing with a segfault (`segfault at`). Lines for the same disk or process in one round are counted in a single record whose detail is the first line itself. Lines logged before the agent started are not read. On an unprivileged Docker agent `/dev/kmsg` is not available and these records do not appear.

**Kernel error rule.** In alert rules the "Kernel error lines" metric (`kernel_err`) counts these records: an incident opens when the number of lines of the selected kinds within the window (minutes) reaches the threshold, and closes when it drops below. The kind filter defaults to the severe kinds (disk I/O, file system, hardware); hung processes and segfaults are selected in a separate rule. New servers get the severe kinds rule enabled at 1 line in 10 minutes and the hung process + segfault rule disabled; servers added before this release get the severe kinds rule disabled. The incident subject is the most frequent disk or process.

**OOM rule.** The "Out of memory kills (OOM)" metric (`oom`) counts the OOM records in the timeline: an incident opens when the number of processes the kernel killed for lack of memory within the window (minutes) reaches the threshold; the incident subject is the most killed process, and it closes when the window count drops below the threshold. With a process name in the filter (e.g. `java`, case-insensitive) only that process is counted. New servers get it enabled with 1 kill in 10 min; on upgrade it is added disabled to existing servers, enable it in Alert rules. Linux only.

**Disk forecast:** the panel derives each partition's growth rate from the last 7 days of hourly usage. The Disks table on the server page shows days left and daily growth; the Servers list flags partitions with under 30 days left. A forecast needs at least 12 hours of data, until then it reads "Collecting data". If usage is not growing it reads "Stable".

Two alert rules are on by default for every server; change the thresholds in the server's Settings dialog:

- **Disk full forecast:** opens an alert and notifies when a partition will be full within 7 days. It closes once the time left exceeds 1.5 times the threshold. Irregular growth (R² under 0.5) does not open a new alert.
- **Rapid disk growth:** alerts when a partition grows by 5 points or more within 60 minutes. It closes when the rise falls under 60% of the threshold.

Older panels ignore the `events` field; older agents send no events, but inventory-based events and the forecast still work.

## Monthly traffic {#traffic}

The **Monthly traffic** card on the server detail page shows total inbound and outbound data for the selected month and the 95th percentile (the "burstable" measure on hosting bills, in Mbit/s); the last 12 months can be selected. Values come from the chart rollups: 10-minute averages for the last 4 weeks, hourly averages for older months. Short bursts are therefore smoothed and the result can be slightly lower than a provider's 5-minute measurement. Time when the agent sent no data is not counted; the "time with measurements" ratio under the card shows this. The 95th percentile is computed from the larger of inbound and outbound in each bucket; inbound and outbound are also listed separately. The same summary is available from the API: `GET /api/servers/{id}/traffic?month=2026-12` (a read-only key is enough).

## Processes and failed services {#processes}

**Top resource-consuming processes.** On every sample the Linux agent reads `/proc/<pid>/stat` and sends the union of the 10 processes using the most CPU and the 10 using the most memory (RSS), at most 20 processes. The CPU share is usage between two samples relative to all cores of the machine, the same scale as the CPU value on the server page. The list appears in the **Top resource-consuming processes** card on the server page. The panel does not store it in the database, only the latest sample is kept; past process usage cannot be queried. To see host processes from the Docker agent, mount the host `/proc` and set `HOST_PROC`; otherwise only the container's own processes are visible. The Windows agent builds the same list from process CPU time and working set; protected processes it is not allowed to open are left out.

**Failed systemd units.** On every sample the agent lists failed units with `systemctl list-units --state=failed` (in the Docker agent on the host when `HOST_ROOT` is mounted, which needs `SYS_CHROOT`). When a unit has failed, the server page shows a red badge; non-service units (e.g. timers) that fail and recover add *unit failed* / *unit recovered* lines to the **Events** tab. The *Failed units / services* rule under **Alert rules** takes a name or pattern filter (e.g. `backup-*`) so only the units you care about are counted. New servers get the rule enabled (1 unit, 5 min); servers added before this feature get it disabled, turn it on yourself.

**Windows services.** The Windows agent fills the same field with services whose startup type is *Automatic* (including delayed) but which are stopped; trigger-start services and well-known services that stop on their own after finishing (Google/Edge updaters, `sppsvc`, `RemoteRegistry`, `MapsBroker` and similar) are not counted. The badge, Events rows and the *Failed units / services* rule work as on Linux; use the service short name in the filter (e.g. `W3SVC`, `MSSQL$SQLEXPRESS`, `MSSQL*`).

**Read-only file systems.** On disk or file system errors (e.g. ext4 `errors=remount-ro`, an XFS shutdown) the kernel switches the mount to read-only: the disk does not look full, but applications can no longer write. On every sample the agent reads the mount options (`/proc/1/mountinfo`; `HOST_PROC` for the Docker agent); the disk table shows a *read-only* badge next to such a mount. A mount only counts as a problem if it is expected to be writable: it was seen writable while the agent was running, or `/etc/fstab` defines it without `ro` (`HOST_ETC` or `HOST_ROOT` for the Docker agent). ISO, squashfs and mounts mounted with `ro` are not counted. Going read-only and recovering add *became read-only* / *is writable again* lines to the **Events** tab. The *Read-only file systems* rule takes an optional mount (e.g. `/var`) to count only that mount. New servers get the rule enabled (1 mount, 1 min); servers added earlier get it disabled. Linux only.

**RAID and ZFS health.** On every sample the agent reads `/proc/mdstat` (mdadm software RAID) and, when present, `zpool list -H -o name,health` (the Docker agent needs `HOST_PROC` for `/proc/mdstat`, and `HOST_ROOT` plus `SYS_CHROOT` for `zpool`). The **RAID and ZFS** card on the server page lists every array with its state: *Healthy*, *Resyncing* (resync/check), *Rebuilding* (recovery), *Degraded* (missing or failed disk, ZFS DEGRADED), *Failed* (inactive, ZFS FAULTED/UNAVAIL). A degraded, rebuilding or failed array shows a red badge and adds *RAID degraded* / *RAID recovered* lines to the **Events** tab. The *Degraded RAID/ZFS arrays* rule takes an optional array name (e.g. `md0`, `rpool`) to count only that array. New servers get the rule enabled (1 array, 2 min); servers added earlier get it disabled. Linux only.

**SMART disk health.** When `smartctl` (smartmontools 7 or later) is installed, the agent reads every disk in the background every 30 minutes (`smartctl --scan-open` + `smartctl -j -n standby`); sleeping disks are not woken up, that round is skipped. The agent must run as root; the Docker agent needs `HOST_ROOT`, `SYS_CHROOT` and access to the disk devices (`--device /dev/sda` or `--privileged`). The **Disk health (SMART)** card on the server page lists every disk with model, state and temperature. *Failed*: the disk's own health check did not pass. *Warning*: pending or uncorrectable sectors, NVMe media errors or critical warning, wear at 90% or above. Reallocated sectors alone are not a warning; when the count grows, a *reallocated sectors increased* line is added to the **Events** tab. Lines are also added when a problem starts and clears. The *Disks with SMART problems* rule takes an optional disk name (e.g. `sda`, `nvme0`) to count only that disk. New servers get the rule enabled (1 disk, 5 min); servers added earlier get it disabled. Linux only.

**LVM thin pool.** Every 5 minutes the Linux agent reads data and metadata usage of thin pools (e.g. Proxmox `pve/data`, i.e. local-lvm) with `lvs`; with `HOST_ROOT` mounted, the Docker agent runs the host's `lvs` through chroot. When a pool fills up, writes to thin volumes stop; a full metadata area switches the pool to read-only and needs repair. The **LVM thin pools** card on the server page shows each pool with size, data and metadata percentage. The *LVM thin pool usage* rule looks at the larger of data and metadata usage of the fullest pool; an optional pool name (`pve/data` or just `data`) watches only that one. New servers get the rule enabled (90%, 5 min); servers added earlier get it disabled. Without lvs or thin pools the rule is not evaluated.

**Docker Swarm services.** When the agent runs on a Swarm manager it reads the desired and running task counts of every service from the Docker socket (`GET /services?status=true`, Docker 20.10+); on a worker node or with Swarm off it sends nothing and retries every 5 minutes. Jobs (`replicated-job`, `global-job`) are not counted. The *Swarm service missing replicas* rule looks at the service missing the most replicas (desired - running); an optional filter selects a single service (`web`) or a prefix ending in `*` (`app_*`, the services of a stack). The rule is on for every server (1 replica, 5 min); data only comes from managers, so it is never evaluated elsewhere. With several managers the same incident opens on each manager server; keeping the rule on for just one of them is enough.

**Ceph cluster.** On a Linux server with `/etc/ceph/ceph.conf` (e.g. a Proxmox Ceph node) the agent reads cluster health (HEALTH_OK, HEALTH_WARN, HEALTH_ERR), the active health check codes (such as `OSD_DOWN`, `PG_DEGRADED`) and OSD counts with `ceph status -f json` every 5 minutes; without ceph.conf the command is never run. The client keyring (`ceph.client.admin.keyring`) must be readable; with `HOST_ROOT` mounted, the Docker agent runs the host's `ceph` through chroot. The *Ceph cluster health* rule has two options: *Health status* (threshold 1 = HEALTH_WARN, 2 = HEALTH_ERR; the incident subject lists the status and check codes) and *OSDs down* (number of OSDs that are not up). Both are on for every server (HEALTH_ERR 5 min, 1 OSD 5 min); data only comes from Ceph nodes, so they are never evaluated elsewhere. With a warning threshold of 1, HEALTH_WARN opens a warning and HEALTH_ERR a critical incident. If the same cluster is watched on several nodes the incident opens on each node; keeping the rule on for one node is enough.

**WireGuard peers.** On every round the Linux agent reads the latest handshake time of WireGuard peers with `wg show all dump`; private and preshared keys are not sent to the panel, a peer is named by the first 8 characters of its public key (`wg0/AbCd1234`). The `wg` tool (wireguard-tools) and root or `CAP_NET_ADMIN` are required; the Docker agent runs the host's `wg` with `HOST_ROOT`, `SYS_CHROOT`, `NET_ADMIN` and `--network host`. The **WireGuard peers** card on the server page shows each peer with allowed IPs, latest handshake and traffic. The *WireGuard peer not handshaking* rule looks at the minutes since the latest handshake of the stalest peer; an optional filter selects an interface (`wg0`) or a single peer (`wg0/AbCd1234`). Peers handshake every 2 minutes while there is traffic; an idle peer does not, so `PersistentKeepalive = 25` is recommended on tunnels that must stay up. A peer that never connected (e.g. a laptop client that is offline) only counts when keepalive is on or the filter selects it explicitly; its age is measured from when the agent first saw it. The rule is disabled on every server (10 min, 2 min). Linux only.

**IPMI sensors.** On physical servers the Linux agent reads BMC sensors (fans, temperatures, voltages, power supplies) with `ipmitool -c sdr list` every 5 minutes; without `/dev/ipmi0` (virtual machines, boards without a BMC) ipmitool is never started. Reading needs the `ipmitool` package and the `ipmi_devintf` module; with `--device /dev/ipmi0` and `HOST_ROOT` mounted, the Docker agent runs the host's ipmitool through chroot. The **IPMI sensors** card on the server page highlights warning (nc) and critical (cr, nr) sensors; the full list is in a collapsible section. The *Critical BMC sensors* rule counts sensors in critical or non-recoverable state (warning thresholds are not counted); an optional sensor name part (`FAN`, `PS1`) watches only those. New servers get the rule enabled (1 sensor, 2 min); servers added earlier get it disabled. Without a BMC or ipmitool the rule is not evaluated.

**UPS (uninterruptible power supply).** On every round the agent asks the local NUT server (`upsd`, `127.0.0.1:3493`) and the apcupsd network server (NIS, `127.0.0.1:3551`) with its own client; `upsc` or `apcaccess` are not needed. The Docker agent sees the same addresses with `--network host`. Change the addresses with `UPS_NUT_ADDR` and `UPS_APC_ADDR` (`-` turns that source off); `UPS=0` turns both off. For NUT, `LISTEN 127.0.0.1` in `upsd.conf` is enough, no user name is needed. The **UPS** card on the server page lists every UPS with model, state (on mains, on battery, low battery), charge, runtime left and load. The *UPS on battery* rule counts UPS units that switched to battery or have a low battery; an optional UPS name (e.g. `ups`) counts only that one. Switching to battery and back to mains is written to the **Events** tab. New servers get the rule enabled (1 UPS, 1 min); servers added earlier get it disabled. Linux and Windows.

**conntrack and TCP retransmits.** The Linux agent reads the fill level of the connection tracking table (`nf_conntrack` entries / `nf_conntrack_max`; not sent when the module is not loaded) and the share of outgoing TCP segments retransmitted between two samples (`/proc/net/snmp`); the Docker agent sees the host network namespace. Both appear on the second line of the Network tile on the server page. The *conntrack table* rule (default 80 %, 5 min) warns before the table fills up; on a full table new connections are silently dropped (raise it with `sysctl net.netfilter.nf_conntrack_max`). The *TCP retransmits* rule (default 5 %, 10 min) points at packet loss or congestion. Both rules are disabled by default.

**TCP connection counts.** The Linux agent counts established TCP connections (`/proc/net/snmp` CurrEstab: ESTABLISHED and CLOSE_WAIT, IPv4 + IPv6) and connections in TIME_WAIT (`/proc/net/sockstat` tw); it does not walk the socket table, so it stays cheap on busy servers. Both appear in the Network tile. The *Established TCP connections* rule (default 20,000, 10 min) points at an attack, a connection leak or a pool problem; the *TIME_WAIT connections* rule (default 30,000, 10 min) warns about local port exhaustion. Tune the thresholds to the server's normal load; both rules are disabled by default.

**Resource pressure (PSI).** On Linux 4.20 and later the agent reads `some avg60` from `/proc/pressure/cpu`, `memory` and `io`: the share of the last minute in which at least one task was stalled on CPU, memory or disk I/O. Unlike usage percentages it shows real delay: memory can be 70 % full with zero pressure, or 40 % full with high pressure caused by swapping. CPU and I/O pressure appear on the second line of the CPU tile on the server page, memory pressure on the Memory tile. The *Memory pressure (PSI)* (default 10 %, 10 min) and *I/O pressure (PSI)* (default 20 %, 10 min) rules are disabled by default. If the kernel runs with `psi=0` (some distributions need the `psi=1` boot parameter) nothing is sent and the rules are not evaluated.

**Open file handles and swap in/out.** The Linux agent reads the system-wide number of open file handles and its share of the `fs.file-max` limit from `/proc/sys/fs/file-nr`, and computes the rate of pages (4 KB) read from and written to swap between two samples from the `pswpin`/`pswpout` counters in `/proc/vmstat`. The open file share appears on the Load tile; when there is at least one page per second of swap traffic, the in/out rates appear on the Memory tile. Constant swap traffic means memory is short even when swap usage looks low. The *Open file handles* (default 80 %, 5 min; when full you get "Too many open files") and *Swap in/out* (in + out combined, default 1000 pages/s, 10 min) rules are disabled by default. With the Docker agent the values are read from the host via `HOST_PROC`.

**Disk busy and await.** The Linux agent reads the `io_ticks` counter plus the read/write operation counts and times of every physical disk (partitions, loop, ram and device-mapper devices excluded) from `/proc/diskstats`; between two samples it sends the utilisation (%) and name of the busiest disk and the worst per-disk average I/O wait (including queueing, ms). They appear on the second line of the Disk tile. The *Disk busy* (default 90 %, 10 min) and *Disk await* (default 100 ms, 10 min) rules are disabled by default. SSD and NVMe disks serve requests in parallel, so 100 % utilisation alone does not mean saturation; on them await is the more reliable signal. With the Docker agent the values are read from the host via `HOST_PROC`; the Windows agent does not send them.

**Container memory and CPU.** On an agent that monitors Docker containers, the *Container memory* rule watches a running container's memory use as a share of its limit (`--memory`; the server's total RAM when unlimited), and the *Container CPU* rule its CPU use relative to the whole server (a container filling one core on 4 cores is 25 %). With a container name in the rule only that container is evaluated; with an empty name the busiest container in each sample is. The incident and notification are about the container by name. A container nearing its memory limit gets OOM-killed, so this rule warns before the restart rule would. Both rules are disabled by default (memory 90 % 5 min, CPU 90 % 10 min); stopped containers are not counted.

**Unhealthy container.** When a container with a Docker healthcheck turns `unhealthy`, the *Unhealthy containers* rule (default: at least 1 container for 3 min) opens an incident; it catches an application that stopped answering even though its container keeps running. With an empty name any container counts, with a name only that container; the incident is about the unhealthy containers by name. Containers without a healthcheck or in `health: starting` are not counted. The timeline records *container unhealthy* / *healthy again*, and the container table shows a red *unhealthy* badge. The rule is enabled on new servers; on servers added before this release it is disabled and can be turned on under Alert rules.

**Expected port not listening.** When a service crashes or does not come back after a restart, its port closes. Enter the expected ports in the *Expected port not listening* rule, comma separated (e.g. `443, 3306, 53/udp`; TCP when no protocol is given, at most 16 ports). If the number of ports not listening in the inventory stays at the threshold for the rule's duration (default: 1 port, 5 min), an incident opens about the missing ports; it closes once the ports are back. The source is the server inventory (Linux only, collected every 5 min); without an inventory, or when it is older than 2 hours, the rule makes no decision and an open incident stays as it is. The listening address does not matter (127.0.0.1 counts too). The rule is not added by default; add it per server under Alert rules.

**Container restart loop.** A container that crashes and is brought back again and again by its Docker restart policy looks like it is running; the *Container restarts* rule (default: one container at least 3 times within 15 min) catches it. The source is the `RestartCount` increase in the inventory (collected every 5 min; each increase lands on the timeline as a *restarted* entry); with an empty name the container with the most restarts counts, with a name only that container, and the incident is about the container by name. The incident closes once the count in the window drops below the threshold. A container recreated with `docker compose up` starts from zero and is not counted. The rule is enabled on new servers; on servers added before this release it is disabled and can be turned on under Alert rules.

**Network interface errors and dropped packets.** The Linux (`/proc/net/dev`; the Docker agent sees the host network namespace) and Windows agents read the receive+transmit error and drop counters of each interface; the rate between two samples on the worst interface is sent (packets/s). When above zero it appears on the second line of the Network tile on the server page. The *Network interface errors* rule (default 10 pkt/s, 5 min) points at a cable, port or driver problem; the *Dropped packets* rule (default 100 pkt/s, 5 min) at a full ring buffer (raise it with `ethtool -G`) or overload. Some kernels also count frames of unknown protocols as dropped, so both rules are disabled by default.

**Network link state.** The Linux agent reads the link state and speed of physical (and bond) interfaces from `/sys/class/net/<interface>/operstate` and `speed` (the Docker agent needs the host sysfs as `HOST_SYS`). Bridges, VLANs, bond members, virtual interfaces and administratively disabled interfaces (`ip link set down`) are not counted. The timeline records when a link goes down, comes back and when its speed changes (e.g. 1000 -> 100 Mbit/s: a bad cable or port negotiation problem). The *Network links down* rule (default at least 1 interface for 2 min) opens an incident; with an empty name any interface counts, with a name (e.g. `eth1`) only that interface, and the incident is about the interfaces by name. An unused interface left enabled would always show no link, so the rule is disabled by default; filter by name when turning it on if needed. The Windows agent sends the same information for wired physical adapters and NIC Teaming teams (Wi-Fi, Hyper-V vEthernet, VPN and disabled adapters are not counted); filter by connection name (e.g. `Ethernet 2`).

**Clock synchronization.** On every sample the Linux agent reads the kernel NTP state (`adjtimex`, no privileges needed; the Docker agent sees the host clock too). When the clock is not synchronized, the server page shows a red *Clock not synced* badge. The *Clock not synchronized* rule alerts when the clock is unsynchronized or the kernel's estimated clock error exceeds the threshold (ms); certificate checks, two-factor codes and log timestamps suffer from a drifting clock. New servers get the rule enabled (1000 ms, 15 min); servers added before this feature get it disabled. To fix it, make sure `chrony` or `systemd-timesyncd` is running (`timedatectl`). The Windows agent reads the same information every five minutes from the Windows Time service (`w32tm /query /status`, parsed independently of the display language): leap indicator 3 or source *Local CMOS Clock* means unsynchronized, and the error estimate is half the root delay plus the root dispersion. If the *Windows Time* (W32Time) service is stopped, the clock counts as unsynchronized; to fix it, set the service to start automatically and run `w32tm /resync`.

## Security {#security}

The **Security** tab on the server page shows the security report the agent sends every 15 minutes: pending updates, whether a reboot is required, failed login attempts, open sessions, the firewall and, on Windows, Defender. The report is sent as soon as it changes and every 3 hours otherwise; if there were failed logins, a short report goes out every round. The agent installs nothing extra for this and uses the system's own tools. To turn the security report off on one agent, set `SECURITY=0` (see [inventory variables](#inventory)).

The **Fleet security** strip above the **Servers** list counts servers awaiting security updates, awaiting a reboot, with the firewall off and with a Defender problem; clicking an item filters the list to those servers. Small badges on each row show the same per server. The same summary is available with a read-only API key at `GET /api/security/summary` (see [read-only access](/en/docs/integrations/#read-only)).

### What is read from where {#security-sources}

| System | Updates | Reboot | Failed logins | Firewall |
|---|---|---|---|---|
| Debian / Ubuntu | apt simulation (no download, no install); security = `-security` repository, Ubuntu Pro ESM included | `/run/reboot-required` and its package list | SSH: journal, otherwise `/var/log/auth.log` | ufw, nftables, iptables |
| RHEL / Alma / Rocky / Fedora | `dnf` from cache; security and severity from errata | `dnf needs-restarting -r` | SSH: journal, otherwise `/var/log/secure` | firewalld, nftables, iptables |
| CentOS 7 (yum) | `yum` from cache; the distribution publishes no errata, so the security count is "unknown" | `needs-restarting -r` | SSH: journal, otherwise `/var/log/secure` | firewalld, iptables |
| SUSE / openSUSE | `zypper` (without refreshing repositories); security patches separately | `zypper needs-rebooting` | SSH: journal | firewalld, nftables |
| Windows Server | Windows Update's last scan (no network access); KB, title, severity, failed installs in the last 30 days | pending reboot registry keys | Security log 4625; locked-out account 4740 | per profile (Domain, Private, Public) |

If no tool is available, the newest installed kernel is compared with the running one to decide on a reboot. The package list holds at most 500 rows; the total is kept separately. How many days a package "has been waiting" is counted from when the panel first saw it. Sessions are read from `utmp` on Linux (SSH and local terminal) and from Remote Desktop sessions on Windows. On Windows the Defender card shows real-time protection, signature age, last scans, threats in the last 30 days and tamper protection; on a server with third-party antivirus the card says "Microsoft Defender not found".

> [!NOTE] The agent only reads
> The agent only reads: it does not install packages, does not refresh the package index itself and does not change firewall rules. On Debian and Ubuntu the index is refreshed by the system's `apt-daily` timer, on the RHEL family by `dnf-makecache.timer`. If the index is old, the tab shows "the package index was refreshed N days ago"; if there is no `dnf` cache at all, a "package index has never been downloaded" note appears instead of the update count.

### Permissions {#security-permissions}

With the direct (systemd) install the agent runs as root, but the service unit limits its capabilities: `CapabilityBoundingSet=CAP_NET_RAW CAP_DAC_READ_SEARCH CAP_SYS_ADMIN CAP_SETUID CAP_SETGID CAP_SETPCAP CAP_KILL`. `CAP_NET_RAW` is for ping; `CAP_DAC_READ_SEARCH` lets the agent **only read** folders owned by other users (mail queue, backup folders, credential files); it grants no write or configuration rights. `CAP_SYS_ADMIN CAP_SETUID CAP_SETGID CAP_SETPCAP CAP_KILL` are only for the plugin sandbox: the agent runs each plugin in namespaces it creates itself, with a read-only root and as `nobody` (no D-Bus or systemd-run needed). On older installs without this line the mail queue check reports "queue folder not readable": change the line in `/etc/systemd/system/uptime-agent.service` as above and run `systemctl daemon-reload && systemctl restart uptime-agent`, or take the install command from the panel again. The unit also limits the file system (`ProtectSystem=strict`, `ProtectHome=read-only`): the root is read-only; only the program folder `/usr/local/bin` (self-update), `/var/log` and the package manager caches stay writable (`ReadWritePaths`). If you set a different state folder with `PROBE_STATE_DIR`, add it to the `ReadWritePaths` line. Sockets are limited to `AF_UNIX AF_INET AF_INET6 AF_NETLINK`. Plugins run in the agent's sandbox; if the unit does not grant these capabilities (older install) or the kernel is older than 5.12, they run in a separate transient systemd unit. `PLUGIN_SANDBOX=systemd` forces the old path.

Reading firewall rules (ufw, nftables, iptables) needs `CAP_NET_ADMIN` in the kernel; the unit does not grant it, so the firewall card shows "last query failed". If you run the agent as a non-root user:

- apt and dnf update counts need no privileges; `zypper` needs root (if its lock is busy, it retries next round).
- For the SSH log the user must be in the `systemd-journal` (journal) or `adm` (`/var/log/auth.log`) group; if it cannot be read, the card says the SSH log could not be read.
- Reading ufw, nftables and iptables rules needs root; if the query fails, the card shows the last known state with a "last query failed" note.

On Windows the agent service is installed as LocalSystem, which is required to read the Security log (4625/4740). If you run the service under another account, the failed-login card shows a "last query failed" note; the other sections keep working.

### Docker agent {#security-docker}

An agent installed with Docker sees the server's root directory mounted read-only (`-v /:/host:ro,rslave -e HOST_ROOT=/host`) and runs the server's **own** tools on that root with `chroot`: the package manager (apt, dnf), `journalctl`, `firewall-cmd`, `systemctl`. Updates, SSH logins, open sessions, the firewall and the reboot requirement are therefore collected just like with a direct install; the inventory also lists stopped and failed services. Because the root is read-only nothing changes on the server: the package manager's log and lock files go to the container's temporary directory, and queries use the local package cache (no network access).

The container gets a single capability for this: `--cap-add SYS_CHROOT` (every other capability is dropped with `--cap-drop ALL`, `no-new-privileges` is on). Docker agents installed before this release lack it: even after the agent updates itself, the tab shows a "no chroot permission" note. Recreate the container to grant it: get the current Docker command with the server's **Install command** button in the panel (the token is renewed), then on the server run `docker rm -f uptime-agent` followed by the command. The program volume (`uptime-agent-bin`) and the server's history are kept. If the root is not mounted at all, the note names the mount to add.

Limitations:
- Reading nftables and iptables rules requires `NET_ADMIN`, which the container does not have. On a server using firewalld or ufw the state (on/off) still arrives, the rule count does not. If neither is present the card says "no NET_ADMIN capability"; add `--cap-add NET_ADMIN` to the container if you want to see the rules.
- SUSE (zypper) and yum (CentOS 7) may not be able to query updates because they cannot write their lock file on a read-only root; the card then shows a "last query failed" note. Install the agent with the **Direct (systemd)** method on these systems.

### Docker socket {#docker-socket}

> [!WARNING] `:ro` does not protect the socket
> Mounting `docker.sock` read-only only makes the file itself read-only; the Docker API behind it can still be written to. Any process that can open the socket can start a new privileged container and gain **full root on the host**. Mount the socket only if you really need the container inventory.

For a stricter setup, give the agent a proxy that only allows read endpoints instead of the socket itself. Example ([docker-socket-proxy](https://github.com/Tecnativa/docker-socket-proxy)): the proxy exposes only the container list and stats, `POST` requests are refused.

```bash
docker run -d --name docker-read --restart unless-stopped \
  -p 127.0.0.1:2375:2375 -e CONTAINERS=1 -e POST=0 \
  -v /var/run/docker.sock:/var/run/docker.sock:ro \
  tecnativa/docker-socket-proxy
echo 'DOCKER_HOST=tcp://127.0.0.1:2375' >> /etc/uptime-agent.env
docker restart uptime-agent
```

In that case install the agent with the box **unticked** (no socket). The proxy listens only on `127.0.0.1`; the agent reaches it because it runs with `--network host`. For a direct (systemd) install, add the same `DOCKER_HOST` line to `/etc/uptime-agent.env` and run `systemctl restart uptime-agent`.

#### Trust boundary {#trust-boundary}

The agent trusts the panel: an administrator on the panel chooses the checks and plugins the agent runs, and the agent updates itself when the panel is updated. The Docker agent also sees the server's root directory (`/:/host`, read-only) and, if ticked, the Docker socket. So taking over the panel means access to the servers connected to it. If the panel is reachable from the internet, use strong passwords and two-factor authentication, keep administrator accounts few, and protect the panel server as well as the agent servers.

### Provider firewall {#security-provider}

The agent only sees the server's own firewall: it counts as **On** if there is a blocking rule or a default "drop/reject" policy in the incoming (INPUT) direction. Docker's own chains are not counted. A cloud provider's security group or network firewall (Hetzner Cloud Firewall, AWS Security Group etc.) is not visible from inside the server; if you filter traffic there, the card may say "Incoming traffic is not filtered". That is why the **Firewall off** rule is off by default; turn it on only for servers that use a firewall on the server itself. On Windows the decision follows the network profile the server is connected to; the local setting is read rather than settings that come from group policy.

### Security rules {#security-rules}

The rules are in the **Security** group of the server's **Alert rules** section; each can be turned on or off and its threshold changed. Incidents go to the server's notification channels and close on their own when resolved.

| Rule | Default | Opens when |
|---|---|---|
| Pending security update | on, 7 days | The oldest pending security package has not been installed for longer than the threshold. |
| Pending reboot | off, 3 days | The server has been waiting for a reboot this many days. |
| Failed logins | off, 200 in 60 min | Failed SSH (4625 on Windows) attempts exceed the threshold; the incident names the address with the most attempts. |
| Antivirus signature age | on, 3 days | Only on servers with Defender. |
| Antivirus off | on | Real-time protection or Defender is off. |
| Firewall off | off | See [provider firewall](#security-provider). |
| Failed Windows update | on | A failed update install in the last 30 days. |

The server's **Events** tab also records: new security updates, updates being installed, reboot required / no longer required, firewall or antivirus state changes and, on Windows, every locked-out account (4740).

For extra checks such as RAID state, disk health or your own application metrics, see [plugins](/en/docs/plugins/).

## Updating {#update}

Agents installed with Bekci 1.4.0 or later **update themselves**: when you upgrade Bekci, server agents and check locations switch to the same version within seconds. An agent installs the program from the panel only if the **project signature** verifies. The signature's public key is built into the agent, and the private key is only used by the official release build. So even if the server running your panel is compromised, no unsigned or modified program lands on your servers, and agents can't be downgraded.

How it works:

- When an agent sees the panel's version, it downloads the signed program. It verifies the checksum and the signature, replaces the running program and restarts. Docker, systemd or the Windows service manager starts it again with the new program.
- If the new version can't reach the panel within three attempts, the agent goes back to the previous program and tells the panel.
- The status shows on the server page in the **Agent version** row and in the **Version** column of the check locations list: **Up to date**, **Update available**, **Updating…**, **Update failed** or **Old agent**.

Settings:

- **Settings → General → Update agents automatically**: the global setting, on by default.
- Per agent: **Automatic updates** in the server's **Settings** dialog or the check location's **Edit** dialog. The choices are the global setting, on or off.
- While it's off, **Update now** updates an agent once. **Update all** on the Servers page and in the check locations list updates every agent that can be updated.
- To turn updates off on the agent itself, add `AUTO_UPDATE=0` to the agent's settings file (`/etc/uptime-agent.env`, `/etc/uptime-probe.env` or `agent.env`) and restart the agent.

> [!NOTE]
> Only official release images (such as `kadirsungurlu/bekci:1.5.0`) contain signed agents. A panel built from source or from a commit doesn't offer updates to agents, and the agent row says **Unsigned build** or **Unversioned build**. Agents that run from the app image with `PROBE_IMAGE` can't update themselves either (**Manual updates**); update the image for those.

### Updating old agents once {#old-agents}

Agents installed before 1.4.0 can't update themselves. They show as **Old agent** in the list. Reinstall them by hand once, and later versions arrive on their own:

1. Get the **current** install command from the panel. Since the token is only shown once, this step regenerates it and the old token stops working immediately:
   - Server agent: on the server's page, **Install command** → **Regenerate token and show command**.
   - Check location: in the **Settings → Check locations** list, **Regenerate token** in the row's menu.
2. For Docker installs, remove the old one first:

   ```bash
   docker rm -f uptime-agent; docker volume rm uptime-agent-bin     # server agent
   docker rm -f uptime-probe; docker volume rm uptime-probe-bin     # check location
   ```

3. Run the new command. For systemd and Windows installs there's nothing to remove; the command replaces the program and the service.

## Removing {#remove}

First delete the server or check location in the panel (its token stops working). Then, on the server where the agent runs:

:::tabs label="Install to remove"
@tab Docker — server agent
```bash
docker rm -f uptime-agent
docker volume rm uptime-agent-bin
rm -f /etc/uptime-agent.env
```
@tab Docker — check location
```bash
docker rm -f uptime-probe
docker volume rm uptime-probe-bin
rm -f /etc/uptime-probe.env
```
@tab Linux (systemd)
```bash
systemctl disable --now uptime-agent
rm -f /etc/systemd/system/uptime-agent.service /usr/local/bin/uptime /etc/uptime-agent.env
systemctl daemon-reload
```
@tab Windows
In a PowerShell opened as administrator:

```powershell
& "$env:ProgramFiles\Uptime\uptime.exe" service uninstall
Remove-Item -Recurse -Force "$env:ProgramFiles\Uptime"
```

The first line stops and deletes the service and removes the settings file (token) and the Event Log source; the second line deletes the program and its logs.
:::

## IP lock {#ip-lock}

For new agents **Lock to IP** is on by default: the IP address of the agent's first connection is recorded (the full address for IPv4, the /64 block for IPv6), and requests from any other address are refused afterwards. Even if the token is stolen, it can't be used from another machine.

If the server's IP address changes (e.g. you moved the server), reset the lock; the next connection records the new address:

- **Server agent:** on the server's page, **Settings** → **Reset lock**.
- **Check location:** in the **Settings → Check locations** list, **Edit** in the row's menu → **Reset lock**.

If you entered an [OOB IP](#oob) for a check location, requests from that address are accepted too; the lock doesn't change.

You can turn the lock off entirely in the same place (the **Lock to IP** switch). If you suspect the token leaked, regenerate it and run the install command again (the [update](#update) steps).

## Troubleshooting {#troubleshooting}

Logs: on Docker `docker logs uptime-agent` (for a check location `uptime-probe`), on systemd `journalctl -u uptime-agent`, on Windows `C:\Program Files\Uptime\agent.log`. The agent's log messages are in Turkish; the table gives their meaning.

| What you see in the log or the panel | Cause and fix |
|---|---|
| `ana sunucu isteği reddetti: ajan devre dışı veya başka bir IP'ye kilitli` (status 403) — “the main server refused: the agent is disabled or locked to another IP” | The server's IP changed or the agent is disabled in the panel. [Reset the IP lock](#ip-lock) or enable the agent again. |
| `ana sunucu token'ı reddetti` (status 401) — “the main server rejected the token” | The token is invalid (the server was deleted or the token regenerated). Get a new command from the panel and run it. |
| `Program özeti uyuşmuyor: kurulum komutunu panelden yenileyin` — “program checksum mismatch: get a fresh install command from the panel” | The command is from an older version; Bekci has been updated. Get the current command from the panel; on Docker remove the container and the volume first ([updating](#update)). |
| “The agent can’t read host metrics” in the panel | The agent runs in Docker without the server's `/proc` and `/sys` mounts. Use the command from the panel exactly as given, in full. |
| `PROBE_SERVER https olmalı; şifrelenmemiş http için PROBE_ALLOW_INSECURE=1 gerekir` — “PROBE_SERVER must be https; unencrypted http needs PROBE_ALLOW_INSECURE=1” | The panel is at an `http://` address. Put the panel behind HTTPS or add `PROBE_ALLOW_INSECURE=1` to the settings file. |
| `ana sunucuya ulaşılamıyor, tekrar denenecek` — “can't reach the main server, will retry” | The agent can't reach the panel's address. Check `BASE_URL`, DNS and outgoing connections from the agent's server (e.g. `curl -sI https://bekci.example.com/healthz`). |
| “Docker wasn’t found or the agent can’t access the Docker socket” in the panel | Container data isn't collected; that's normal if there's no Docker. If there is, reinstall the agent with **Also monitor Docker containers** ticked or give it a read-only proxy (see [Docker socket](#docker-socket)). |
| “Check location unreachable” in an incident or notification | No results arrive from that location (agent stopped, network down). The location is left out of the outage rule; a location whose last result was “down” keeps counting as down until that result goes stale (an agent restart doesn't close and reopen the incident). Check the agent and its access to the panel. |
| “… server unreachable” notification, “Server unreachable” in the incident list | No data from the server agent for 3 minutes (offline alert). Check that the agent container/service is running and can reach the panel; once data arrives, a “… sending data again” notification is sent and the incident closes. |
