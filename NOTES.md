# Project notes (state as of 2026-11-15)

Running notes for whoever picks this up next, including Claude after a context
reset. Design is in [PLAN.md](PLAN.md), setup in [INSTALL.md](INSTALL.md) and
usage in [README.md](README.md).

## Current state and next steps (2026-11-15)

- **Hub v0.1.31** on n8n (primary) + **standby hub on Vm-finance** (VM 111), tunnel `csa-hub`
  with connectors on both; failover tested twice 2026-11-14. Agents v0.1.30 (HA add-on 0.1.30-2),
  all with LAN fallback URLs. Telegram: approval buttons, hands-off control bar (/start), alerts.
  `inspect` = read-only, no-approval checks. Details: "Hub improvements" below, docs/standby-hub.md.
- **Proxmox** updated 2026-11-15 (pve-manager 9.2.27), still on pinned kernel 6.8.12-43, no
  restart needed. Per-VM firewalls enforced except HA 103 (observe) and the desktops.
- **Voice keyboard**: per-person personalisation server side LIVE 2026-11-16 (vk/personal, stt_model
  in vk/me, transcription model fallback via models-merge; docs/voice-learning.md). Server healthy; 11 app findings handed to the app chat
  (docs/keyboard-review-2026-11-15.md); 2.6 of 120 training minutes collected.
- **Open / next:**
  1. App chat: apply docs/keyboard-review-2026-11-15.md, then re-check server logs (chunks per
     dictation should drop to 1-2, no repeated text).
  2. Phone live check: turn on Wireless debugging, give IP:port (jessy-desktop already paired).
  3. Refresh the csa-hub tunnel token (pasted in chat 2026-11-14); swap /etc/cloudflared/hub.env
     on n8n + Vm-finance.
  4. SAN: DONE 2026-11-25 - disk 8 replaced, new drive is the spare (see "SAN 2026-11-25" below).
     Open: the new drive has stock Seagate firmware (SN03), the SAN flags it "not supported /
     unauthorized drive" -> swap for a Dell/EqualLogic one (FX0XN or 47F61, firmware PD0A).
  5. HA firewall: review observe log, then enforce; desktops' firewalls.
  6. Voice tunnel token rotation (pasted in chat), HA Cloudflared add-on unused (remove?),
     Sonoff/Shelly firmware check, 3 climate entities unavailable 48 h+, repo history has family
     names (rewrite or make private).
  7. `pve-firewall status` "pending changes": cleared by the 2026-11-20 Proxmox update.
  8. SSH Sync remote access (user plans Monday 2026-11-23; reminder scheduled): user adds a route on
     Vm-finance's EXISTING Cloudflare tunnel (e.g. sshsync.stoneyshome.com -> http://localhost:8090);
     then: UDM split-DNS + Traefik router for that name (like voice), trust the tunnel hop in
     SSHSYNC_TRUSTED_PROXIES, test from outside, switch the app to the public address.
  9. App store with auto-updates (Monday 2026-11-23, reminder scheduled): decided 2026-11-21 to use
     GitHub Actions + Releases + Obtainium (builder repo app-builder, signing secrets in a protected
     environment, pre-releases promoted by the user). Plan: docs/app-store-plan.md section A.
     Self-hosted Forgejo kept there as a later option.

## Earlier state (2026-11-11 night, after the network overhaul) - history

**2026-11-11 04:30: backups after the moves all OK (22:15 file server, 23:00
off-site 125G in 121 min). Firewall review round 1 done; round 2 after the
NEW-only counters have run for several hours.**

- **Network overhaul: all moves DONE 2026-11-11** (details and rollback info:
  docs/network-overhaul.md, status lines at the top of "Final runbook").
  - Servers VLAN 10 (10.10.10.0/23): hardware in 10.10.10.x (Proxmox host
    10.10.10.15, iDRAC 10.10.10.10), VMs at 10.10.11.<VMID> (n8n .102, HA
    .103, Solar .100, Recipes .107, Finance .111, fileserver .112, Autopilot
    .110 - stopped). DMZ: CPU-Share 10.10.20.104. Storage VLAN 40: SAN
    10.10.40.10/.11, Proxmox 10.10.40.100. Cameras 10.10.4.10/.11, Lutron
    10.10.3.11. Main keeps the desktops (101 .185, 106 .254), TVs, phones.
  - DNS `<name>.localdomain` for every server; `proxmox` and `idrac` records
    do NOT resolve (fix). Proxmox UI: https://10.10.10.15:8006.
  - Proxmox login allow-list ON (8006/22/8007/consoles only from Main + VPN).
- **Left to do (recap tomorrow), in order:**
  1. Firewall review round 2 (round 1 done 2026-11-11 04:30, see
     docs/network-overhaul.md): OBSERVE rules now count NEW connections
     only; re-read their counters vs /root/net-overhaul/observe-baseline-*.tsv
     on n8n, allow what is needed, then switch them to BLOCK (NEW-only! a
     plain block would also drop replies and cut HA off from IoT). Remove
     old IPs from the OBJ groups.
  2. **Per-VM firewalls - in progress** (Proxmox VM firewall, one
     allow-list per VM). Enforced 2026-11-11: Fiance 111, Recipes 107,
     Solar-Calc 100, n8n 102, Fileshare 112. HA 103 in OBSERVE since
     2026-11-11 afternoon (NIC firewall=1, nothing blocked): review the log
     after a night, then block. Left after that: the desktops. See To do.
     (SAN set up 2026-11-08 ~13:00-13:40. Its clock was ~9 months behind -
     SAN log entries before 2026-11-11 17:00 show Feb 2026 dates; set to
     the correct time + America/New_York 2026-11-11. No NTP: the Storage
     VLAN is VLAN-only with no gateway, so the SAN's "Def-Gateway
     10.10.1.1" is meaningless and was left. Option: NTP from Proxmox
     (chrony on 10.10.40.100). Clock will drift; check it in the weekly.)
  3. iDRAC IP Blocking (user will do it: Network > Advanced, 10.10.1.0/24).
  4. Fix the `proxmox`/`idrac` DNS records; Collabora (broken before the
     move); change the Solar `solar_ro` DB password; SAN: PSU 1 failed (user
     may leave it out to save power when racked); tidy the 16 migrated
     legacy UDM policies.
     SAN 2026-11-11: user inserted the second control module (slot 0 =
     secondary/standby, same FW V7.0.4, cache battery "low voltage" while
     charging - recheck) and cabled it to switch port 26 -> set native
     Storage VLAN 40 (port 31 = active controller eth3). Disk in slot 8
     (old "foreign" label from another array): user OK'd, label cleared
     2026-11-11 17:00 -> now a hot SPARE (2 spares: slots 8 + 15; RAID 6
     set unchanged at 14 disks, 10.47 TB). UPDATE 2026-11-13: the array DID grow on its own
     (11-11 17:00, 14 -> 15 disks RAID 6, using slot 15 + disk 8). 11-12
     18:03 the SAN predicted disk 8 would fail, copied it to slot 15
     (done 20:55) and marked DISK 8 FAILED; expansion finished 11-13 04:32,
     then parity verify. Now: 15 disks RAID 6, 11.34 TB, 0 SPARES (SAN
     warns "More spare drives are expected"), data fine, no I/O errors.
     To do (user): pull disk 8 (bad drive; it also flapped on 11-08) and
     insert a replacement 1 TB SATA -> becomes the spare.
  5. Off-site: delete the old per-VM Drive folders; `--fast-list`.
  6. **Internal HTTPS - DONE 2026-11-11** (docs/internal-https.md):
     proxmox (no port needed), unifi, pbs, ha, idrac .lan.stoneyshome.com
     all work with trusted certs. Open: roll the Cloudflare
     token (first ~30 chars were printed once); move the public n8n
     router to the cfdns resolver; remove the HA SSH add-on's password;
     UDM encrypted DNS upstream + rule "DNS only via the UDM" (with the
     firewall round 2). Original plan text:
     Needs from the user: a Cloudflare API token (Edit zone DNS,
     stoneyshome.com only) in a root-only file on n8n. Use two kinds of
     names: machine names `<host>.lan.stoneyshome.com` -> the server's own
     IP (SSH/PuTTY, SMB) and web names -> the Traefik proxy on n8n. (The user
     tried SSH to n8n.stoneyshome.com - that is the public Cloudflare name,
     web only.)
- **WAN drops (found 2026-11-11):** every internet drop since Oct 17 starts
  with SMART_POWER_MODEM_RESTARTED: the USP-Plug (modem outlet, "auto power
  cycle" ON) restarts the modem. The plug is Wi-Fi meshed (was Porch LR,
  now Basement AP -59 dBm). User: keep auto restart, lock the plug's uplink
  to the Basement AP (to do once the UDM Network app is back after the
  2026-11-11 UDM update). Switch also auto power-cycles stuck PoE devices
  (Upstairs AP port 5 today, U7 port 48 before).
- **Wi-Fi review + tuning 2026-11-11** (backups of the old settings in
  /root/net-overhaul/review/*.before-wifi-tuning.json on n8n):
  - Fixed channels: 2.4 GHz Upstairs 1 / Basement 11 / Porch LR 6 /
    Garage LR 11 / U7 Ultra 6; 5 GHz Basement 100 (40 MHz), Porch LR 116,
    Garage LR 132, U7 Ultra 36 (80 MHz), Upstairs AUTO (fixed DFS 52 made it
    drop its config and need re-adopting; it recovered by itself).
    2.4 GHz power medium on Upstairs + Basement. Old: all auto, two APs on
    5 GHz 149 next to 189 neighbour networks, Upstairs+Basement both on 1.
  - SSID Obi-Wan: min rate 6 Mb/s (2.4) / 12 Mb/s (5), BSS transition on,
    WPA2/WPA3 transition, PMF optional. IoT + Guest unchanged.
  - IoT devices took 5-20 min to rejoin after the channel change (HA
    unavailable 698 -> 757 -> recovering). Re-check; power-cycle laggards.
  - Wi-Fi follow-up: 9 devices not back after the tuning: the 2 TVs, 2
    tablets, laptop, watch (Obi-Wan - suspect the WPA2/WPA3 transition) and
    Porch Kasa bulbs/plug/pool lights (suspect Porch LR 2.4 GHz ch 6).
    User 2026-11-11: NO revert - the TVs were simply off and the laptop is
    connected; watch the others (tablets, watch, porch Kasa) and revert only
    if they stay off. HA SSH password login DISABLED
    2026-11-11 (key only).
  - Physical faults (user): switch port 48 (U7 Ultra) and port 42 (Garage
    LR) link at 100 Mb/s - cable/jack; port 48 had ~2000 rx errors.
  - Also found: nightly UDM speed test fails ("Error"); the guest network
    is open with a click-through portal (no password) - user wants a better
    guest portal (decide: password or voucher).
- **Backups:** old 23:30 vzdump job DISABLED 2026-11-11. Nightly: 21:30 PBS
  (all 9 VMs; 2026-11-11 run OK), 22:15 file server files, 23:00 off-site
  sync to Google Drive (first full copy done 2026-11-10).
- **Game server for Anthony (planned, not started):** Pelican panel + Wings +
  the free "Modpack Manager" plugin (CurseForge/Modrinth one-click modpacks;
  needs a CurseForge API key; panel installed natively), on a new VM
  "game-server" (~6 cores, 16 GB, 100 GB) in the DMZ. Fallback: Pterodactyl.
  Waiting for the user's go. Minecraft on VM 101 stopped/disabled; UDM
  forward "Minecraft" WAN 25565 -> 10.10.1.185 still enabled;
  home.stoneyshome.com -> WAN 172.100.91.63 (dynamic, no updater).
- **Hub:** (2026-11-11: v0.1.29; superseded, see "Current state" above). Open hub ideas: persist
  approvals across restarts; home portal + SSO (To do section).
- **Thermostat Pi:** IoT 10.10.3.10, reaches HA via homeassistant.localdomain.
- **Bookmarks (user's wish 2026-11-11):** the user sends a Chrome
  bookmarks export (.html) when addresses change; only UPDATE the server
  addresses in it (no reorganizing), and hand back an importable file.
  **New server addresses always go into the "Servers" folder.** Bar layout
  (2026-11-11): Lincoln Financial, Special Fund Account, then the
  "Servers" folder; everything else is under Other bookmarks. The
  "Servers" folder holds: Proxmox, Backups (PBS), UniFi,
  iDRAC, Home Assistant (all https://<name>.lan.stoneyshome.com), n8n,
  Server Agent Hub, Nextcloud, AI Recipes, Finance, Solar, Space (public
  https://<name>.stoneyshome.com names). iDRAC moved to
  https://idrac.lan.stoneyshome.com on 2026-11-11.
- User preferences: approve via the hub (remembered device); hands-off mode
  is used at times (then ask in chat before risky steps); reboots/updates
  only when the user says; keep notes updated; recommendations rather than
  option lists.

## Hub improvements (v0.1.30, deployed 2026-11-14)
All servers on agent v0.1.30 (HA add-on 0.1.30-2; its Dockerfile pins CSA_VERSION, bump it
with the add-on version or the Supervisor reuses the cached download).
- `inspect` tool: read-only scripts as nobody (+adm, systemd-journal), no network, no approval.
  Not available in the HA add-on container.
- Shell deny/ask_always rules match whole command words; script text off the command line.
- Calls survive a dropped connection (agent re-sends the result; hub waits 3 min). Not across an
  agent restart (results are kept in memory only).
- list_servers shows a health line per server.
- **Standby hub on Vm-finance (VM 111, 10.10.11.111)**: csa-hub v0.1.30, `/etc/csa-hub/hub.yaml`
  (copy of n8n's + `replica: role standby, peer http://10.10.11.102:7420`), unit
  `csa-hub.service`. Primary n8n: `listen_also 10.10.11.102:7420`, `replica: role primary,
  trusted_proxies [10.10.11.111]`. Shared secret `/etc/csa-hub/replica.secret` on both (root/csa-hub
  only). Backups: n8n `/etc/csa-hub/hub.yaml.bak-*`. Firewall: Proxmox 102.fw + 111.fw allow 7420
  from +servers; Vm-finance ufw allows 7420 from 10.10.10.0/23. hub.yaml was moved encrypted
  (one-time RSA key on the standby, only ciphertext passed through the hub).
- Every agent has `fallback_hub_urls: [http://10.10.11.102:7420, http://10.10.11.111:7420]`
  (backup `/etc/csa/agent.yaml.bak-fallback`). thermostat-pi is on the IoT VLAN: its fallbacks are
  blocked (it only uses the public URL).
- **Tunnel `csa-hub`** (id 1d06d3b0-828d-4978-88d8-d04fdac7cb3d, created 2026-11-14) carries only
  agents.stoneyshome.com -> http://localhost:7420; DNS CNAME agents -> <id>.cfargotunnel.com.
  Connectors: `cloudflared-hub.service` on n8n AND Vm-finance (token in /etc/cloudflared/hub.env,
  root-only), bound to csa-hub (BindsTo: stops/starts with the hub, so Cloudflare never routes to a
  stopped hub). n8n_tunnel now only has n8n.stoneyshome.com. The token was pasted in chat: refresh
  it in Cloudflare and replace hub.env on both when convenient.
- **Failover test 2026-11-14 23:00 passed**: primary stopped 23:00:36, standby served 23:02:26,
  8 agents reconnected over the LAN 23:02:48, primary back 23:03:46, merged + handed back 23:03:47.
  **Test 2 (23:35, after binding the connectors to their hubs) passed cleanly**: hub+connector
  stopped 23:35:50 (connector takes ~30 s to drain), standby serving 23:37:26 with all 12 agents
  (desktops/Pi came in via the tunnel), primary + connector back 23:38:13, merged 23:38:16.
  Expected blips: ~90 s of 502 before takeover; the first MCP call after a switch fails once (the
  session lived on the other hub); pending approvals don't survive a switch (ask again).
  Desktops and thermostat-pi can't reach the LAN fallbacks (not in +servers); they use only the
  public URL. Lesson: moving the route left agents.stoneyshome.com without a DNS record for a few
  minutes and the UDM cached the NXDOMAIN for up to 30 min (SOA minimum 1800) - next time create
  the new route only after deleting the old one (or check the CNAME right away).
- **Telegram approvals + alerts ON (2026-11-14 23:42)**, bot "Stoneys servers"
  (@Stoney_servers_bot), chat 6897458189. Token copied from the n8n credential (id
  dBIuMpWGXYcBrEnX, `n8n export:credentials --decrypted --output` inside the container, never
  printed) to `/etc/csa-hub/telegram.token` on n8n AND Vm-finance (csa-hub, 600; moved encrypted).
  hub.yaml on both: `notify.telegram {bot_token_file, chat_id, buttons: true}` and `alerts {enabled,
  offline_after_min 5, disk_pct 90, ignore_servers [Ubuntu-Anthony, jessy-desktop]}`; backups
  hub.yaml.bak-telegram*. Buttons: Approve / Deny / Always on <server> for ordinary actions;
  ask-always (Proxmox reboots etc.) and rule requests get an Open link only (code needed). The hub
  long-polls getUpdates, so the bot must have NO webhook: never activate an n8n Telegram Trigger on
  this bot (it would set one and break the buttons; use a separate bot for that). The n8n
  server-notify workflow only sends, which is fine. Verified with one silent test message.
- **v0.1.31 (2026-11-15)**: Telegram hands-off control bar (send the bot /start: 1h/4h/8h,
  one-use "Include Proxmox" box, Status, Stop; follows the dashboard and the expiry), hub
  instructions tell Claude to use `inspect` first, Telegram listener/presses logged. Hubs on n8n and
  Vm-finance updated; the standby's hub binary is updated by hand (download release, check
  checksums.txt, install /usr/local/bin/csa-hub, restart): `update_server` only updates its agent.
  Other agents stay on v0.1.30 (no agent change).
- Hands-off mode unchanged.

## Voice keyboard check 2026-11-15
Server healthy, no errors in 24 h, cleanup 1-2 s; 29 dictations, 2.6 of 120 training minutes.
App review (11 findings, top: chunk prompt echo = "previous text appended" bug, 3 s chunks too
small for the CPU server) -> prompt for the app chat in docs/keyboard-review-2026-11-15.md.
Server fixes deployed: WAV-measured clip length + QR user_id (docs/voice-dictation.md "Health check").
Phone not checked live: Wireless debugging was off (turn it on and give the IP:port; jessy-desktop
is already paired, adb at /usr/bin/adb on jessy-desktop).

## Solar DB relay on n8n (port 5433) - reviewed + tightened 2026-11-15
- `solar-pg-lan5433` (alpine/socat, `docker run`, not in compose) forwards to `solar-postgres`
  (127.0.0.1:5432 only) and accepts only Solar-Calc 10.10.11.100. Used by the Solar-Calc app:
  /home/stonec/.solar-calc/config/database.json on Solar-Calc = postgres://solar_ro@n8n.localdomain:5433/solar
  (read-only role). Needed - not a leftover.
- Exposure: LAN only, effectively Solar-Calc only (Proxmox 102.fw policy DROP + allow 5433 from
  10.10.11.100; socat range; no UDM port forward). n8n's own ufw is off and DOCKER-USER empty.
- 2026-11-15 17:43: recreated bound to 10.10.11.102:5433 only (was 0.0.0.0 + [::]). Old config saved
  in /root/solar-pg-lan5433.inspect-202611151743.json. Recreate command:
  `docker run -d --name solar-pg-lan5433 --restart unless-stopped --network n8n-compose_default
  -p 10.10.11.102:5433:5432 alpine/socat "tcp-listen:5432,fork,reuseaddr,range=10.10.11.100/32"
  tcp-connect:solar-postgres:5432`. Verified: Solar app /api/bills ready=true.
- net-check: the relay line now checks container + LAN listener (the old TCP probe of
  127.0.0.1:5433 could never mean anything; it caused the daily "refusing 172.18.0.1" socat lines).
  Backup /usr/local/bin/net-check.bak-*.
- Note: solar-postgres pg_hba allows scram logins from any address; fine while only n8n's network
  and the relay can reach it.

## SSH Sync server (synced-ssh-client) on Vm-finance (installed 2026-11-21)
- Repo cstone1983/synced-ssh-client, cloned to /opt/sshsync (commit df8e83d); runs from
  /opt/sshsync/server with docker compose (container server-server-1, volume server_sshsync-data,
  DB /data/sshsync.db - ciphertext only). Local settings in server/docker-compose.override.yml
  (not in the repo): published on 10.10.11.111:8090 + 127.0.0.1:8090, SSHSYNC_TRUSTED_PROXIES
  10.10.11.102. Upgrade: backup, `git pull`, `docker compose up -d --build` (README).
- URL for the apps: https://sshsync.lan.stoneyshome.com (Traefik on n8n, lan.yml router/service
  `sshsync`, wildcard cert; UDM record -> 10.10.11.102). LAN only for now (remote: WireGuard or a
  public TLS route later; sync-through-jump-host not built in the app yet).
- Firewall: Proxmox 111.fw allows 8090 only from 10.10.11.102. (ufw on Vm-finance does not apply
  to Docker-published ports - the Proxmox VM firewall is the gate.)
- Backup: /usr/local/sbin/sshsync-backup (scripts/sshsync-backup) nightly 21:15 via
  /etc/cron.d/sshsync-backup -> /opt/sshsync-backups/sshsync-DATE.db (14 days, integrity-checked),
  log /var/log/sshsync-backup.log; PBS 21:30 picks it up with the VM.
- Enrollment codes: `cd /opt/sshsync/server && docker compose exec server sshsync enroll-code`
  (single use, 10 min). Sent to the user via Telegram from Vm-finance, never in chat.

## Blog VM 114 (isolated, built 2026-11-22)

- VM 114 "blog": Ubuntu 26.04.1 LTS minimal, 4 vCPU host, 8 GB (balloon 0), 80 GB on
  `VM` pool made thin (`zfs set refreservation=none VM/vm-114-disk-0`), onboot, tags
  blog;isolated. Hub agent "blog" (tags blog,isolated) connects out via the public hub URL.
  In the nightly PBS job (21:30). User `admin`, password locked, SSH key-only (hub key
  claude-hub@n8n), unreachable from the lab anyway.
- Network: UDM network "Blog" VLAN 30, 10.10.30.0/24, DHCP .200-.249, reservation
  10.10.30.114 (MAC bc:24:11:20:a7:a8). Own zone "Blog": default blocks to/from every
  internal zone; Blog->External allowed; custom rules 10000 allow Blog->Gateway tcp_udp
  53,67,123 and 10001 block Blog->Gateway rest (the zone default allowed the router UI).
  mDNS on the network could not be switched off via the API (ignored) - user can turn it
  off in the UI.
- Proxmox 114.fw: in DROP except SSH from Main 10.10.1.0/24; out DNS/DHCP/NTP to 10.10.30.1, then drop all private ranges.
- SSH from Main (2026-11-23): UDM rule "Main SSH to Blog" (Internal 10.10.1.0/24 -> 10.10.30.114 tcp 22,
  allow_respond; IP rules need matching_target_type SPECIFIC) + the 114.fw IN rule. Tested: Main OK, Servers
  blocked, blog -> Main blocked. Cloudflare tunnel (cloudflared service) running on the VM; its token was pasted
  in chat 2026-11-23 - refresh it.
- Isolation test 2026-11-22 from the VM: internet + hub OK; router 10.10.30.1/10.10.1.1
  UI+SSH, n8n, HA, Proxmox UI, Pi-hole, fileserver, desktop, DMZ, Thermostat Pi blocked.
- Installed unattended: autoinstall seed (CIDATA) + installer kernel via `qm set --args
  -kernel ... -append 'autoinstall ---'` (skips the confirm prompt), `shutdown: poweroff`
  in the seed so it doesn't loop; args/CDs removed after. The hub's deny rule blocks the
  word "poweroff" in run_shell, so the seed was written with write_file.
- Next: blog software + Cloudflare tunnel (token from the user via Telegram/file); the
  blog chat takes over. ISOs on Proxmox now: Ubuntu 26.04.1 and 24.04.5 server (verified).

## App-store VM 115 (built 2026-11-23)

- VM 115 "app-store": Ubuntu 26.04.1 LTS minimal, 8 vCPU host, 16 GB (balloon 0), 200 GB on
  `VM` pool, thin (refreservation=none), onboot, tags app-store;builder. Servers VLAN 10,
  10.10.11.115 reserved (MAC bc:24:11:1f:2a:42), DNS app-store.lan.stoneyshome.com.
  For Android builds (voice-keyboard native code) and the app hosting manager.
- Hub agent "app-store" (tags app-store,builder), fallback_hub_urls n8n + Vm-finance :7420.
  Docker 29 + Compose + Buildx (Ubuntu packages); admin in docker group. User `admin`,
  password locked, SSH key-only (hub key). Nightly PBS backup 21:30.
- 115.fw: in DROP except SSH + Forgejo web tcp 3000 (added 2026-11-23, backup
  /root/115.fw.bak-20261123172356) from +trusted (Main + VPN), and ping; out open.
  Forgejo 17 (rootless) + forgejo-runner run in Docker on 10.10.11.115:3000. Tested: SSH
  from Main OK, other ports closed, SSH from Servers (n8n) blocked.
- Same autoinstall recipe as the blog VM. Lesson: an agent restart drops running jobs -
  don't schedule one while a job is about to start.

## AdGuard VM 116 (built 2026-11-24, AdGuard not configured yet)

- VM 116 "adguard": Ubuntu 26.04.1 minimal, 2 vCPU host, 2 GB (balloon 0), 20 GB thin, onboot
  with startup order=1 (DNS first). Servers VLAN, 10.10.11.116 reserved (MAC bc:24:11:60:f5:bb),
  DNS adguard.lan.stoneyshome.com. Hub agent "adguard" (tags adguard,dns) + fallback hub URLs.
  Nightly PBS backup. Plan: docs/adguard-plan.md (two kids' profiles, strict/standard).
- 116.fw: SSH, DNS 53 tcp/udp and web 80 from +trusted; web 80 from n8n (Traefik); ping.
  More networks get DNS during the rollout (backup /root/116.fw.bak-20261124161840).
- AdGuard Home v1.0.0 installed 2026-11-24 (/opt/AdGuardHome, service AdGuardHome). resolved
  stub listener off; the VM itself resolves via the router (10.10.10.1). Web UI :80 login
  `stonec`, password in /root/adguard-admin.txt (root-only, generated on the VM). API used via
  curl -u from that file. Upstreams DoH Quad9 + Cloudflare, fallback router, DNSSEC on,
  optimistic cache, [/lan.stoneyshome.com/localdomain/] -> 10.10.10.1, PTR -> router, query log
  90 days (user, 2026-11-24), written straight to disk (querylog size_memory: 1, changed by another chat 2026-11-24;
  data/querylog.json) so nothing is lost on a crash. Lists: AdGuard DNS filter only (194k rules). Custom rules: Minecraft/Mojang/Realms/
  Microsoft + Xbox sign-in always allowed ($important) - user wants Minecraft working.
- 2026-11-24: every named, online UDM client now has a reservation (10 added at their current
  IPs, incl. the user's Z Fold 7 named Stone-Chris-Z-Fold7); 68 offline named entries have none.
  AdGuard has 68 persistent clients named exactly like the UDM nicknames (by IP + MAC), from
  /root/udm-client-names.json (export on n8n, copy on adguard). The gaming laptop client is
  Stone-Anthony-Lenovo-Laptop; its gaming $client rules point at that name.
- Tested from Main 2026-11-24: lookups OK, doubleclick blocked, .lan names OK, DNSSEC bad
  domain SERVFAIL, web UI answers.
- **Rollout 2026-11-24:** IoT DHCP DNS = AdGuard 10.10.11.116 + router 10.10.3.1 since 22:02 UTC,
  all IoT clients LOG-ONLY (filtering off; catch-all client 10.10.3.0/24), router rule "IoT to
  AdGuard DNS" + 116.fw 53 from 10.10.3.0/24. Main DHCP DNS = AdGuard + router 10.10.1.1 since
  22:16 UTC with the default minimal rules (AdGuard DNS filter only, no parental/safe search).
  2026-11-25 00:55 UTC: Guest (AdGuard + 10.10.2.1; router rule "Guest to AdGuard DNS", 116.fw 53 from
  10.10.2.0/24, AdGuard client "Guest network") and OpenVPN (AdGuard + 192.168.3.1, client "VPN
  clients"; new DNS on reconnect) switched, both minimal blocking. Servers/Cameras/DMZ/Blog stay on
  the router by design. Undo: set that network's DHCP DNS back to auto in the UDM.
- **Kids' profiles live 2026-11-25** (on Main, by reserved IP; Kids VLAN postponed): generated by
  /root/kids-profiles.py on the adguard VM (edit PROFILES, re-run; rules between ! KIDS-BEGIN/END).
  No time restrictions (user 2026-11-25: bedtimes vary) - bedtime lists empty.
  Strict profile: Facebook back-end allowed (Messenger Kids), only the FB website blocked
  (|facebook.com^, www/m/web/touch/mbasic); she uses Messenger Kids, he uses SMS/RCS (unaffected).
  Strict profile (age 10): parental + safebrowsing + safe search, YouTube -> restrict.youtube.com,
  social/chat services + dating/gambling + major US betting sites always blocked; bedtime list
  (YouTube, games, Roblox, Minecraft...) allowed 07:00-20:30 Sun-Thu / 21:30 Fri-Sat. Standard
  profile (age 14): same safety, YouTube moderate, social media + Discord always blocked (user: YouTube
  only), messengers allowed; bedtime list (YouTube, games, Roblox) allowed until 22:00 / 23:00.
  Gotcha: AdGuard ignores a repeated rule pattern, so the script writes each block once with the
  union of device IPs ($client=a|b|...). Devices: Autumn .41-.43, Anthony .208/.133/.107/.45 (UDM
  reservations). Global Minecraft $important allows exclude the kids' IPs (an allow beats a
  blocked-service bedtime), the laptop's per-client gaming allows were removed for the same reason.
  Weakness: Main hands out the router as 2nd DNS, so a kid device can bypass - Kids VLAN fixes it.
- Main + IoT are already fully open to each other (OBSERVE rules from the overhaul) - firewall
  round 2 must keep what the Airstage app needs (phone <-> heat pump adapters).
  Forcing renewals by kicking Wi-Fi clients knocked the Living Room heat pump's Airstage
  adapter offline (needs a power cycle) - don't kick heat pumps; let leases renew instead.
- https dashboard: https://dns.lan.stoneyshome.com (Traefik lan.yml router "adguard" -> http://
  10.10.11.116, UDM record dns.lan -> 10.10.11.102); adguard.lan stays the machine name.
- Users: admin (hub key), stonec (user key + password). **User preference: SSH password logins
  ON** (keys still work); drop-in /etc/ssh/sshd_config.d/01-password-auth.conf, root key-only.
  stonec got a throwaway password, expired (must change at first login).

## Secrets and where they live (never in chat or in this repo)

- **Cloudflare API token "lan certificates"** (created 2026-11-11 by the
  user; permission: DNS Edit on zone stoneyshome.com only; no expiration;
  no IP filter). Stored root-only (0600) as **`/root/cf-dns-token`** on
  **Proxmox** and on **n8n**. Used for Let's Encrypt DNS-01 certificates
  (`*.lan.stoneyshome.com`: Traefik on n8n, Proxmox ACME). Reuse it for any
  other service that needs a certificate or Cloudflare DNS changes: copy the
  file as root (e.g. `install -m 600`), never print it. Revoke/rotate in
  Cloudflare -> My Profile -> API Tokens, then rewrite both files (and the
  Proxmox ACME plugin, which keeps its own copy).
- **EqualLogic SAN grpadmin password**: `/root/.config/eql/pass` on Proxmox
  (used by `/usr/local/sbin/eql-cli`); the user's password manager.
- **UniFi local admin**: `/root/.config/unifi/.env` on n8n (`unifi` helper).
- **Backup alert token**: `/etc/backup-report.conf` on Proxmox.
- **Thermostat MQTT**: `/etc/thermostat.env` on the Pi.
- **Server notifications (Telegram bot "Stoneys servers")**: n8n credential
  "Stoneys servers" (id dBIuMpWGXYcBrEnX, user's chat id 6897458189);
  workflow "Server Notifications (Telegram)" (id Unagh3QcCttjPfnq): callable
  from other workflows (text, level, source) or via a keyed POST webhook.
  Webhook path + key in `/root/.config/server-notify/env` on n8n (root-only);
  helper `/usr/local/bin/server-notify <ok|info|warn|alert> <source> <text|->`
  (scripts/server-notify). Scheduled checks: docs/server-checks.md (prompts,
  pre-approved hub rules, scripts). The user creates the two tasks in the
  Claude app (tasks created by Claude can't carry connectors). Still to do:
  move other server alerts (backup reports) to this bot.

- **SSH into Home Assistant** (Terminal & SSH add-on, port 22): key
  `/root/.ssh/ha_ssh` on n8n (root-only); the add-on accepts it only
  `from="10.10.11.102"`. Use: `ssh -i /root/.ssh/ha_ssh
  root@homeassistant.lan.stoneyshome.com` (via the hub on n8n). The add-on
  ALSO still has password login with a weak password that was shown in a
  tool output on 2026-11-11 - to be removed (ask the user first).

## What exists

- **csa-hub** runs on the **n8n** VM (10.10.11.102 since 2026-11-11; was 10.10.1.86).
  - It listens on `127.0.0.1:7420`.
  - It's published through the existing Cloudflare tunnel `n8n_tunnel` as
    the route `agents.stoneyshome.com` → `http://localhost:7420`.
- **Claude connector:** `https://agents.stoneyshome.com/mcp`, named
  "Server Agent Hub".
  - Login is the admin password plus an authenticator code.
  - The user set the connector's tools to "always allow" in Claude. Any tool
    added later starts out as "ask" again.
- **Control panel:** `https://agents.stoneyshome.com/`. Logged-out visitors
  are sent to `/login`.
  - Pages: Overview, Approvals, Rules, Servers, Activity.
  - Logins last 24 hours and survive hub restarts.
  - The look follows the personal-finance-dashboard (`globals.css` on
    vm-fiance).
- **Releases:**
  - Every merge to `main` that passes CI publishes `v0.1.N`; md-only changes
    don't trigger one. The latest is **v0.1.15**.
  - Nothing updates automatically. The hub checks GitHub hourly and shows
    "UPDATE AVAILABLE".
  - Update with the `update_server` tool (after the user says so) or with
    `sudo csa-update` on the machine.
- **Repo workflow:**
  - Develop on branch `ccr-59230fbc-jw6beu`, then open a PR to `main` and
    merge it. The user has authorized merging.
  - Before new work, reset the branch to `origin/main`
    (`git checkout -B ccr-59230fbc-jw6beu origin/main`).

**App inventory (what runs where):** `/srv/homelab/INVENTORY.md` on server
`n8n`. Read it with `read_file`. It isn't kept in this public repo on purpose.

## Servers (table from 2026-11-08; versions now: agents v0.1.30, hub v0.1.31. Timezone America/New_York)

| Name | Role / notes | OS | Disk `/` |
|---|---|---|---|
| n8n | hub, tag `hub`; runs n8n + cloudflared | Ubuntu 24.04.5 | 97 GB, 43% used (extended today); an unused 500 GB `sdb` is to be removed in Proxmox |
| vm-fiance | personal-finance-dashboard + starhaul (11 containers, 2 Postgres) | **Ubuntu 26.04.1** (upgraded today) | 97 GB, 41% (extended today) |
| solar_perdiction | solar-calc (hostname `solar-calc`), 10.10.1.156, 64 GB RAM | Ubuntu 24.04.5 | 97 GB, 16% (extended today) |
| AI-recipes | | Ubuntu 24.04.5 | 97 GB, 10% (extended today) |
| cpu-share | VM 104, DMZ 10.10.20.104 (since 2026-11-11); new and empty, 24 vCPU / 64 GB; to become an **Akash compute provider** | **Ubuntu 26.04.1** | 498 GB |
| Proxmox | node `starwars`, 10.10.1.15, tag `proxmox`, careful-mode policy | Proxmox VE **8.4.21**, kernel 6.8.12-43 | see below |
| jessy-desktop | desktop, tag `Desktop` | Ubuntu 24.04.5 | 98 GB, 22% (no LVM) |
| Ubuntu-Anthony | desktop, tag `Desktop` | Ubuntu 24.04.5 | 98 GB, 28% (no LVM) |

- All VMs run on Proxmox.
- **Ubuntu 26.04.1 LTS** is available for all the 24.04 machines. Only
  vm-fiance has been upgraded.
- All servers are fully updated (including kernel and firmware) and rebooted.
  AI-recipes and solar_perdiction moved to kernel 6.8.0-149 on 2026-11-07,
  and autoremove ran on AI-recipes.

### vm-fiance upgrade record

1. A Proxmox snapshot was taken first.
2. Postgres dumps were saved in `/root/backups/`:
   `finance-20261107-1431.sql.gz` and `starhaul-20261107-1431.sql.gz`.
3. During the upgrade, "remove obsolete packages" (78) was answered **No**.
   They can be reviewed later with `apt autoremove --dry-run`.
4. The Docker and Cloudflare sources were rewritten as deb822 files
   (`/etc/apt/sources.list.d/docker.sources` with suite `resolute`, and
   `cloudflared.sources`). The old `.list` files are in
   `/root/backups/apt-sources/`.
5. Afterwards, `/` was extended to the full disk.
6. Its Proxmox snapshot can be deleted once the user is happy.

## Updates 2026-11-10

- All agents v0.1.29. OS updates: cpu-share, n8n, Proxmox (vim + PBS 4.2.10),
  Fileshare (incl. the unused PHP 8.3 packages: user chose to keep and update
  them; Apache stays on PHP 8.4), thermostat Pi. Remaining are Ubuntu phased
  updates. cpu-share logrotate fixed (duplicate cloud-init logrotate file moved
  to /root); Proxmox PBS enterprise repo disabled (nightly apt 401).

## Hub login: remembered devices (v0.1.26, 2026-11-10)

- Login/approval pages offer "Remember this device": a long-lived cookie
  (~400 days, renewed on every use, stored as a hash) that keeps the browser
  logged in and approves without a code. Ask-always requests (Proxmox reboot)
  still need a current code, on the approval page and the dashboard.
- Manage on /approvals -> "Remembered devices" (Forget). Logout forgets the
  current browser; `sudo csa-hub revoke-sessions` forgets all devices and
  ends all logins.
- Why logins "did not last 7 days": the session cookie was SameSite=Strict, so
  it was not sent when an approval link was opened from the Claude app. Now
  Lax (cross-site form posts are still refused).
- Hub updated to v0.1.26 on 2026-11-10; the agents are still v0.1.25 (no
  agent change in this release).

## Allow rules in place (hub "always allow")

- **Troubleshooting kit** (all servers):
  - `systemctl restart|start|reload|reset-failed …` and
    `systemctl daemon-reload`;
  - `docker restart|start …`, `docker compose restart …`,
    `docker system df …`, `docker image prune -f`;
  - `apt-get clean`, `journalctl --vacuum-time=14d`, `dpkg --configure -a`,
    `apt-get install -f -y`, `resolvectl flush-caches`,
    `timedatectl set-ntp true`.
- **App upgrades:**
  `apt-get upgrade -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold`
  (all servers).
- **Approved with "always" along the way:**
  - the DB backup script and one reboot command (vm-fiance);
  - `timedatectl set-timezone America/New_York`;
  - `apt-get full-upgrade …` on jessy-desktop and n8n;
  - the reboot command on jessy-desktop.

  The user may want to review or trim these on the Rules page.
- **Built into the agent, no rule needed:**
  - read-only commands;
  - `apt`/`apt-get` `update|upgrade` with any safe flags, but no package
    names, and hook, path and config options are blocked.

## Proxmox host (updated 2026-11-08)

- **Updates:** switched from the enterprise repo to the free no-subscription
  repo (old files in `/root/*.bak-20261107`), then updated 8.3.0 → 8.4.21
  and rebooted with pve-safe-reboot.
  - **Upgraded to Proxmox VE 9.2.26 (Debian trixie) on 2026-11-08**; see
    "Proxmox 9 upgrade" below.
- **Boot:** GRUB via `EFI\proxmox\shimx64.efi` (Boot0008); the fallback
  `EFI/BOOT` is now kept in sync. Secure Boot is off. A leftover "Windows
  Boot Manager" entry is second in the boot order.
- **Disks:** 8 SAS 10k drives on a PERC H730.
  - **RAID 1** (2 × 900 GB): Proxmox, plus an empty 702 GB LVM-thin `data`.
  - **RAID 5** (6 drives): the ZFS pool `VM`.
  - Drives 4 (Seagate S401HE8E) and 5 (Hitachi KPW6NXAF) each have 1 grown
    defect: watch them.
- **VMs:** 100 Solar-Calc, 101 Ubuntu-Anthony, 102 n8n, 103 haos16.0, 104
  CPU-Share, 106 Jessy, 107 Recipies, 110 Autopilot-Climate (stopped), 111
  Fiance. All are onboot except 110.
  - Memory is overcommitted: 245 GB assigned on a 188 GB host.
- **Backups (working since 2026-11-07):**
  - **Local:** storage `backups` is the 700 GB LV `pve/backups` at
    `/mnt/pve-backups` (RAID 1, separate from the VM pool). Job
    `backup-79526ae3-5f24` runs nightly at 23:30, snapshot mode, zstd, keep
    last 1, for VMs 100, 102, 103, 107, 110 and 111. The first full set was
    79 GB and took 32 min.
  - **Off-site:** `/usr/local/sbin/pve-offsite-backup` (source in
    `scripts/`) runs from `pve-offsite-backup.timer` at 23:35 and waits for
    vzdump.
    - It uploads with rclone remote `gcrypt:`, a crypt over `drive:`. The
      Google Drive scope is `drive` (full; was `drive.file` until 2026-11-09,
      which only sees files the same OAuth client created); `root_folder_id`
      is the user's folder "backup/proxmox vm"; file and folder names stay
      readable.
    - **OAuth client (2026-11-09):** `drive:` uses the user's own Google Cloud
      OAuth client (project "cstone1983", Google Auth Platform app "rclone",
      Desktop client). Before that it used rclone's shared default client,
      whose per-minute quota caused ~1,900 rateLimitExceeded/list failures on
      the first PBS sync. The client id/secret/token live only in
      `rclone.conf`; the old config is in `rclone.conf.bak-202611091704`.
      Re-auth if ever needed: `rclone authorize drive <id> <secret>
      --auth-no-open-browser` on the host, the user signs in on a PC and puts
      the failing `http://127.0.0.1:53682/?state=...` URL into a root-only file,
      which is curl'ed on the host; then `rclone config update drive ... token`.
    - **Published (2026-11-09):** the app is "In production" (External,
      unverified: the sign-in shows Google's "unverified app" warning, which is
      fine for the owner's own account), so the refresh token does not
      expire. Publishing required a home page + privacy policy on a verified
      domain: stoneyshome.com is verified in Google Search Console (TXT record
      added in Cloudflare by Search Console; do not remove it), and the pages
      are served by the n8n workflow "rclone App Pages (Google OAuth)":
      https://n8n.stoneyshome.com/webhook/rclone and /webhook/privacy (keep
      that workflow active). Re-signed after publishing at 17:18.
    - Layout: `<vmid>-<name>/daily|weekly|bimonthly`, keeping 1 each.
      Weekly refreshes on Sunday; 2-monthly on the 1st of odd months.
      Copies between slots are server-side.
    - `_host-config/` keeps the last 7 tarballs of `/etc/pve`, network and
      fstab.
    - Bandwidth limit: off at night, 1 MB/s from 04:30 to 23:00. The
      connection is 40 Mbps up, so 79 GB takes about 4.5 h.
    - Log: `/var/log/pve-offsite-backup.log`. Status (OK/FAILED):
      `/var/lib/pve-offsite-backup.status`.
    - rclone needs `RCLONE_CONFIG=/root/.config/rclone/rclone.conf` (the
      agent runs with a minimal env). Never run `rclone config update` on
      `drive`, because it triggers a browser re-auth.
    - **Keys:** the crypt passwords are only in the user's password manager
      and in `rclone.conf` on the host. If they're lost, the off-site copies
      are unrecoverable.
  - **To do:**
    - a test restore from Drive;
    - qemu-guest-agent in the Ubuntu VMs (only HA has it);
    - failure alerts (the job's mail goes through legacy sendmail and
      probably never arrives).
- **History:** the old job (VMs 101, 102, 103 to `local` at 21:00) had
  failed every night because the disk was full; the disk was cleared on
  2026-11-07.
  - Not backed up, by the user's choice: 101, 104 and 106.
- **Cleanup done:** n8n's unused 500 GB disk was deleted. About 300 GB of
  year-old snapshots are still there; delete them only if the user agrees.
- **CPU-Share firewall (Akash isolation), done 2026-11-08.** Rules in
  `/etc/pve/firewall/104.fw`, VM 104 `net0` only.
  - Outbound: internet only; LAN/private ranges (10/8 incl. VLANs, ipfilter
    ipset, IPv6, multicast) dropped. DHCP (udp 67) to the UDM must stay.
  - Inbound: Akash ports, 80/443 and the NodePort range.
  - Datacenter firewall is on; the host firewall is off
    (`/etc/pve/nodes/starwars/host.fw` `enable: 0`) so 8006/22 are unaffected.
  - Verified: cpu-share reaches 1.1.1.1 but not 10.10.1.15.
  - VM 104 CPU type is x86-64-v3. Memory trimmed: VM 100 to 8 GB, VM 102
    to 16 GB.
- **BBR** congestion control on the host (`/etc/sysctl.d/90-bbr.conf`,
  `/etc/modules-load.d/bbr.conf`); parallel per-VM uploads raised off-site
  speed from about 10 to about 34 Mbps.

## SAN 2026-11-25 (racking + drive 8 swap)
- Slot numbering is NOT left-to-right/top-to-bottom: slot 8 is row 2 from the top, far right
  (the bay with no green light). An earlier overlay photo that assumed row-major order was wrong.
- During racking (13:43-13:48) disk 8 came out and disks 1 + 9 were knocked loose and re-seated:
  RAID 6 was down 2 disks (its limit), no lost blocks. Rebuild 13:49 -> done 2026-11-26 03:10
  (48112 s). PSU "Power Cooling Module 1" had no power after racking; plugged in, both on.
- New disk 8: ST1000NM0011 with stock firmware SN03 -> spare, but SAN warns "not supported on this
  array". The original disks run Dell firmware PD0A. Cross-flashing not attempted (risky).
- Monitoring: `eql-cli "member show eql1"` (Disks/Spares/RaidStatus/RaidPercentage/LostBlocks),
  `"member select eql1 show disks"`, `"show recentevents"` (long; ~100 s). Do not grep for the word
  "shutdown" in hub scripts (deny rule).
- Space: SAN pool 11.34 TB, volume `fileshare` 5 TB thin (~0.5 TB written) -> ~6.3 TB unallocated;
  the volume can be grown online (SAN volume, iSCSI rescan, pvresize, VM disk, guest fs).

## Backups: reliability goal + off-site restore test (2026-11-29)
- User goal: every piece backed up, restore tested and working, alerts ONLY for real problems
  with the actual uploaded files.
- Trial off-site restore of VM 116 found 13 chunks of last night's backup missing on Drive while
  its index was already there: rclone sync uploads alphabetically, so an interrupted/long run
  leaves backups that look complete but are not. FIXED in `scripts/pbs-offsite-sync`: step 1
  uploads .chunks first (copy, no deletes), step 2 syncs indexes + deletions, step 3 completeness
  check (every local chunk on Drive; missing > 0 -> WARNING status + backup-report alert).
  Installed by atomic rename while a run was active (old copy /root/pbs-offsite-sync.bak-20261129).
- pbs-offsite-sync.service TimeoutStartSec 20h -> 72h (a long catch-up is not a failure).
- `scripts/pve-offsite-restore-test --run "IDs"` + `scripts/pbs-snapshot-files`: downloads only
  the given VMs' newest backups that are on Drive (snapshot files + referenced chunks, from local
  indexes), registers a temp datastore offsite-test / storage pbs-offsite-test on ZFS
  VM/offsite-restore-test, verifies, restores each VM to 9400+ID (tag offsite-restore-test,
  link_down, USB/PCI removed, <=4 GB/4 cores, thin temp storage), boots + checks, deletes,
  cleans up, reports (backup-report "offsite-restore-test"). Only 95xx tagged VMs / that dataset
  are ever deleted. VM 9103 (old haos-restore-test) is NOT part of it.
- Sizes (newest backups): fileserver 112 = 233 GB, other 13 VMs = 173 GB. Drive download ~79 Mbps
  (48 transfers). Schedule: day 1 Mon 2026-11-30 08:00 = 13 VMs; day 2 Tue 2026-12-01 08:00 = 112
  (one-time timers pve-offsite-restore-test-day1/2).
- 2026-11-29 14:19: catch-up sync finished (attempt 2/5 OK, 413G). offsite-verify: 162571 chunks +
  142 snapshot files local, MISSING on Drive 0 (2036 old extras, removed by the next sync).
- 2026-11-29 14:48 end-to-end trial VM 116 from Drive: download 2 GB/4 min (0 missing), verify OK,
  restore 42 s, booted, AdGuardHome active -> PASS, cleaned up. Fix needed first: PBS refuses a
  chunk store unless .chunks has all 65536 sub-folders, 0750, owner backup, plus .lock.
- pbs-offsite-sync now uses --fast-list (Drive listing in a few requests, not ~65k at 8/s).
- Next (proposed): monthly rotating restore test; keep alerts tied to file-level checks.
- 2026-11-30/12-01 full off-site test: all 14 backed-up VMs restored from Drive and booted
  (13 PASS, voice WARN = still starting at 2 min; wait now 6 min). 104 CPU-Share is not backed up.
- 2026-12-04 isolated app test (scripts/isolated-restore-test/): Solar-Calc 100 + n8n 102 (Solar's
  Postgres relay on 5433) restored from local PBS as 9500/9502 onto a runtime-only bridge vmbr99
  (no physical port, no host IP; host reaches it only from netns `isotest`, where netsvc.py hands
  out the usual IPs by MAC and answers DNS for n8n.localdomain, NXDOMAIN for the rest). Result
  11/11 PASS: website 200, /api/health db ok (solar_ro), newest rows = backup time (02:30Z).
  Test VMs + bridge removed afterwards. Re-run: /root/isolated-restore-test/run.sh on Proxmox.

## Backup inventory (2026-12-04)

| What | Job | Where it goes | Kept | Status 12-04 |
|---|---|---|---|---|
| All VMs except 104 | PBS 21:30 (vzdump) | local PBS -> Google Drive 23:00 (rclone crypt mirror) | 1 daily, 1 weekly, 2 monthly | OK; all restore-tested 11-30/12-01 |
| File server share | inside VM 112 backup (scsi2) | as above | as above | OK; old SAN file job retired |
| Solar DB + 23 workflows | n8n "Solar Backup" 02:30 | Drive AI Projects/Claude/Backups/Solar Prediction | 3 daily, 2 weekly, all monthly | OK; manual restore check workflow exists |
| Starhaul DB (finance VM) | starhaul-backup 03:15 UTC + n8n "Starhaul off-site backup" | local dump + Drive Backup/Starhaul (weekly restore test) | 7d/4w/6m | OK (restic part not set up, Drive copy is the off-site one) |
| SSH Sync DB | n8n VM sshsync-backup 03:15 | /var/backups/sshsync on n8n | 14 days | OK. Old finance-VM cron removed 12-04 (copy in /root there) |
| Blog (Forgejo, stats, admin, config) | blog-backup 03:00 | /var/backups/blog on blog VM | 14 daily, 8 weekly | OK, self-checking |
| Authentik DB | authentik-db-dump 21:00 | /var/backups/authentik on auth VM | 7 days | OK |
| Home Assistant | HA automatic ~05:30 | HA local; HA Cloud (latest only); Google Drive Backup add-on installed | HA settings | OK 12-03 |
| Proxmox host config | pve-host-config-backup 21:00 (self test-restore) | PBS host/proxmox-config -> Drive | PBS prune | OK from 12-04 |
| CPU-Share VM 104 | none | - | - | not needed (owner's call 12-04) |
| Thermostat Pi (SD card) | none | - | - | not needed (owner's call 12-04) |

Alerts: n8n "Backup Alerts" (webhook + 07:30 dead-man for proxmox-config, proxmox-vzdump, pbs-offsite;
fileserver-files removed 12-04). It did alert every morning 11-28..12-04 for the stopped file job. Other jobs above
report only via their own channels (Solar/Starhaul workflows: Telegram/email) or not at all.

### Proxmox host config backup (2026-12-04)
scripts/pve-host-config-backup (+ .service/.timer, 21:00). Archives in PBS group host/proxmox-config:
etc.pxar (/etc incl. /etc/pve via --include-dev), root.pxar, usr-local.pxar, system.pxar (config.db
copy + packages/disks/ZFS/LVM/network/timers facts). Each run test-restores usr-local + system from
PBS, diffs /usr/local and integrity-checks config.db; reports source proxmox-config. First run
12-04: all 16 VM configs, storage.cfg, cluster.fw, jobs.cfg, interfaces, datastore.cfg and
rclone.conf restored byte-identical.
Restore on a rebuilt host (after installing Proxmox VE + PBS and re-attaching the datastore, or
downloading it from Drive with the recovery kit):
  export PBS_REPOSITORY='<user>@pbs!<token>@127.0.0.1:main' PBS_PASSWORD=... PBS_FINGERPRINT=...
  proxmox-backup-client restore host/proxmox-config etc.pxar /root/restore/etc   (also root, usr-local, system)
  then copy back selectively: network/interfaces, pve/*.cfg, pve/firewall, pve/qemu-server/*.conf,
  proxmox-backup/, systemd units, /usr/local; system/ shows packages + disk layout to rebuild.

### Monthly restore test (from 2026-12-07)
scripts/pve-monthly-restore-test (+ .conf -> /etc, .service/.timer: first Monday 08:00).
Rotates 4 lines of VMs (102 103 116 117 / 112 / 101 106 113 114 / 100 107 110 111 115), each
tested from Google Drive via pve-offsite-restore-test; unlisted backed-up VMs are added
automatically. Then runs the sealed-network Solar app test. Reports restore-test-monthly:
Telegram on PASS (short) and on any problem; 07:30 check alerts if no OK in 37 days.
`pve-monthly-restore-test --dry-run` shows the next line. One-time day1/day2 timers disabled.

## Proxmox DNS via AdGuard (2026-11-29)
- Why: the off-site sync hit 900-2400 "lookup www.googleapis.com on 10.10.10.1: server misbehaving"
  errors on several nights (UDM DNS under load). Now `pvesh set /nodes/starwars/dns --dns1
  10.10.11.116 --dns2 10.10.10.1 --search local` (resolv.conf backup /root/resolv.conf.bak-*).
- 116.fw: DNS 53 udp/tcp allowed from 10.10.10.15 only (backup /root/116.fw.bak-*).
- AdGuard client "proxmox" (10.10.10.15 + MAC): own settings, filtering/safebrowsing/parental/
  safe search OFF, no blocked services - blocking never touches backups/updates.
- At Proxmox boot AdGuard (VM 116) isn't up yet: lookups fall back to the router (slower at first).
- Undo: `pvesh set /nodes/starwars/dns --dns1 10.10.10.1 --delete dns2`.
- Backups 2026-11-28 night: 14/14 VMs OK (117 first time), verify job 11-29 OK, recovery kit OK,
  off-site catch-up still running (last complete sync night of 11-26).

## Disaster-recovery kit on Google Drive (2026-11-28)
- `drive:Proxmox-recovery/` (plain Drive folder, next to the encrypted `_pbs-datastore`):
  `recovery-kit-latest.tar.gz.gpg` + 14 dated copies, `recovery-secret-key-PASSPHRASE-PROTECTED.asc`,
  `fingerprint.txt`, `README-restore.md` (step-by-step restore, no secrets).
- Kit = /etc/pve, /etc/proxmox-backup, network, fstab, iSCSI, systemd units, /usr/local/sbin+bin,
  /root/.config (rclone.conf with the crypt passwords, eql, ...), /root/.ssh, + system-info
  (versions, packages, disks, guests, timers). Encrypted (GPG) to the user's recovery key.
- Recovery key: created on a one-time LAN page (2026-11-28, on auth:8765, removed); its secret key
  is protected by the user's passphrase (never stored on any server, Claude never saw it).
  Proxmox holds only the public key: /root/.config/recovery-kit/ (keyring gnupg/, fingerprint).
- `scripts/pve-recovery-kit` + .service/.timer (20:15 daily), log /var/log/pve-recovery-kit.log,
  reports to backup-report as "recovery-kit". First run OK 2026-11-28 (3.2 MB).
- To restore you need: the Google account + the passphrase. To change the passphrase: make a new
  key (same one-time page approach), replace recovery-public.asc + the protected secret key +
  fingerprint in /root/.config/recovery-kit/, re-import the public key.
- The old `_host-config/` folder (pve-offsite-backup, last 2026-11-09) is superseded.

## Heat pump adapter freeze (2026-11-28) - watching
- HP Basement (Fujitsu Airstage adapter, IoT) froze ~07:30 on 11-28: still associated on Wi-Fi (UDM
  showed it online), but no traffic (idletime ~13 h, no ARP/ping, HA "Cannot connect ... :80").
- Fixed 11-28 20:35 with ONE UDM kick (user asked): back in ~10 s, API OK, HA recovered, no
  re-provisioning needed. Diagnose: UDM `idletime` + frozen tx/rx counters vs a working unit.
- User's choice: wait and see. If it recurs, offered an auto-fix (kick only a unit that is
  associated but silent > 1 h). Otherwise the standing rule stays: don't kick the heat pumps.

## auth VM 117 (built 2026-11-28; central login + dashboard, apps not installed yet)
- VM 117 "auth": Ubuntu 26.04.1 minimal (same autoinstall seed process as 116), 2 vCPU host, 3 GB
  (balloon 0), 32 GB thin on `VM`, onboot startup order=2 (after adguard). Servers VLAN 10,
  **static** 10.10.11.117/23 gw 10.10.10.1, DNS 10.10.11.116 then 10.10.10.1, search
  lan.stoneyshome.com (outside the DHCP pool 10.10.10.200-249, so no UDM reservation).
  Name auth.lan.stoneyshome.com (UDM static DNS). TZ America/New_York.
- Packages: qemu-guest-agent, unattended-upgrades (security), Docker (Ubuntu docker.io +
  docker-compose-v2, same as 115). Users admin (hub key) + stonec (user key, sudo, docker group,
  no password yet: `sudo passwd stonec`); SSH password logins on, root key-only.
- 117.fw: policy_in DROP; 22/80/443 from +trusted; icmp. Tested: 22 + 80 reachable from Main,
  all blocked from a Servers VM. (Closed ports time out rather than refuse - not a firewall fault.)
- Nightly PBS (pbs-main) job includes 117. Hub agent "auth" (tags auth,dashboard) + fallback URLs.
- Authentik / Homepage: to be installed separately.
- Noticed 2026-11-28: VM 112 got a second disk `vm-112-disk-1` (1 TB, thick) on `VM`, and
  /mnt/pve-backups is 74% (was 40% on 11-26) - check before the next backups.

## homebrain VM 118 (built 2026-12-07; second brain app, app not installed yet)
- VM 118 "homebrain" (tags homebrain;second-brain): Ubuntu 26.04.1 minimal, 2 vCPU host, 4 GB
  (balloon 0), q35, onboot startup order=3. Disks on `VM`, both thin (refreservation=none):
  scsi0 32 GB system; scsi1 64 GB data = ext4 label homebrain-data, mounted /srv/homebrain by UUID
  (nofail,discard), owned by stonec - Postgres + photos go there so it can grow on its own.
- Servers VLAN 10, **static** 10.10.11.118/23 gw 10.10.10.1, DNS 10.10.11.116 then 10.10.10.1,
  search lan.stoneyshome.com; UDM static DNS homebrain.lan.stoneyshome.com. TZ America/New_York.
- Docker 29.1 + Compose 2.40 (Ubuntu packages), qemu-guest-agent, unattended-upgrades. Users admin
  (hub key, NOPASSWD sudo, password locked) + stonec (user key, sudo, docker, no password yet).
  SSH password logins on, root key-only.
- 118.fw: policy_in DROP; 22 from +trusted; icmp. API port: rule from 10.10.11.117 (auth/tunnel) and
  10.10.11.102 (n8n) to be added once the app's port is known. Tested: SSH blocked from n8n.
- 2026-12-07 (user OK): 118.fw + UDP 5353 from 10.10.1.0/24 and 10.10.10.0/23 (mDNS, incl. the UDM
  relay 10.10.10.1) and TCP 8080 (app, container homebrain-api-1) from 10.10.1.0/24 (phones). Backup
  /root/118.fw.bak-20261207211550. Verified compiled; 8080 + 22 still blocked from n8n. UDM mDNS was
  already on (mode all, all networks) and Internal->Servers is allowed, so no UniFi change. Open:
  nothing advertises mDNS yet (API is on a Docker bridge; needs host network or avahi on the VM);
  API /health returns 503 (unhealthy); 8080 from auth/n8n not added.
- Nightly PBS job (21:30) includes 118; monthly restore test adds it automatically (no rotation line).
- Hub agent "homebrain" v0.1.31 + fallback_hub_urls. Joined by SSH from n8n (hub key is
  /root/.ssh/ha_ssh there) with `csa-hub join-token --quiet`, through a temporary 22-from-n8n rule.
- Install recipe (kept): /root/vm118-install on Proxmox (seed/user-data, vmlinuz/initrd from the ISO),
  seed ISO local:iso/cidata-118.iso. Autoinstall with 2 disks: `storage.layout.match.size: smallest`
  so it installs on the system disk. 118.fw must be written with cat/sed (write_file can't chmod in
  /etc/pve). Install took 11 min.

## Private inventory (2026-11-27)
- Personal details (people, device owners, IPs/MACs, addresses, secret-file locations) live ONLY in
  the root-only folder `/root/homelab-private/` on n8n, never in this repo:
  `devices.md` (rebuilt nightly 20:47 from the UDM by `scripts/homelab-inventory`, timer on n8n) and
  `notes.md` (hand-written; append dated lines). Backed up with the n8n VM (PBS + off-site).

## UniFi: auto-block by device name (2026-11-26)
- Phones with randomised MACs get a new MAC after each block, so per-MAC blocks don't stick.
- `/usr/local/sbin/unifi-autoblock` on n8n (repo `scripts/unifi-autoblock` + .service/.timer), run
  every 30 s by `unifi-autoblock.timer`: blocks any online client whose hostname or alias is listed
  in `/etc/unifi-autoblock.conf` (names kept on the server only), logs + server-notify.
- Undo: remove the name / `systemctl disable --now unifi-autoblock.timer`, unblock MACs in UniFi.
- 2026-11-29: the watcher now tolerates UDM hiccups (500/502/503, empty/cut-off replies, unreachable):
  logged only; it fails (alert) after 10 min of misses in a row. Cause of the alert spam: UDM rebooted
  2026-11-28 07:08 (likely auto-update) and its Network app/CPU (~50%, load 2.7) errs now and then.

## Full update check (how to do it; last run 2026-12-06)
"Check for updates across everything" means ALL of the sources below, read-only first. Report one
table, then a suggested order; install nothing until the user picks.
1. **Linux servers (hub agents):** `list_servers` (per-server update counts, REBOOT PENDING, agent
   version / UPDATE AVAILABLE for the agent itself). It counts Ubuntu Pro ESM offers as security.
   Proxmox: `inspect` -> `apt list --upgradable`, `uname -r` vs `ls /boot/vmlinuz-*`
   (kernel is pinned to 6.8.12-43 on purpose; a newer one installed does not mean it boots it).
2. **Home Assistant:** `ha_manage_updates action=list` -> Core / OS / Supervisor / add-ons /
   HACS / device firmware. Before Core: `action=get include_release_notes=True` (breaking changes).
   HACS updates of Fujitsu Airstage: check the heat pumps after (never kick the adapters).
3. **UniFi (on n8n, `unifi` helper):**
   - devices: `unifi GET net:stat/device` -> name, model, version, upgrade_to_firmware, upgradable, state
   - UDM UniFi OS: `unifi GET /api/firmware/update` (newest release; compare with device version)
   - UDM apps: `unifi GET /api/apps` -> version / updateAvailable (Network, Protect, Access, Talk, InnerSpace...)
   - UDM disk: `unifi GET /api/system` -> `.ustorage.disks[]` healthy / bad_sector, `.ustorage.space[]` health
4. **Proxmox host hardware (Dell R630):** `dmidecode -s bios-version`, `ipmitool mc info` (iDRAC
   firmware). No fwupd. Compare with Dell's last release for the R630 by hand.
Suggested install order: VM packages (security first) -> HA add-ons + HACS (backup first) -> HA Core
(after breaking changes) -> small UniFi apps -> UniFi Network (internet blips) -> Proxmox packages +
reboot only with the user's separate OK (pve-safe-reboot, dry-run first).

Result 2026-12-06 (nothing installed):
- Servers: Proxmox 20 (PBS, pve-cluster, openssl, kernel 7.0), cpu-share 50, n8n/solar/voice 16,
  AI-recipes 13, Fileshare 13 (6 sec), desktops 6 + ~16 sec each, Vm-finance 5; adguard, app-store,
  auth, blog, thermostat-pi up to date. Agents all v0.1.31.
- HA: Core 2026.11.2 -> 2026.12.0; add-ons Cloudflared, OpenCode, Homeway, Claude Terminal Pro;
  11 HACS (Solcast, Powercalc, Wyze, ha-mcp 9.4.0, Fujitsu Airstage 1.10.1, Mushroom, Eight Sleep,
  Solis Modbus, Button Card, Solis Cloud Control, Alarmo). No device firmware.
- UniFi: UniFi OS 6.0.19 current; all devices current. Apps: Network 11.0.104 -> 11.1.61,
  Access -> 4.3.26, Talk -> 5.4.11, InnerSpace -> 1.4.3; Protect 7.3.74 current.
  **UDM disk (8 TB, slot 1, single disk) "at risk": 113 bad sectors, 94% full - replace / add a 2nd.**
- Dell R630: BIOS 2.19.0 (2023-12), iDRAC 2.86 (believed to be the final releases).

## Reboot alerts (v0.1.32, 2026-12-06)
- Hub watcher sends ONE Telegram "⚠️ <server> needs a reboot (updates installed)" when a server's
  reboot_required has lasted 30 min (`alerts.reboot_after_min`, default 30, -1 = off), and a
  "✅ Resolved" after the reboot. Quiet while the server is offline (rebooting); covers
  ignore_servers (desktops) too. After a hub restart an open one is sent again once.
- Agent: Proxmox running its pinned kernel (/etc/kernel/proxmox-boot-pin) does NOT report a reboot
  when /run/reboot-required.pkgs lists only newer proxmox-kernel-* packages (the unused 7.0).
- Deploy order: Proxmox agent first (else it alerts on the 7.0 kernel), then the other agents and
  both hubs (n8n primary; Vm-finance standby by hand - see the v0.1.31 note).

## 2026-12-30: update round (user away; no Proxmox host restart)
- OS security fixes (cryptsetup, sqlite, rsyslog, curl, sudo): unattended-upgrades had already
  installed them at 06:55 on most servers; voice done by hand. No kernels, no restarts.
- Agents v0.1.35 on all 17 Linux servers. HA add-on 0.1.35-1 (PR #46) FAILS to build in the
  Supervisor ("Docker build failed", no build output in the log; both GitHub downloads work) -
  add-on left on 0.1.34-1, working. To investigate (base image `amd64-base:latest` / apk?).
- Proxmox: pve-qemu-kvm 11.1.3 + 2 pkgs, still pinned 6.8.12-43. Host NOT restarted (user away;
  hub runs on it). Instead every VM was restarted one at a time (`qm reboot`) to load the new QEMU
  (HA VM 103 last, after its Zigbee OTA), n8n last; all verified.
- HA: Core 2026.12.4, OS 18.4, Z-Wave JS 1.13.1, Cloudflared 7.2.0, Mushroom 5.5.1,
  mini-graph-card 0.14.1, 3 Zigbee temp-sensor firmware OTAs. HA-MCP 10.0.1 (major) held.
- UniFi Network 11.1.65, Access 4.3.33 (after the Network restart the controller showed APs/switch
  "offline" for ~2 min while they re-informed - normal).
- Ollama 0.40.26 on voice (compose pin) and n8n (standalone, now pinned `ollama/ollama:0.40.26`).
  Forgejo runner 13.3.0. Forgejo itself NOT updated: codeberg.org (releases + registry) timed out.
- Fourth power cut: host booted 2026-12-29 03:45. Nightly backup 12-29 backed up all 16 VMs; the
  fixed pbs-offsite-sync waited for it (start 23:00, done 04:48, 0 missing, retention OK).

## autopilot VM 120 (built 2026-12-26; app/DB installed later by the autopilot channel)
- VM 120 "autopilot" (tag autopilot): Ubuntu 26.04.1 server-minimal (same autoinstall recipe as
  119, /root/vm120-install, local:iso/cidata-120.iso; install ~15 min), 4 vCPU host, 8 GB (balloon
  0), q35, one 64 GB disk on `VM` (thin), onboot startup order=4, guest agent on.
- Servers VLAN 10, static 10.10.11.120/23 gw 10.10.10.1, DNS 10.10.11.116 then 10.10.10.1.
  Name autopilot.lan.stoneyshome.com: AdGuard rewrite (new) + UDM static DNS record changed from
  10.10.11.110 (stopped old VM 110 "Autopilot-Climate", left alone with its backups) to .120.
  UniFi name "autopilot (VM 120)". TZ America/New_York, NTP synced.
- Docker 29.1 + Compose 2.40, git 2.53, unattended-upgrades, sysstat (28 d), vm-health, app-versions.
  Users admin (hub key) + stonec (laptop key + SSH Sync key, sudo, docker). Fully updated, 7.0.0-56.
- Hub agent "autopilot" v0.1.35 (agt_b8d5e146e30ccc84) + fallback_hub_urls; joined from n8n via
  ha_ssh through a temporary 22-from-n8n rule (removed, verified blocked).
- 120.fw: policy_in DROP; 22 from +trusted; icmp. No outside access (no tunnel / forward).
  102.fw (n8n) + `IN ACCEPT -source 10.10.11.120 -p tcp -dport 80,443` (backup
  /root/102.fw.bak-20261226110050). HA 8123 reachable (103 accepts the Servers network).
  n8n's public name and webhooks are behind Authentik (302); there is no n8n.lan router yet -
  add a LAN route (webhooks) on n8n's Traefik if autopilot needs to call n8n.
- Nightly PBS job includes 120. Lesson: change the job's vmid list via the API (read with
  `pvesh get /cluster/backup/<id>`); a mawk parse of jobs.cfg returned "" and briefly set it to ",120".
- RAM: running VMs now 196 GB allocated on a 188 GB host (~79 GB actually used). cpu-share has 64 GB.
- Web page goes behind Authentik once it exists.

## 2026-12-26: second power outage - backups checked and rerun
- Nightly VM backup (21:30) had finished before the cut: all 15 VMs complete in PBS.
- App backups that catch up at boot failed (DB still starting): genealogy-backup,
  homebrain-backup, pantry-backup -> rerun OK. Added drop-in `retry.conf` (Restart=on-failure,
  RestartSec=2min, StartLimitBurst=6/1h) to those three so a boot-time catch-up just retries.
- BUG fixed in pbs-offsite-sync: it never waited for the nightly backup (`pgrep -x vzdump`
  doesn't match the scheduled worker "task UPID:...:vzdump:..."), so the 23:00 Drive copy raced
  the 21:30 backup and missed every VM backed up after 23:00. Now also checks `pgrep -f
  'UPID:[^ ]*:vzdump:'` and running vzdump entries (1 field) in /var/log/pve/tasks/active.
  Proxmox copy updated (md5 4b9284cc...), Drive copy rerun 2026-12-26 05:15.
- Leftover INCOMPLETE PBS snapshot vm/112/2026-12-25T03:29:15Z (only .tmp_fidx files, from an
  interrupted Fileshare backup) blocks Drive retention ("no index files ... not deleting").
  Remove it (ask first: it deletes a backup, even if broken).
- vk-word-review (voice) failed at boot with 502 (dependency not up yet) -> rerun OK.

## 2026-12-25: power outage check (all good after one fix)
- Proxmox booted clean (pinned 6.8.12-43), every onboot VM running, ZFS healthy, 10 tunnels healthy,
  all containers up, Akash 17 pods, UniFi 8/8 + both cameras recording, all public sites OK.
- HA agent add-on crash-looped: `/etc/csa/agent.yaml: yaml: control characters are not allowed`
  (file corrupted by the power cut). Fix: restore ONLY that add-on from the newest HA backup:
  `hassio.restore_partial {slug: <backup>, homeassistant: false, addons: [3571fe5c_csa_agent]}`
  -> reconnected with identity and rules intact. (Alternative: clear /data/etc/agent.yaml and
  set a fresh join_token - loses its local rules.)
- door-pi offline since 04:38 UTC (before the outage), not on the network - check power/Wi-Fi.

## The user's SSH key (one key for every server) - KEEP THIS
- Public key (from the user's own SSH app, synced-ssh-client / SSH Sync). Only the PUBLIC half is
  stored anywhere; the private half lives in the app (and its encrypted SSH Sync vault, backed up
  nightly). If the app's key is lost, make a new one and swap it everywhere - this line can't
  recover a private key.

      ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIEcjyCPuC3WFj6T/hAfyjPRMECdSg97eHhczp9M7dL4e sshsync@sshsync

- Installed 2026-12-25 for `stonec` (~/.ssh/authorized_keys, 600) on: AI-recipes, Fileshare,
  Vm-finance, adguard, app-store, auth, blog, cpu-share, door-pi, genealogy, homebrain, n8n,
  solar, thermostat-pi, voice. Password logins stay ON (user's rule).
- Pending (user paused): Proxmox stonec (careful mode, needs approval); Home Assistant SSH add-on
  (key saved in core_ssh options next to the hub key, takes effect at the add-on's next restart).
  Not done: desktops 101/106 (no stonec account - ask), UDM SSH keys (ask).
- New server checklist: add this key for stonec when building any new VM/Pi.
- Remove/rotate everywhere: grep -v the key body from ~stonec/.ssh/authorized_keys via run_shell all.

## 2026-12-25: 32-bit ARM agent builds (door Pi)
- Release now also ships `csa_linux_armv6.tar.gz` (GOARCH=arm GOARM=6, pure Go). install.sh maps
  armv6l/armv7l/armhf -> armv6 (one build runs on Pi Zero/1 and 32-bit OS on Pi 2/3/4); Go
  toolchain download uses linux-armv6l, cloudflared .deb uses -arm.
- First user: the RFID door Pi (Pi Zero/1 class, armv6l), UDM name "Pi - Door Control (RFID)",
  reserved on Main (recommended move to IoT pending).

## 2026-12-24: automatic updates + weekly update report (improvement plan, section 1)
- unattended-upgrades (security only, no automatic restarts) now on ALL Ubuntu VMs + the Pi
  (added back on cpu-share, where it had been removed, and on the Pi). Proxmox stays manual.
- Pinned images (compose only; containers pick it up at their next recreate, same image):
  n8n `docker.n8n.io/n8nio/n8n:2.39.8`, voice `ollama/ollama:0.40.25`, speaches by digest.
- Weekly report: `scripts/app-versions` on every server (except HA) prints C|A|P|R lines;
  `scripts/update-report` on n8n collects it via `csa-hub call run_command server=all`, adds HA
  (`ha core/os/apps info`, read-only) + UniFi (apps, firmware, UDM disk), compares with GitHub /
  Codeberg / code.forgejo.org releases and sends Telegram via server-notify.
  `update-report.timer`: Sundays 16:43. Test by hand: `update-report --print`.
  Hub rule (all servers): `/usr/local/sbin/app-versions`. Held upgrades listed in HELD (n8n major, k3s).
  Security packages are left out of "waiting" (they install themselves within a day); restarts list
  the packages that asked for them (Proxmox's unused 7.0 kernel is ignored).

## 2026-12-22: full update round with restarts (everything; Proxmox host not restarted)
- 15 Ubuntu VMs: full-upgrade + `qm reboot` one at a time, each verified (kernel, services, apps).
  24.04 VMs now 6.8.0-163, 26.04 VMs 7.0.0-56. cpu-share: k3s + all Akash pods back. Pi: 23 pkgs,
  no restart needed. Agents all v0.1.34. Restart of n8n = brief hub "Bad Gateway" (standby), normal.
- HA: backup first; Core 2026.12.3; Matter 9.4.0, OpenCode 3.6.0, Claude Terminal Pro 2.5.16,
  Cloudflared add-on 7.1.0 (still stopped); Mushroom 5.5.0. Unavailable entities 82 -> 79.
- UniFi: Protect 7.4.119, Talk 5.4.14, all 4 U6 APs 6.7.63 (one at a time; each ~5-10 min in
  state 4 "upgrading" before it restarts). UDM disk: 114 bad sectors (was 113) - still at risk.
- Apps: Nextcloud 35.0.4 (DB dump /root/nextcloud-db-*.sql.gz; schema check flags a harmless extra
  index on oc_sharing_share_recipients), AdGuard 1.0.3 (binary /opt/AdGuardHome, not on PATH),
  Ollama 0.40.25 on n8n (standalone `docker run`, recreated with the same flags) and voice,
  Homepage 2.11.0, Homarr 2.17.1, cloudflared 2026.12.2 (auth, app-store), Starhaul Caddy 2.11.9,
  Traefik v3.8.3 (n8n: now pinned, was `latest`; auth), Authentik 2026.11.1 + both outposts
  (dump /opt/dashboard/backups/authentik-pre-2026.11-*.dump; refresh tokens now hashed, so OIDC
  apps may ask for one new login).
- Proxmox: 26 pkgs (PBS, qemu-server, lxc-pve, samba libs...), still pinned 6.8.12-43. A host
  restart would load nothing new (no new 6.8 kernel / qemu), so it was not done.
- Held on purpose: n8n 2.39.8 -> 3.x (major, own project) and k3s 1.35 -> 1.37 (Akash).
- **Gotchas:** Starhaul runs `docker compose -f docker-compose.yml -f compose.tunnel.yml`; a plain
  `docker compose up` drops the tunnel override (Caddy loses :8081 and grabs public 80/443) -
  ~3 min outage tonight. Always reuse the container's `com.docker.compose.project.config_files`
  label. n8n's compose still has `image: docker.n8n.io/n8nio/n8n` unpinned: never run a bare
  `docker compose pull` there (would jump to n8n 3).

## genealogy VM 119 (built 2026-12-16; database VM, DB/app chosen in another chat)
- VM 119 "genealogy" (tags genealogy;database): Ubuntu 26.04.1 minimal, 2 vCPU host, 2 GB (balloon 0),
  q35, onboot startup order=4. Disks on `VM`, thin: scsi0 32 GB system; scsi1 40 GB data = ext4 label
  genealogy-data at /srv/genealogy (UUID in fstab, nofail,discard), owned by stonec. Data disk is a
  different size from the system disk on purpose (autoinstall `match: size: smallest`).
- Servers VLAN 10, static 10.10.11.119/23 gw 10.10.10.1, DNS 10.10.11.116 then 10.10.10.1.
  2026-12-17 (user OK): 116.fw now allows DNS (udp+tcp 53) from 10.10.10.0/23 (backup
  /root/116.fw.bak-20261216212212). Verified from n8n (public, .lan and a blocked ad domain);
  restarted systemd-resolved on genealogy + homebrain so they use AdGuard first again. UDM static DNS genealogy.lan.stoneyshome.com; UniFi name
  "genealogy (VM 119)".
- Docker 29.1 + Compose (Ubuntu packages), qemu-guest-agent, unattended-upgrades, sysstat (28 days),
  vm-health. Users admin (hub key, NOPASSWD sudo, password locked) + stonec (key, sudo, docker, no
  password yet). SSH password logins on, root key-only.
- 119.fw: policy_in DROP; 22 from +trusted; icmp. Open the DB/app port per source once known.
- Nightly PBS job includes 119. Hub agent "genealogy" v0.1.34 + fallback_hub_urls, joined from n8n
  (ha_ssh key, `csa-hub join-token --tags genealogy,database`) through a temporary 22-from-n8n rule
  (removed). Install recipe: /root/vm119-install (seed; vmlinuz/initrd linked from vm118-install),
  local:iso/cidata-119.iso. Install took ~13 min.

## 2026-12-16: firewall enforced (observe rules -> blocks), port forwards trimmed
- Backup first: /root/homelab-private/unifi-backup/{firewall-policies,portforward}-20261215-2010.json
  on n8n (root-only). Baseline: HA 82 unavailable entities.
- OBSERVE rules converted in place (PUT full object: action BLOCK, logging on,
  create_allow_respond false; they block NEW connections only): Cameras->Internal/Servers/External,
  IoT->Internal, IoT->Servers, Servers->Internal. Renamed "Block <src> to <dst>".
- GOTCHA: PUT ignores `index`; order within a zone pair needs
  `unifi PUT v2:firewall-policies/batch-reorder '{"source_zone_id","destination_zone_id",
  "before_predefined_ids":[ids in order],"after_predefined_ids":[]}'`. "IoT to AdGuard DNS" briefly
  (~2 min) sat below "Block IoT to Servers" until reordered. Changes take ~1 min to apply.
- Address group "OBJ HA n8n Solar" -> "OBJ HA n8n Solar auth": + 10.10.11.117 (Homepage Ollama
  widget). Old Main IPs (.1.116 HA, .1.86 n8n, .1.156 Solar) removed from all five OBJ groups the
  same day; verified MQTT, Ollama and n8n->UDM still work.
- Deleted 13 rules: OBSERVE IoT->Gateway and Servers->Gateway (no-ops: default allow),
  8 disabled "Allow Established and Related"/"Allow LAN to All", and Thermostat/Shelly/Sonos
  "to HA" rules aimed at Internal (HA's old Main address). 38 custom rules left.
- Port forwards removed: rdc (3389 -> laptop), Minecraft (25565 -> VM 101). Only Akash (6) left.
- Verified: cameras connected + recording; Pi MQTT to HA up, DNS via AdGuard; HA still 82
  unavailable (none new); auth/n8n/HA reach laptop Ollama; voice -> Main now blocked.
- n8n workflow "Homelab Agent" (xaO3RKeG6hCN0Id0, archived + inactive): HA address fixed to
  10.10.11.103:8123 (HTTP node + agent prompt) via `n8n export:workflow --id` / sed /
  `n8n import:workflow` inside the container (the MCP can't edit archived workflows); still archived.
  No workflow references 10.10.1.116/.86/.156 any more.
- HA: cover.garage_garage_door_north_garage_door often shows "open" - known bad sensor (user), ignore.

## 2026-12-15: update round (all servers, no restarts)
- Allowed form used (no approvals): `apt-get upgrade -y -q -o Dpkg::Options::=--force-confdef
  -o Dpkg::Options::=--force-confold` (builtin allowed); Proxmox (careful mode) via dist-upgrade job.
- sudo security update everywhere. On the 26.04 hosts the sudo alternative was "broken" and got
  re-linked to sudo-rs (/usr/lib/cargo/bin/sudo, 0.2.13); verified root sudo and stonec rules on
  all hosts afterwards. Also binutils, rust-coreutils, pango, libarchive.
- Service restarts: AI-recipes nginx 1.24.0-2ubuntu7.23 (site 200), Fileshare Samba 4.19.5
  ...9.10 (smbd/nmbd/wsdd up, Nextcloud 200), Pi NetworkManager (wlan0 back, MQTT reconnected).
- Proxmox: pve-network, widget toolkit, libs + proxmox-kernel 7.0.14-34 installed only; still
  running and pinned 6.8.12-43; web UI 200; 15 VMs running. Old kernels to prune when convenient:
  6.8.12-4, 7.0.14-28/29/30/32.
- HA: nothing pending. Nothing left pending anywhere; no restart flags.

## 2026-12-14: v0.1.34, sysstat everywhere, UniFi names, doc, firewall review
- v0.1.34 (PR #44): hub keeps approvals across restarts (/var/lib/csa-hub/approvals.json, 0600,
  owner csa-hub; verified it is written); timedatectl read-only verbs with options are built-in
  reads (verified: `timedatectl show -p Timezone --value` runs as read). All 17 agents, the hub
  (n8n) and the standby hub (Vm-finance) on v0.1.34; HA add-on 0.1.34-1.
- sysstat installed + enabled on Proxmox, adguard, app-store, auth, blog, homebrain, thermostat-pi
  (others already had it); HISTORY=28 days everywhere. HA (HAOS) has none.
- UniFi client names: 10.10.11.117 "auth (VM 117)", 10.10.11.118 "homebrain (VM 118)".
- Google Doc: UDM read (clients/reservations section, DHCP ranges, port forwards, switch ports).
- Firewall review (no changes yet, waiting for the user): default between custom zones is BLOCK;
  the 8 OBSERVE rules are the only thing allowing Cameras->Internal/Servers/External,
  IoT->Internal/Servers, Servers->Internal; IoT->Gateway and Servers->Gateway OBSERVE rules are
  no-ops (default allow). No UDM flow logs exist. Proposed: block cameras (3), then IoT->Internal,
  IoT->Servers, Servers->Internal + allow auth->laptop:11434 (Homepage Ollama widget); delete the
  2 gateway OBSERVE rules, 8 disabled legacy rules and 2 stale "to Internal" HA rules; remove the
  RDP (3389) and Minecraft port forwards. One n8n workflow still calls 10.10.1.116:8123 (old HA).
- Voice dictation: done (user). speaches + ollama healthy, keyboard app in use (vk endpoints).

## 2026-12-13: k3s on cpu-share crashes during the nightly backup -> backup throttled
- Alert: akash-provider-watchdog.service failed 2026-12-12 21:56. Cause: k3s exited 21:55
  (embedded etcd "apply request took too long" -> apiserver handler timeouts -> fatal), systemd
  restarted it 21:57. The watchdog ran in between: its log query failed silently (counted as
  "no orders"), then `kubectl delete` was refused -> exit 1.
- Pattern: 19 k3s exits in 14 days, nearly all 21:40-22:35 = the 21:30 PBS backup window, on
  nights with FULL reads (after VM/host restarts: Dec 7, 10, 12; full reads at 300-1100 MiB/s).
  Normal incremental nights (dirty bitmaps, 70-160 MiB/s) had none. ~7.9k of 8.7k slow-etcd
  warnings in 3 days fell 21:00-22:59.
- Fixes:
  1. Nightly job 77805c21: `bwlimit 204800` (200 MiB/s). Undo: `pvesh set ... --delete bwlimit`.
  2. VM 110 Autopilot (stopped, unchanged; no dirty bitmap so 200 GB full read nightly)
     removed from the job's vmid list. Its existing snapshots stay (prune keeps the newest).
  3. pbs-offsite-sync waits up to 5 h (was 3 h) for the backup.
  4. scripts/akash-provider-watchdog (on cpu-share in /usr/local/sbin): skips when /readyz
     fails or the log can't be read; a failed restart is retried next run (exit 0).
- Expected backup time: normal nights ~6 min (was ~11, half of it VM 110); after VM restarts
  ~1-1.5 h; after a host restart 1.5-3.5 h (depends on whether sparse zeros count to bwlimit).

## 2026-12-12: update round (16 servers, no restarts needed)
- One server at a time: `apt-get update && full-upgrade -o Dpkg::Options::=--force-confold
  && autoremove`, then service checks. No kernel updates anywhere, so no restarts.
- Docker 29.10.2 on voice, solar, Vm-finance, n8n (containers restarted, all back; on n8n the
  hub + cloudflared are systemd and stayed up). Vm-finance: Starhaul caddy/scheduler wait for
  nakama health, back ~30 s later; its Csa-hub connector blipped once.
- blog: docker-ce, docker-ce-cli, containerd.io, docker-compose-plugin, docker-buildx-plugin
  are on `apt-mark hold` (reason not recorded) - left as is.
- Pi: Chromium/Samba/ImageMagick updated (thermostat is a Python app, Chromium not running);
  autoremove dropped the old 6.12.47 kernels.
- Left over everywhere: Ubuntu *phased* updates (gnupg on 26.04 hosts, landscape-common,
  tmux, libldap) - they install on their own as the rollout reaches 100%.
- Proxmox and HA had nothing pending. homebrain now also runs a "pantry" app (3 containers).
- Follow-up same day: phased updates forced in (`-o APT::Get::Always-Include-Phased-Updates=true
  upgrade`) on all 10 servers that had them; blog Docker unheld -> 29.10.2 -> re-held (same 5
  packages; containers kept running). No apt updates left anywhere.
- UDM: only UniFi Protect had an update: 7.3.74 -> 7.4.114 via
  `unifi POST /api/controllers/protect/update '{}'`. It shows state "failed"/offline with
  installState "updating" for ~7 min (normal), then active. Both G5 cameras CONNECTED and
  recording. UniFi OS 6.0.19, Network 11.1.61, switch, APs, USP-Plug all current. Camera
  check: `unifi GET /proxy/protect/api/cameras`. Recording disk (md5) still "atrisk", 113 bad sectors.

## 2026-12-12: RAM reallocation (running VMs 222 -> 182 GB on the 188 GB host)
- Before: running VMs allocated ~222 GB (overcommitted); auth (117) at 3 GB was swapping.
- Changed (qm set --memory, then qm reboot; one at a time, each verified):
  117 auth 3 -> 16 GB (user's choice), 110 Autopilot 48 -> 4 GB (stopped), 103 HA 24 -> 8,
  107 Recipes 16 -> 4, 115 app-store 16 -> 12, 114 blog 8 -> 4, 100 Solar-Calc 8 -> 4,
  106 Jessy desktop 16 -> 8, 101 Anthony desktop 14.3 -> 8. Unchanged: 102 n8n 16, 113 voice 16
  (local AI models), 104 CPU-Share 64 (Akash sells it), 111 finance, 112 fileserver, 116, 118.
- Basis: sysstat used-excluding-cache peaks (only since 2026-12-04; app-store, blog, auth,
  adguard, homebrain, HA have no sysstat) + Proxmox RRD (counts guest cache, overstates).
- Host after: 106 GB used / 82 GB available (was 125 / 63). If Autopilot is started: ~186 GB
  allocated. Watch: app-store builds, blog runner, desktops under heavy use.
- Hub note: `reboot` is a deny word in run_shell scripts; use run_command ["qm","reboot",id].

## 2026-12-12: backup disk cleanup (99% -> 87%, ~76% after GC)
- Deleted the Nov 9 vzdump files in /mnt/pve-backups/dump (76 GB) and removed the disabled
  old vzdump job backup-79526ae3-5f24 (23:30, storage `backups`). Only job left: 21:30 -> pbs-main.
- PBS prune job main-retention: keep-daily 1 + keep-weekly 1 (keep-monthly 2 dropped, user's
  choice). Ran it once: 116 -> 37 snapshots. Referenced data 561 -> 518 GB; GC frees it at the
  first 13:00 run that is >24h05m after the chunks were last marked (so Dec 13).
- Google Drive keeps the ORIGINAL retention (daily 1, weekly 1, monthly 2; user: plenty of
  Drive space, only the local disk mattered). pbs-offsite-sync: step 2 is now `rclone copy`
  (never deletes); new step 4 runs scripts/pbs-offsite-prune (installed in /usr/local/sbin):
  PBS's own keep-daily/weekly/monthly selection (local time) per group on Drive, `rclone purge`
  of the dropped snapshot folders, then deletes Drive chunks that no remaining Drive snapshot
  references AND that are not in the local datastore. Safety: never drops a snapshot that is
  still local or the newest of a group; aborts chunk deletion if an index can't be read or
  >30% of chunks would go; step 4 runs only if step 3 found nothing missing; a failure
  turns the run into a WARNING. `pbs-offsite-prune --dry-run` reports only.
  First dry run (2026-12-12): 16 Dec 11 snapshots to drop, 0 chunks (pruned chunks still
  local until PBS GC). Drive keeps Nov 30 / Dec 7 / Dec 12 per VM.
  Old script versions: /usr/local/sbin/pbs-offsite-sync.bak-20261212 (sync with deletes).
  The restore test still picks the newest snapshot on Drive.
- /root/pbs-size-estimate.py (read-only): per-group "newest only" vs "all snapshots" size from
  the index files. VM 112 (fileserver) is ~318 GB of the ~485 GB floor.
- host/fileserver-share has had no new snapshot since 2026-11-27: check whether that job still runs.

## 2026-12-11: agents v0.1.33, Pi reboot, HA updates
- All 17 agents on v0.1.33 (`update_server all`). The HA add-on can't self-update
  ("can't update itself") and predates update support: bump `CSA_VERSION` in
  ha-addon/csa_agent/Dockerfile + `version` in config.yaml, push, `ha store reload`, then
  install via HA `update.install` on `update.claude_server_agent_update` (0.1.33-1).
- vm-health already present on every agent server (md5 db6a0506); not applicable to the HA add-on.
- thermostat-pi rebooted: kernel 6.18.60 -> 6.18.65, thermostat service active.
- HA: full backup dee402b2 (local + cloud, ~13 min incl. upload) first, then Z-Wave JS 1.13.0,
  Claude Terminal Pro 2.5.14, Core 2026.12.0 -> 2026.12.2, ha-mcp 9.5.0 (Core restart).
  All 7 heat pumps reporting afterwards. climate.air_conditioner (LG, smartthinq) was
  already unavailable before the update.
- UDM read (clients, reservations, port forwards, DHCP ranges, switch ports) for the
  network doc; details are in the private doc, not here.

## Update round 2026-12-09/10 + Proxmox reboot
- All VMs full-upgrade, rebooted one at a time and verified (blog and app-store take 3-4 min to
  come back; app-store's forgejo-runner restarts until Forgejo is up). adguard/n8n rebooted by the
  Proxmox reboot instead of separately. thermostat-pi: 91 pkgs, own reboot still pending (new kernel).
- Proxmox: 20+1 pkgs (libc6, dbus, samba, kernel 7.0.14-33 installed only). pve-safe-reboot
  2026-12-10 19:05-19:13 (15 VMs stopped cleanly, blog slowest ~100 s, n8n last), host up ~19:15 on
  the pinned 6.8.12-43; all 15 VMs autostarted; hub back without help.
- After the reboot n8n's systemd-journal-flush timed out (all VMs booting at once): `journalctl
  --flush` + reset-failed + start fixed it.
- vm-health installed on adguard, app-store, auth, blog, homebrain (was missing).

## Update round 2026-12-06 (everything except Proxmox kernel 7.0)
- VMs: full-upgrade on all; reboots one at a time, each verified: jessy-desktop + Ubuntu-Anthony
  (gnome-shell; nobody logged in; jessy took ~4 min to come back), AI-recipes, Fileshare, solar
  (/api/health ok), voice (boots its 7.0.0-44 default, 5 containers up), n8n last (hub drops for
  ~2 min; agents reconnect by themselves). Vm-finance/cpu-share: no reboot needed.
- Proxmox: 20 packages (PBS 4.2.15, pve-cluster 9.1.18, openssl 3.5.10, kernel 7.0.14-32 installed
  only). Still pinned: /etc/default/grub.d/proxmox-kernel-pin.cfg sets GRUB_DEFAULT to 6.8.12-43
  (no proxmox-boot-uuids; GRUB boots via that, first menuentry being 7.0 does not matter). Not rebooted.
- HA: Core 2026.12.0 (`ha core update --backup` via the hub agent, ~9 min); apps Cloudflared,
  OpenCode 3.5.4, Homeway 3.2.0, Claude Terminal Pro 2.5.12 (built locally, ~5 min); 11 HACS incl.
  Fujitsu Airstage 1.10.1 (all 7 heads fine after). ha-mcp 9.4.0 needs Core 2026.12 first.
  ha_manage_updates install times out on app updates (they keep running): use `ha apps update
  <slug> --backup` through the hub instead.
- UniFi apps: `unifi POST /api/controllers/<app>/update '{}'` starts an app update (Talk 5.4.11,
  Access 4.3.26, InnerSpace 1.4.3, Network 11.1.61). During the Network update the USP plug showed
  disconnected for a few minutes, then all devices state 1 (UK Ultra included).
- Gotcha: rebooting n8n while HA restarts makes HA's start-up call to the n8n hvac-sequencer
  webhook fail (530). Restart HA and n8n at different times.
- Seen after, not caused by the round: LG ThinQ (smartthinq) "invalid credential" (accept new
  terms in the LG app); 3 Eight Sleep/AC climate entities already unavailable before.

## Update round 2026-11-26 (all servers)
- Packages on all Linux servers except HA (updates itself). Proxmox: 67 + 6 new, pve-manager
  9.3.1, qemu 11.1.3-4; still running kernel 6.8.12-43 (7.0.14-30 installed) - not rebooted.
- Rebooted for kernel 7.0.0-44: voice, Ubuntu-Anthony, jessy-desktop (all verified).
- Fileshare: the ondrej/php PPA relabelled itself "deprecated" -> `apt-get update
  --allow-releaseinfo-change-label`; plan to move PHP off that PPA.
- At the end of the Proxmox upgrade several agents dropped from the hub for ~45 s and reconnected.

## Update round 2026-11-20 (all servers)
- Packages on all 11 Linux servers (04:46-05:13). Ubuntu still holds back phased systemd/udev updates.
- Kernel reboots one at a time, each verified: AI-recipes, Fileshare, solar (6.8.0-151), voice
  (already on 7.0.0-43, its 6.8 line updated), cpu-share + Vm-finance (7.0.0-44), n8n (6.8.0-151)
  last; standby hub covered n8n. cpu-share: xmrig + k3s (14 pods) come back on boot.
- Proxmox: 30 upgraded + 2 new (pve-manager 9.2.32, qemu 11.1.3-3, pve-firewall 6.0.8, PBS 4.2.14,
  pve-notify-worker, kernel package 7.0.14-30 installed only). Still pinned 6.8.12-43, no restart.
  `pve-firewall status` "pending changes" is gone after the firewall update.
- HA: Core 2026.11.2, add-ons OpenCode 3.5.2, Claude Terminal Pro 2.5.7, Cloudflared 7.0.22.
  Eight Sleep 1.0.25 (HACS) NOT installed: HACS needs the user to open its page and accept a warning.
- Not rebooted on purpose: desktops (Ubuntu-Anthony, jessy-desktop; no kernel), thermostat-pi
  (rpi-eeprom bootloader update applies at its next reboot).
- Gotchas: a hub restart drops pending approvals (re-request); `list_servers` counts Ubuntu Pro
  ESM offers as security updates (fix in next hub release).

## Proxmox update 2026-11-15 (no restart needed)
17 point updates at 08:53-08:54: pve-manager 9.2.26 -> 9.2.27, pve-container, libpve-*, proxmox-firewall
1.2.4 -> 1.2.5, ifupdown2 pmx14, proxmox-backup-server/client 4.2.11, acme 1.7.3, libcares2 (Debian
security), widget toolkit, docs, and kernel package 7.0.14-29 (installed only). Still running and
pinned to 6.8.12-43 (GRUB_DEFAULT in /etc/default/grub.d/proxmox-kernel-pin.cfg; 7.0 resets the
R630). No restart flag. After: all PVE/PBS services active, all VMs in their usual state, hub port
7420 open on n8n + Vm-finance. `pve-firewall status` says "pending changes" - it did before the
update too (seen 2026-11-14); traffic matches the rules; worth a look some day.
Note: the Proxmox deny rule matches the word "reboot" anywhere in a script (even in echo text or
the reboot-required path) - phrase checks without it.

## Proxmox host memory: ZFS ARC capped (2026-11-09)

- 188 GB RAM. The ZFS cache (ARC, for the "VM" pool; root is ext4/LVM) had
  the old default limit of half the RAM and sat at 94 GB, so the host looked
  nearly full. Capped at 32 GB: `/etc/modprobe.d/zfs.conf` =
  `options zfs zfs_arc_max=34359738368`, applied live and initramfs rebuilt.
  Right after: ARC 29 GB, ~107 GB available (was ~44).
- Undo: delete the file, `echo 0 > /sys/module/zfs/parameters/zfs_arc_max`,
  `update-initramfs -u -k all`.
- VMs use far less than configured (2026-11-09: ~55 GB used of ~165 GB
  configured); KSM saves ~11 GB. CPU-Share (104) is configured with 64 GB.

## Proxmox 9 upgrade (2026-11-08)

- Now **pve-manager 9.2.26** on trixie. Apt sources are deb822
  `proxmox.sources` / `ceph.sources` (squid, no-subscription); the PVE 8
  sources are in `/root/apt-sources-pve8/`, a config tarball in
  `/root/pve8-pre-upgrade-20261108-0808.tar.gz`.
- **Kernel 7.0.14-28 resets the R630** right after "Loading initial
  ramdisk" (UEFI0078 machine-check messages, boot loop). Booting
  **6.8.12-43-pve** works, and it is pinned in
  `/etc/default/grub.d/proxmox-kernel-pin.cfg`. Retry 7.0 once after the
  BIOS update, watching the iDRAC console; GRUB can still pick 6.8.
- **NIC rename:** `pve-network-interface-pinning` renamed eno3 to **nic0**
  (`/usr/local/lib/systemd/network/50-pve-nic0.link`, MAC
  24:6e:96:8a:39:9c); `vmbr0` uses nic0.
- **Lessons:** run long apt/dpkg work detached with `systemd-run` (an agent
  timeout killed the microcode install and left dpkg half-configured);
  chrony needed a restart after the reboot.
- **Hardware:** R630, Service Tag 9P7V8N2, iDRAC at 10.10.1.10.
  Updated 2026-11-08: iDRAC 2.63.60.61 → **2.86.86.86** (final), BIOS
  2.12.1 → **2.19.0** (latest). Clean boot afterwards, no machine-check
  errors.
  - The 2.86 iDRAC `.EXE` failed with **RED007** (signature) on the old
    iDRAC: extract it (`.\file.EXE /s /e=C:\dir`) and upload
    `payload\firmimg.d7`. After that the BIOS `.EXE` installed normally
    ("Install Next Reboot", then pve-safe-reboot).
  - HTML5 console "Certificate may not be verified": open
    https://10.10.1.10:5900 once and accept the certificate.
  - After a host reboot the Proxmox agent can take about 2 min to rejoin
    (it retries while n8n and the tunnel come back). The SEL shows no memory faults (the old RAM issue is
  probably on another server). All 8 disks Online.

## UniFi UDM Pro SE (router, 10.10.1.1)

- A dedicated local admin; credentials in `/root/.config/unifi/.env` on n8n.
  The `unifi` helper (`scripts/unifi`, installed `/usr/local/bin/unifi` on
  n8n) calls the local API: `net:` = classic API, `v2:` = newer API.
  Secret fields are redacted in output; it refuses to send `<redacted>`.
- Done 2026-11-08: DHCP reservation for CPU-Share, the Akash port forwards
  (enabled), three Nextcloud forwards removed, Cloudflare DNS for Akash set
  by the user.
- An early GET printed VPN private keys before redaction existed: the user
  should regenerate those VPN keys.
- Open: decide on the `rdc` port forward; a duplicate 10.10.3.100
  reservation; a dead AdGuard entry.

## Thermostat Pi (RPi5, agent "thermostat-pi", IoT 10.10.3.10)

- Basement DHT22 temperature/humidity sensor; the relay (oil furnace) is
  UNWIRED, the user uses it as a sensor only. HA entity
  climate.basement_thermostat (MQTT, broker = Mosquitto on HA).
- Wi-Fi Obi-Wan-IoT since 2026-11-09 (old Obi-Wan profile kept, priority 0).
- 2026-11-10: first OS update since setup (488 packages), kernel 6.12 -> 6.18
  (6.18.60+rpt-rpi-2712, old kernel still installed); rebooted, thermostat,
  MQTT and agent came back on their own.
- Script /home/stonec/thermostat_client/thermostat.py, `thermostat.service`
  (user stonec). Rewritten 2026-11-09 (backup thermostat.py.bak-202611091907):
  MQTT by name (homeassistant.localdomain), credentials in root-only
  /etc/thermostat.env (drop-in thermostat.service.d/env.conf), auto-reconnect
  even if the broker is down at start, mode/target saved in state.json
  (default off), input validation, sensor glitch filter, relay off on stop
  and when readings go stale, availability topic thermostat/availability
  (LWT "offline"), humidity on thermostat/humidity. Dead post to the old
  server 10.10.1.206 removed.
- The MQTT password (mqtt-user) is weak and was shown once in a session
  output: change it in the Mosquitto add-on, then in /etc/thermostat.env.
- Optional HA side: availability_topic thermostat/availability on the climate
  entity; a humidity sensor from thermostat/humidity. A stale retained topic
  thermostat/status_text from an older script is still on the broker.

## Anthony's desktop (VM 101, Ubuntu-Anthony)

- 14.3 GB RAM, 16 vCPUs. Runs the Minecraft server (`minecraft.service`,
  /opt/minecraft, user minecraft, port 25565, forwarded on the UDM to
  10.10.1.185). 2026-11-09: Java heap lowered from `-Xmx16384M -Xms16300M`
  (more than the VM has, it squeezed the desktop) to `-Xmx8G -Xms8G`; unit
  backup /etc/systemd/system/minecraft.service.bak-*.
  Later the same day: stopped and disabled (not used); files in /opt/minecraft
  kept. Start again with `systemctl enable --now minecraft.service`.

## Network overhaul and internal names (2026-11-09)

- Plan and runbook: `docs/network-overhaul.md` (zones, IP plan, per-server
  swap steps, hub-continuity rules). Window: Wed 11 / Thu 12 Nov evening.
- Firewall: zone-based since 2026-11-09 (user migrated). Networks: Main
  (untagged, 10.10.1.0/24), Guest 2, IoT 3, Cameras 4, Servers 10
  (10.10.10.0/23: 10.10.10.x infrastructure, 10.10.11.<VMID> VMs), DMZ 20
  (10.10.20.0/24), Storage 40 (VLAN only, SAN iSCSI later). "test" (VLAN 5)
  deleted.
- Local DNS on the UDM: `<name>.localdomain` for n8n, homeassistant, solar,
  recipes, finance, cpushare, proxmox, idrac, fileserver. The n8n credentials
  (HA, the SSH ones) use these names, so a server move = one DNS edit.
- Helpers: `net-check` on n8n (read-only connectivity test, run before/after
  every change); `vm-net-move` and `pve-net-apply` on Proxmox (self-reverting
  VLAN move / host network change, run detached with systemd-run).
- **Internal HTTPS proxy = the Traefik on the n8n VM** (decided 2026-11-09,
  not built yet; plan in `docs/internal-https.md`). It already serves
  n8n.stoneyshome.com (compose in /home/stonec/n8n-compose). It will also hold
  the wildcard `*.lan.stoneyshome.com` (Let's Encrypt DNS-01 via a scoped
  Cloudflare token) and route the internal names to each service, so every
  `<name>.lan.stoneyshome.com` resolves (UDM split DNS) to n8n's IP. If n8n is
  down, internal HTTPS names are down too; every service is still reachable by
  its IP. Proxmox gets its own certificate through its built-in ACME client.

## Proxmox host: careful mode (the user's rule: "verify, don't assume")

**What the user means:** anything that can be verified before running a
command must be verified and double-checked. This holds on every server,
strictest on Proxmox. The same rule is in the connector's built-in
instructions (`internal/hub/server.go`), so every Claude chat gets it.

**The installer detects Proxmox and writes a local policy:**
- read-only commands run freely;
- backup work runs freely (`vzdump`, `pvesh create|set /cluster/backup…`);
- every other change asks, and "always allow" for this server whitelists it;
- `apt upgrade` is not automatic;
- nothing is hard-blocked.

**Power on the Proxmox host:**
- **Reboot:** needs the user's explicit, separate OK every time (`ask_always`).
  It can't be bulk-approved or always-allowed, and gets its own orange
  approve button on the approvals page.
- **Shutdown or poweroff:** never; the user does that by hand. Denied in
  policy.
- **Scripts that contain a reboot:** refused.
- **How to reboot:** always with **`pve-safe-reboot`** in
  `/usr/local/sbin`.
  - It shuts each running VM down cleanly, one at a time, with up to 180 s
    each. The VMs in `LAST_VMIDS` (in `/etc/pve-safe-reboot.conf`; n8n = 102)
    go last.
  - Then it reboots the host.
  - If a VM won't stop, it cancels, the host doesn't reboot, and n8n is
    still up.
  - It runs detached; the log is `/var/log/pve-safe-reboot.log`, and the
    list of VMs that were running is in
    `/var/lib/pve-safe-reboot.last-running`.
  - `pve-safe-reboot --dry-run` is a free read and shows the order.
  - Before running it, check that no VM is mid-upgrade or mid-backup.
  - Afterwards, start any VM that was running but lacks "Start at boot".
- **Refresh an older host's policy:** run `install.sh proxmox-policy --last-vms 102` as root.
  It backs up the old file and reloads the agent.

**The hub never applies "all servers" rules to servers tagged `proxmox`.**
Only rules scoped to them by name or tag apply.

**Routine for any change on Proxmox:**
1. **Look first.** Read the current state with `qm list` / `qm config <id>`,
   `pvesh get …` and `pvesm status`. Confirm the VMID matches the VM *name*
   the user means; never act on a VMID from memory.
2. **Say exactly what will happen:** the exact command, which VMs and storage
   it touches, the expected downtime and how to undo it. Flag anything
   irreversible.
3. **Make it reversible where possible.** Take a snapshot or backup before
   risky VM changes; have a fresh backup before deleting old ones.
4. **One change at a time,** then verify with the same read commands and
   report the result.
5. **Stop and ask** if anything looks different from what was expected.
   Never improvise a workaround.

## How things work (gotchas learned)

- **Tool-call timeout:** MCP tool calls time out after about 60 s.
  - Approved actions run in the background; `check_approval` returns
    "still running" after about 40 s.
  - Keep `session_send` `wait_sec` at 45 or less.
  - To follow long jobs, prefer reading a log file with the `logs` tool over
    `session_send`, which returns all buffered output.
- **Interactive sessions:** use `session_start` / `session_send` /
  `session_close`. Run long installers inside `tmux` so they survive an agent
  restart.
- **Rebooting:** use `shutdown -r +1 "<msg>"`, which returns before the
  reboot. Reboot the hub (n8n) last.
- **Update timing:** right after a release, GitHub's "latest" link can lag a
  minute, and `csa-update` may then say "up to date". Wait and retry.
- **DNS:** the router (UniFi, 10.10.1.1) cached a negative DNS answer for
  `agents.stoneyshome.com` after the route was first added. There's no UniFi
  connector, and Home Assistant has no UniFi integration.
- **Installer:**
  - Ubuntu Desktop lacks curl. The join command printed by the hub installs
    it first.
  - The installer asks for a friendly name at the end. It rejects generic
    names ("Ubuntu", "localhost", …) and drains pasted line breaks first.
  - On Proxmox hosts, run the command without `sudo`.
- **Desktops** (jessy-desktop, Ubuntu-Anthony): rebooting closes whatever is
  open on them.

## To do / ideas

- [x] **Home Assistant via the hub (2026-11-14):** HA add-on "Claude Server Agent"
      (repo ha-addon/csa_agent, HA repo URL ...Claude-server-agent#ccr-59230fbc-jw6beu,
      slug 3571fe5c_csa_agent) - server "home-assistant" (tag ha) in the hub. Uses the
      `ha` CLI (Supervisor API, role admin) through a wrapper that loads the add-on's
      Supervisor token; HA config is at /homeassistant inside the add-on. Read-only
      `ha ... info/list` free, everything else approval, host shutdown denied.
      HA core API from the agent: curl http://supervisor/core/api/... with the token
      from /run/s6/container_environment/SUPERVISOR_TOKEN (never print it).
- [x] HA updated 2026-11-14: Core 2026.11.1, OS 18.4, all add-ons, 10 HACS, ha-mcp,
      Shelly + Sonoff firmware sent. VM 103 now 4 cores / 24 GB / 100 GB disk (data
      partition grew on reboot: 97.7 GB, 70 GB free).
      LESSON: update HA Core BEFORE HACS integrations. Airstage v1.10.0 on Core
      2026.10.1 failed to load ('__attr_temperature_unit') -> all 7 heat pumps
      unavailable 11:23-11:33 until Core 2026.11.1 was installed.
      HA has no log file; use `ha core logs` from the agent. Unavailable for 48h+
      before the updates (not caused by them): climate.air_conditioner and two
      Eight Sleep sides (ashley, S).
      HAOS 18.4 `ha os update` no longer reboots by itself: "Reboot ... to finish".

- [ ] **CPU-Share (VM 104) tuned for mining (2026-11-15, user's request).**
      Was: cpu x86-64-v3, 4 virtual sockets x 6, NUMA off. Now: cpu host,
      2 sockets x 15 cores = 30 vCPUs matching the 2 real CPUs, NUMA on with
      numa0 -> host node 0 / numa1 -> host node 1 (32 GB each,
      policy=preferred, not bind: node 0 had only ~17 GB free), cpuunits 20
      (low priority: HA, voice, desktops win under load). Guest sees 2 NUMA
      nodes + pdpe1gb (1 GB pages). XMRig/Akash software is handled by a
      separate chat (it measures hashrate). Not done yet (step 4): host-backed
      huge pages + smaller RAM - needs the Akash RAM usage first.
      Undo: qm set 104 --cpu x86-64-v3 --sockets 4 --cores 6 --numa 0
      --delete numa0,numa1,cpuunits, then restart.

- [ ] cloudflared updated to 2026.11.0 on all 6 servers that run it
      (2026-11-14). HA's "Cloudflared" add-on is installed but STOPPED (HA
      remote access uses Homeway) and has an update: update or remove it.
      HA has 9 add-on updates waiting. Rotate the voice tunnel token.

- [x] **Self-hosted voice dictation - DONE (user, 2026-12-14; checked: speaches + ollama healthy, keyboard app in daily use)** (user,
      2026-11-14). VM 113 "voice" created (8 cores host CPU, 16 GB, 64 GB,
      10.10.11.113 reserved, voice.lan DNS), sitting in the Ubuntu installer.
      Full plan, keyboard research (Dictate top pick), learning + training
      session ideas: docs/voice-dictation.md. Start a new chat with that doc.
- [ ] **Idea: our own Android keyboard app** (user, 2026-11-14) for the
      self-hosted voice dictation (VM 113 "voice"). Try Dictate first; fork
      Dictate/FlorisBoard for what it lacks. See docs/voice-dictation.md; ready-made prompt for a new chat: docs/keyboard-app-prompt.md. Being built (2026-11-14) by a separate chat, working only in the GitHub repo "voice-keyboard"; read its notes there.

- [ ] **Per-VM firewalls (user's request 2026-11-11) - in progress.** The
      UDM only filters BETWEEN VLANs; Proxmox VM firewalls (filtered at the
      bridge, can't be turned off from inside a VM) add one allow-list per
      VM. User's rules: SSH (22) from Main + VPN (ipset `trusted`) and from
      all servers (ipset `servers`); everything else only what is needed;
      Proxmox host stays Main + VPN only. Method per VM: write
      `/etc/pve/firewall/<vmid>.fw` with policy ACCEPT + a final
      `IN ACCEPT -log info` (observe), watch `/var/log/pve-firewall.log`
      2-3 min, then policy DROP + `log_level_in: nolog`, verify from n8n,
      from Main (Ubuntu-Anthony) and from inside the VM (outbound, tunnel).
      Agents and all public names go through Cloudflare (outbound), so the
      VM firewalls never affect them; HA's n8n webhooks use
      n8n.stoneyshome.com (Cloudflare) too.
      Done (enforced + verified):
      - 111 Fiance: trusted 22; servers 22; icmp.
      - 107 Recipes: trusted 22,80,3000,24678; servers 22; n8n -> 80
        (net-check); icmp.
      - 100 Solar-Calc: trusted 22,8080; servers 22; n8n -> 8080; icmp.
      - 102 n8n: trusted 22,80,443; servers 22; Solar -> 5433; icmp.
      - 112 Fileshare (NIC firewall=1 set 2026-11-11):
      trusted tcp 22,80,139,445,5357 + udp 137,138,3702; servers 22;
      n8n -> 80,445; icmp.
      In progress: 103 HA, observe only (trusted 8123,22; servers 22; n8n -> 8123; mDNS; UniFi 10001; log the rest).
      Left: 103 HA (NIC needs firewall=1: brief blip; many IoT inbound
      flows: 8123, MQTT 1883, CoIoT, Sonos, HomeKit - longer observe), the
      desktops. CPU-Share already has one (104.fw).
      Found while verifying: proxmox.lan without :8006 (443 REDIRECT) did
      not work from VMs on the host; changed to an explicit DNAT, works now.
- [x] **Network overhaul: enforce the blocks** (done 2026-12-16, see that section) after reviewing the observe
      logs (IoT, Cameras, Servers, DMZ); keep allow rules above the blocks
      (the "HA to TVs on Main" rule was added after the observe rule). Then
      remove the old IPs from the OBJ groups. All VMs moved 2026-11-11.
- [ ] **Collabora (Nextcloud office) not working** - the built-in CODE
      server stays "starting"; discovery has returned 503 every hour since
      at least 2026-11-10 (before the network move). wopi_url is now
      http://fileserver.localdomain/apps/richdocumentscode/proxy.php?req=.
- [ ] **UDM DNS records `proxmox` and `idrac` don't resolve** (the others
      do). Recreate or check for a name clash.
- [ ] **Change the Solar read-only DB password** (`solar_ro`): it was
      printed in a tool output during the move (LAN-only, read-only user).
- [ ] **Future project: one home portal + single sign-on** (user's idea,
      2026-11-10). There are now many separate dashboards, each with its own
      login: Proxmox, PBS, iDRAC, UniFi, Home Assistant, n8n, Nextcloud, the
      hub's approvals page, Solar-Calc, AI Recipes, Finance, the EqualLogic SAN.
      Idea: one start page linking them all (status at a glance), plus one
      login in front of them. Things to weigh when we get to it:
      - Portal: a dashboard app (e.g. Homepage, Homarr, Dashy) with live
        status widgets, or a page served by the hub.
      - SSO: an identity provider (e.g. Authentik or Authelia) in front of the
        Traefik on n8n (forward-auth), with OIDC where an app supports it
        (Proxmox, PBS, Nextcloud, n8n, HA via add-on). Apps without SSO keep
        their own login behind the proxy.
      - Fits with the internal HTTPS plan (docs/internal-https.md): the same
        Traefik and `*.lan.stoneyshome.com` names; do that first.
      - Keep a break-glass path: every service must still be reachable by IP
        with its own admin login if the SSO or n8n is down.
      - Public apps behind Cloudflare could use Cloudflare Access instead of,
        or in addition to, the internal SSO.
- [x] **Agent: keep a finished result across a hub reconnect.** (done in v0.1.30: agent outbox, results kept 15 min and re-sent) Cloudflare
      resets the agents' connections now and then (all agents at once, 1-2 s);
      a command finishing in that window loses its result ("agent disconnected
      while running the command"). Buffer the result and resend it after
      reconnecting.
- [ ] **Retire the old off-site backup.** pve-offsite-backup.timer was
      disabled 2026-11-10 (it failed nightly: its VMs moved to PBS). After the
      first PBS off-site copy is verified, also disable the old 23:30 vzdump job
      (backup-79526ae3-5f24, now only VM 100) and remove both when sure.

- [x] **Persist pending approvals.** Done 2026-12-14: approvals.json next to state.json,
      saved on every change, loaded at start; a running action at restart -> "result lost".
- [x] **`timedatectl show …`** is a built-in read (2026-12-14): status/show/timesync-status/
      show-timesync/list-timezones with any options; set-* still need approval. Was: Today only bare
      `timedatectl status|show` is allowed, with no extra arguments.
- [x] **Backup failure alerts (done 2026-11-08/09):** n8n workflow "Backup Alerts (n8n)"
      (id Uv9JSW26gTbNid2Z), webhook /webhook/backup-report guarded by header
      X-Backup-Token (token in /etc/backup-report.conf on Proxmox, root-only).
      Telegram (credential "Telegram account", chat 6897458189) on error/warning;
      07:30 dead-man check for proxmox-vzdump, fileserver-files, pbs-offsite
      (state in workflow static data). Senders: PVE + PBS notification webhook
      target `n8n-backup` with matcher `n8n-backup-all` (names must differ),
      body {"source","severity","title","message"}; scripts call
      /usr/local/sbin/backup-report <source> <ok|warning|error> <msg>.
- [x] **File server backup:** VM 112 is in the 21:30 PBS job with its system disk only
      (scsi1 backup=0). Data: /usr/local/sbin/pve-fileserver-backup (timer 22:15)
      freezes the guest via the agent, LVM-snapshots eql-fileshare/vm-112-disk-0
      (18G COW, VG has 20G free), mounts it read-only and runs
      proxmox-backup-client (host/fileserver-share, metadata change detection)
      with the pbs-main token. VMs 101 and 106 were added to the 21:30 job too.
      **2026-12-04: retired.** Around 11-27 the share moved off the SAN to a local
      1 TB disk (VM:vm-112-disk-1, scsi2, ext4 at /srv/share; the SAN disk is now
      unused0 and VG eql-fileshare is gone). scsi2 is in the nightly 21:30 VM
      backup (every vm/112 snapshot has drive-scsi2.img.fidx), and that backup
      passed the 2026-12-01 off-site restore test. The old timer had been stopped
      on 11-27 without a note; re-running it failed ("VG eql-fileshare not found"),
      so pve-fileserver-backup.timer is now disabled. Old host/fileserver-share
      snapshots (to 11-27) age out with the normal prune.
- [~] **PBS off-site:** /usr/local/sbin/pbs-offsite-sync (timer 23:00) rclone-syncs
      /mnt/pve-backups/pbs to gcrypt:_pbs-datastore. PBS prune moved to 12:30,
      GC to 13:00 (never during the sync). **Retire the old 23:30 vzdump job +
      pve-offsite-backup timer after the first sync is verified.**
      2026-11-09: first run (started 23:00 on the 8th) was throttled by Google
      (shared rclone client); stopped 17:04, switched to the user's own OAuth
      client, restarted 17:08 with no rate-limit errors.
      Daytime limit 10 Mbps (1220k, 04:30-23:00; was 1 MB/s), full speed at night. Upload line is 40 Mbps, usually ~35.
- [x] **Cleanup 2026-11-08:** all 7 old snapshots deleted; nextcloud-data.old removed;
      UDM: dead AdGuard reservation (10.10.1.179) removed, stale 10.10.3.100 on
      the old HA Pi cleared. The vm-fiance exited containers are leftovers from
      two failed `npm run build` image builds (no data); kept at the user's wish.
      The user deletes test VM 9103 in the UI.
- [x] **unifi helper:** reuse the login session (done: commit 521f676, cookies in /root/.cache/unifi).
- [ ] *(old)* **Backup failure alerts to n8n** (the user asked for this later). The
      idea: an n8n workflow with a Webhook trigger, IF failure, then notify
      the user (HA push, Gmail or similar; ask which), optionally logging
      to a Data Table, plus a 07:00 "dead man's switch" if no report
      arrived. Senders:
      - a Proxmox notification webhook target (Datacenter → Notifications);
        switch the backup job from legacy-sendmail to notification-system.
        This also covers ZFS and disk events.
      - `pve-offsite-backup` POSTs OK/FAILED after each run.

      Use the LAN URL; open nothing new to the internet.
- [x] **Proxmox 9 upgrade** done 2026-11-08 (see its section). Prep done 2026-11-07 (`systemd-boot` removed,
      `intel-microcode` installed, `pve8to9 --full` shows 0 failures).
      Next:
      1. Confirm the first off-site upload (status file).
      2. Switch the sources to trixie and the PVE 9 repos (ceph to
         squid/no-subscription), backing up the sources first.
      3. Run `apt dist-upgrade` in a tmux session, answering prompts and
         keeping existing configs.
      4. Run `pve8to9` again.
      5. Reboot with `pve-safe-reboot` (with a separate OK).
      6. Verify the VMs, hub, backup job and rclone.
- [~] **Proxmox Backup Server (PBS): installed on the host 2026-11-08.**
      - PBS 4.2.9 (repo `pbs.sources`, pbs-no-subscription; the re-added
        `pve-enterprise.sources` is disabled, backup in /root). Web UI :8007.
      - Datastore `main` at `/mnt/pve-backups/pbs`. Prune job
        `main-retention` 02:30 (keep 1 daily, 1 weekly, 2 monthly, the user's
        choice), GC 03:00, verify job `main-verify` Sun 05:00.
      - User `pve@pbs` + token `pve@pbs!pve`, role DatastoreBackup on
        /datastore/main for **both** user and token (token rights are capped
        by the user's). Proxmox storage `pbs-main` (127.0.0.1, fingerprint,
        keep-all, so PBS does the pruning). Secret only in
        /etc/pve/priv/storage/pbs-main.pw.
      - Test backup VM 103: 32 GB in 6m39s (~84 MB/s), OK.
      - Nightly job 21:30 → pbs-main, VMs 100,102,103,107,110,111. The old
        23:30 vzdump job + Drive upload stay until a test restore is done.
      - Test restore OK 2026-11-08: VM 103's backup restored to VM 9103
        `haos-restore-test` (new MAC, onboot 0, USB stick passthrough removed,
        never started). The user deletes 9103 in the UI (qm destroy is denied
        to the agent). Lesson: a restored copy keeps onboot and USB
        passthrough; strip them before it can ever start.
      - Still to do: an off-site copy of the datastore to Drive (rclone of
        /mnt/pve-backups/pbs, only new chunks nightly); then retire the old
        23:30 vzdump job and its upload.
      Original plan: Today every night uploads full vzdump archives
      (about 79 GB, about 5 h at about 34 Mbps). PBS deduplicates and makes
      incremental backups, so nightly off-site uploads would be the changed
      chunks only (a few GB, minutes).
      - Plan: a PBS VM or install, the datastore on `/mnt/pve-backups` (or
        similar), and the nightly job pointed at PBS.
      - Off-site: either `rclone sync` of the datastore with crypt, or a PBS
        remote/sync target.
      - Keep the current vzdump + rclone setup until PBS is proven,
        including a test restore.
- [x] **Removed the unused 500 GB disk** from the n8n VM (2026-11-07).
- [x] **Agent on the Proxmox host** (node `starwars`), installed 2026-11-07 with careful mode. Old notes: blocked until the user
      resets the forgotten root password (GRUB `init=/bin/bash`, then
      `passwd root`; this reboots all VMs, so snapshot first). The web shell
      user `stonec` isn't root and Proxmox has no sudo. Then:
      1. Install without `sudo`, using `--tags proxmox` and the name `proxmox`.
      2. Propose read-only rules: `qm list`, `qm config`, `pct list`,
         `pvesm status`, `pvesh get`.
      3. Add local deny rules in `/etc/csa/policy.yaml`: `qm destroy`,
         `pct destroy`, `pvecm`.
- [x] **Proxmox backups are broken.** Fixed 2026-11-07 (local job + off-site).
      - Its `local` storage was 100% full of backups from Oct 2025; the
        backup job most likely stopped once the disk filled.
      - On 2026-11-07 the user deleted every backup, leaving 77 GB free, so
        **no VM has a backup now.**
      - The user needs a backup job that saves to non-`local` storage, covers
        all VMs and uses "keep last 3".
      - VMs: 100 Solar-Calc, 101 Ubuntu-Anthony, 102 n8n, 103 haos16.0 (Home
        Assistant), 104 CPU-Share, 106 Jessy, 107 Recipies, 110
        Autopilot-Climate, 111 Fiance.
- [x] **Off-site copies of Proxmox backups on Google Drive** (done
      2026-11-07; see the Proxmox section).
- [ ] *(old plan, kept for reference)* **Off-site copies of Proxmox backups on Google Drive.** Do this after
      the local backup job works.
      - The user has a 5 TB Google plan with about 4 TB free.
      - Use `rclone` on the Proxmox host with an encrypted remote (`crypt`)
        over Google Drive. The user keeps the encryption password in their
        password manager.
      - The user does the Google sign-in (`rclone config` / `rclone authorize`)
        themselves; the token stays on the host and never goes through chat.
      - After each nightly vzdump, a systemd timer or vzdump hook uploads the
        newest backup of each VM and keeps the last 2 per VM on Drive.
      - Expect 60–90 GB per full set; the first upload will be slow.
      - Have Claude check that uploads succeed and warn when one fails.
- [x] **The join command always added `sudo`.** Fixed: it now uses
      `sudo` only when present.
- [x] **Installer variable clash.** Sourcing `/etc/os-release` overwrote
      `NAME` and `VERSION`. That was the real reason servers enrolled as
      "Ubuntu", and why release downloads silently fell back to building
      from source. Fixed by reading it in a subshell.
- [x] **BIOS/iDRAC update** done 2026-11-08.
- [x] **Retried kernel 7.0 after the BIOS update (2026-11-08): still resets.**
      The iDRAC SEL shows machine-check errors on **both CPU 1 and CPU 2** at
      every 7.0 boot (13:37, 13:40, 13:43, 13:53 and 15:24 UTC), plus BERT
      records; there are no DIMM/memory events. Under 6.8 the EDAC counters
      show 0 errors; microcode 0x49 is final for E5-2680 v3. Conclusion:
      kernel 7.0 is incompatible with this Haswell-EP R630, not a hardware
      fault. Stay on 6.8; next try 6.17.13 (a one-time GRUB boot), then pin
      it if it works.
- [ ] **Proxmox kernel:** runs pinned 6.8.12-43 (7.0 resets the R630, see above; no 6.17 build is
      offered for PVE 9). Revisit when a newer 7.x or a BIOS fix is out. Old packages that could be
      removed: 6.8.12-4, 7.0.14-28/29/30 (keep 6.8.12-43 and the newest 7.0 for a retry).
- [ ] **Power supply 2:** the SEL shows input-power losses in Mar/Apr 2025. Check that both PSUs are plugged into separate live circuits and that redundancy shows OK.
- [x] **Hands-off mode** (v0.1.25, PR #35, 2026-11-08): the approvals page can
      auto-approve actions for 30 min-12 h on all servers or one server.
      Proxmox is excluded unless ticked; it never covers Proxmox reboots
      (ask_always), rule requests or policy denials. Marked "auto" in recent
      decisions and audited (`approval_auto_granted`). State is in hub state
      `auto_approve`. All agents + hub on v0.1.25.
- [x] **Agents updated to v0.1.24** (2026-11-08). Approvals-page login now lasts
      7 days (`dashboard_session_hours: 168` in /etc/csa-hub/hub.yaml).
- [ ] **File server, VM 112 `fileserver`** (created 2026-11-08): Ubuntu 24.04.2 from
      ISO, 4 cores / 8 GB, 32 GB system disk on `VM`, **5100 GB data disk on
      `eql-fileshare`** (LVM on the EqualLogic iSCSI volume `fileshare`, 5 TB
      thin, snap-reserve 0, ACL = Proxmox IQN only; Proxmox storages
      `eql-fileshare-iscsi` + `eql-fileshare`).
      Plan: data at /srv/share (users/<name> private, public/ shared);
      **Samba + Nextcloud on the same files** (Nextcloud external storage
      "Local" with $user). A tiny custom Nextcloud app listens for
      UserCreated / PasswordUpdated / UserDeleted events and calls one
      sudo-restricted helper that creates or updates the Samba user (same
      password) and the folder with permissions; it only manages members of
      the "fileshare users" group; deletion only disables Samba (the folder
      is kept). Samba-side password changes are disabled. Outside access
      via Cloudflare Tunnel.
      **Built 2026-11-08:** 10.10.1.80 (DHCP, no reservation yet), Ubuntu 24.04,
      data = XFS on sdb at /srv/share (fstab UUID). Samba shares "My Files"
      (/srv/share/users/%U) + "Public" (@fsusers, setgid + default ACLs).
      Nextcloud 35.0.2 at http://10.10.1.80 (Apache/PHP 8.3, MariaDB, Redis,
      cron), data dir /var/lib/nextcloud-data; external storage "My Files"
      ($user) + "Public" for Nextcloud group `fileshare`; www-data is in
      fsusers. Sync: /usr/local/sbin/fs-user (sudo for www-data only) + app
      apps/fssync. End-to-end tested OK (create, password change, disable,
      enable, delete; Samba <-> Nextcloud files both ways). Note: occ
      --password-from-env needs `sudo -u www-data env OC_PASS=...` (sudo
      strips env). Name: **\\fileserver**. UDM DHCP reservation 10.10.1.80 (client
      named fileserver) + UDM local DNS A record `fileserver` (resolves as
      fileserver.localdomain); Samba `netbios name = FILESERVER`, nmbd on,
      bound to lo + 10.10.1.0/24; wsdd via a custom unit
      /etc/systemd/system/wsdd.service (the Ubuntu package ships none) on
      enp6s18. Samba/SMB stays LAN-only (no router forwards; the user wants it
      that way). The UDM rate-limits logins: space out `unifi` calls.
      Exception: `EXISTING_OK="stonec"` in fs-user lets the existing system
      account stonec (the user's Linux admin) be a file-share user (Samba has
      its own passwords, unix password sync = no, so the Linux login is
      unaffected); stonec was set up once by hand + added to Nextcloud group
      fileshare.
      **Public:** https://nextcloud.stoneyshome.com via Cloudflare tunnel
      (cloudflared service on the file server, hostname -> HTTP localhost:80;
      Samba is NOT published). Nextcloud: trusted_domains += the public name +
      fileserver.localdomain, trusted_proxies 127.0.0.1/::1,
      overwritecondaddr ^(127.0.0.1|::1)$ (HTTPS overwrite only for tunnel
      traffic, so http://fileserver still works on the LAN), HSTS via
      conf nextcloud-security. www-data crontab */5 cron.php (was missing).
      **PHP 8.4.27** since 2026-11-08 (ppa:ondrej/php; Apache mod php8.4, CLI
      via update-alternatives; php8.3 still installed for rollback:
      a2dismod php8.4 && a2enmod php8.3 && update-alternatives --set php
      /usr/bin/php8.3). Setup checks clean except: Talk HPB (not installed
      on purpose: peer-to-peer calls need no open ports; HPB would need UDP
      port forwards; add a hosted TURN if a call fails), mail not
      set, 2FA not enforced (recommend TOTP for stonec).
      **Layout changed 2026-11-08 (user's request):** Nextcloud datadirectory
      is now **/srv/share/.nextcloud** (SAN); oc_storages local:: id updated;
      the old dir is kept at /var/lib/nextcloud-data.old (80 MB, delete
      once confirmed). Samba "My Files" = /srv/share/.nextcloud/%U/files =
      the user's own Nextcloud files (the "My Files" external mount and
      /srv/share/users were removed). Public unchanged (/srv/share/public,
      external mount + Samba). filesystem_check_changes=1 (Samba edits show
      immediately), skeleton/template dirs disabled. Permissions:
      .nextcloud 0770 + g:fsusers:--x; user home 0750 + u:<user>:--x;
      files dir ACL u:<user>:rwX + u:www-data:rwX (+ defaults); appdata and
      internal files 0750/0640 (www-data only). fs-user has a `fixperms`
      action. Retested: both directions, Public, privacy (other users,
      appdata, log, data folder all blocked). Users stonec and jessy exist.
      HTTPS/trusted domain for the public name, first real users.
- [ ] **CPU-Share / Akash provider:** the app doesn't work on Ubuntu 26.04; parked
      by the user (no snapshot or backup of VM 104 exists).
- [ ] **Old SAN: Dell EqualLogic PS6000** (raised 2026-11-08, for another day). Its
      Group Manager web UI is a Java applet, which modern browsers can't run.
      Options: the CLI over SSH/telnet or the serial port (full management);
      the standalone Group Manager Java app; or an old-Java VM. Possible use:
      iSCSI storage for Proxmox (PBS datastore and bulk/low-IO VM disks; about 16 TB raw, so about 11-13 TB usable in RAID 6/50; 1 GbE ports, use multipath). Service Tag 6V9CVL1; two Type 7 control modules (C0/C1), each with
      4 x 1 GbE and a serial port; active/standby, so 4 ports carry traffic
      (about 400 MB/s); needs a storage switch or VLAN plus multipath. **Set up 2026-11-08:** password recovery (Ctrl-P → `EQL>` prompt,
      `setenv RESETPASSWORD 1`, `reload`), then `reset` (DeleteAllMyDataNow),
      then `setup`. Group `eqlgroup` at **10.10.1.31**, member `eql1` on
      **eth3 10.10.1.30** (switch port 31 on USW Pro 48; eth0 has no link). **Moved 2026-11-11 to Storage VLAN 40: group 10.10.40.10, eth3 10.10.40.11, eth0 10.10.40.12; Proxmox 10.10.40.100 (vmbr0.40).** CLI over serial: `/usr/local/sbin/eql-cli` on Proxmox (password in root-only /root/.config/eql/pass).
      The grpadmin password is the user's (in their password manager; the
      temp file was shredded). Firmware V7.0.4; GUI is a Java applet.
      Disks: 15 × 1 TB SATA 7200 (Hitachi HUA722010CLA330 / Seagate
      ST1000NM0011), all healthy; slot 15 spare; **slot 8 empty/missing**
      (the user may add it later, hot-add). RAID policy **raid6** (~10.5 TB).
      Warnings: **PSU 1 has no AC/failed**, CMOS coin battery low (2.65 V),
      the cache battery was charging, and the second control module (slot 0)
      was pulled for the reset; reinsert it. Was: plan (2026-11-08): console via a USB-serial adapter + null-modem DB9
      cable into the R630 (`/dev/ttyUSB0`, picocom, 9600 8N1) through the
      Proxmox agent session tools; no laptop needed. The user is OK using the
      factory default login `grpadmin` for now: keep the SAN's Ethernet off
      the LAN until the password is changed (the new password goes in via a
      root-only file, never chat). A Windows agent with serial tools is a
      possible separate project. Need: its
      group/management IP, firmware version and whether the admin password
      (default grpadmin) is known.
- [x] **Failing DIMM?** Not on the R630 (SEL clean, EDAC 0 errors). The user thinks the memory issue is on their *other* server; check that one when it comes up.
- [ ] **Regenerate the UDM VPN keys** (exposed once in output).
- [ ] **Delete leftover approvals:** 6 stale "timedatectl show" requests on
      the approvals page.
- [ ] **Ubuntu 26.04 for the other servers,** one at a time, with a snapshot
      first, using the same procedure as vm-fiance.
- [ ] **Delete the vm-fiance pre-upgrade snapshot** in Proxmox once the user
      is satisfied.
- [x] **vm-fiance logrotate failure:** fixed 2026-11-07. A duplicate
      `/etc/logrotate.d/cloud-init` left by the 26.04 upgrade was moved to
      `/root/backups/`.
- [ ] **AI Recipes runs in Vite dev mode** under pm2. Consider a
      production build.
- [ ] **Old containers:** two exited containers on vm-fiance
      (`elastic_hofstadter`, `priceless_hodgkin`, 7 weeks old) could be
      removed.
