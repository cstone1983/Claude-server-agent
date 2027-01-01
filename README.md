# Claude Server Agent

Let Claude (claude.ai on web, desktop and mobile) run commands on and manage
your Ubuntu servers through **one connector**. It has safety rails: an
allowlist, approvals on your phone, and an audit log on every server.

```
 Claude ──HTTPS──> Cloudflare ──tunnel──> csa-hub (one machine) <──outbound WSS── csa-agent (each server)
 n8n ────HTTPS──┘                          │                                      policy + audit
 you (approve) ─┘                          └── csa-agent (the hub machine is managed too)
```

- **csa-hub** is the only public endpoint. It runs on one machine behind a
  single Cloudflare Tunnel, and provides:
  - the MCP connector for Claude;
  - the OAuth login (password plus authenticator code);
  - the approval pages;
  - a REST API for n8n and other automations.
- **csa-agent** runs on every server, including the hub machine. It dials
  **out** to the hub, so servers need no open ports, tunnel or public IP. Each
  agent enforces its own policy and keeps its own audit log.

## How actions are handled

| Tier | What | Behaviour |
|------|------|-----------|
| read | Built-in read-only commands (`df`, `ps`, `systemctl status`, `journalctl`, `docker ps`, …), reading non-sensitive files | Runs immediately |
| allowed | Built-in maintenance (`apt update`), an allow rule in `/etc/csa/policy.yaml`, or an "always allow" rule from an approval | Runs immediately |
| elevated | Everything else, including root shell scripts, file writes, installs and restarts | **Needs your approval** |
| denied | Deny rules and built-ins (`rm -rf /`, stopping the agent, reading the hub's secrets) | Never runs |

When an action needs approval, Claude shows you a link. You open it, enter
your authenticator code (or nothing, on a [remembered device](#remembered-devices))
and choose one of:
- **Approve**
- **Approve and always allow**, for this server, a tag or all servers. Next
  time that exact action runs without asking.
- **Deny**

Optionally, the hub also pushes approval requests to your phone through
[ntfy](https://ntfy.sh) or a webhook (n8n, Home Assistant).

Commands run through `run_command` without a shell, so
`systemctl restart nginx; rm -rf /` is just odd arguments to `systemctl`. It
can't sneak in a second command.

---

## Install

> **Full step-by-step guide: [INSTALL.md](INSTALL.md)**. It covers downloading the installer,
> the Cloudflare setup, saving credentials, verifying each step, upgrades and troubleshooting.

### 1. Create the Cloudflare Tunnel (once)

1. In the Cloudflare dashboard, go to **Zero Trust → Networks → Tunnels →
   Create a tunnel**. Choose **Cloudflared**, name it (e.g. `csa`) and copy
   the **token** from the install command it shows.
2. Under **Public Hostname**, add one:
   - **Subdomain/domain:** e.g. `agents.yourdomain.com`
   - **Service:** `HTTP` → `localhost:7420`
3. Do **not** put Cloudflare Access in front of this hostname. Claude
   couldn't get past an Access login screen, and the hub has its own login.

### 2. Install the hub (on the machine that will run the tunnel)

```bash
curl -fsSL https://raw.githubusercontent.com/cstone1983/Claude-server-agent/main/install.sh \
  | sudo bash -s -- hub --public-url https://agents.yourdomain.com --cloudflare-token <TUNNEL_TOKEN>
```

This:
- installs `csa-hub` and `csa-agent`;
- prints your **admin password** and an **authenticator QR code**. Scan it
  with Google Authenticator, 1Password, Authy or similar;
- starts the hub and installs `cloudflared` with your tunnel;
- enrolls the hub machine as a server tagged `hub`.

### 3. Connect Claude

1. In Claude, go to **Settings → Connectors → Add custom connector**.
2. Enter the URL `https://agents.yourdomain.com/mcp`.
3. Log in with the admin password and an authenticator code. You only do this once.

The connector works on web, desktop and mobile.

### 4. Add your other servers

On the hub:
```bash
sudo csa-hub join-token            # add --uses 5 to enroll several servers with one token
```
It prints a ready-made command. Run it on each server, for example:
```bash
curl -fsSL https://raw.githubusercontent.com/cstone1983/Claude-server-agent/main/install.sh \
  | sudo bash -s -- agent --hub https://agents.yourdomain.com --join <TOKEN> --name web01 --tags web,prod
```
The server appears in Claude right away (`list_servers`).

**Updates run only when you say so.** Every merge to `main` publishes a
release. The hub flags servers that are behind as **UPDATE AVAILABLE** in
`list_servers`. To update, tell Claude ("update all servers") or run
`sudo csa-update` on the machine. **Remove** with
`sudo bash install.sh uninstall [--purge]`.

> The installer downloads release binaries from GitHub Releases. If no
> release exists yet, it builds from source automatically: it fetches a
> temporary Go toolchain and needs about 1 minute. To publish a release, push
> a tag such as `v0.1.0`.

---

## Using it from Claude

Ask in plain language, for example:
- "What's the disk usage on all my servers?"
- "Why is nginx failing on web01? Check the logs."
- "Upgrade packages on tag:prod."

Tools Claude gets:

| Tool | What it does |
|------|--------------|
| `list_servers` | Servers, online status, tags, OS |
| `system_info` | OS, uptime, load, memory, disks, IPs, updates, failed units |
| `run_command` | Run an argv command (optionally as another user) |
| `run_shell` | Run a bash script; always needs approval unless the exact script is allowlisted |
| `inspect` | Run a read-only diagnostic script in a sandbox (user nobody + log groups, no network); never needs approval |
| `read_file` / `list_dir` | Read files and directories (sensitive files need approval) |
| `write_file` / `edit_file` | Change files; each change saves a `.csa-bak` backup |
| `service` | systemctl status/start/stop/restart/reload/enable/disable |
| `logs` | journalctl for the system or one unit, or tail a log file |
| `start_job` / `job_status` / `cancel_job` | Long-running commands in the background |
| `session_start` / `session_send` / `session_close` | Interactive terminal sessions for installers and menus that ask questions: Claude types answers and keys (arrows, Enter, Ctrl-C), reads the screen, and asks you when a choice is yours. Passwords sent with `secret` stay out of the audit log |
| `check_approval` | Finish an action once you've approved it |
| `request_rule` | Propose an allow rule; it applies only after you approve it on the dashboard |
| `update_server` | Check for, or (when you say so) install, a newer release |
| `policy_view` / `audit_log` | See a server's rules and history |
| `homebrain_image` | Show a Home Brain photo attachment to Claude as an image (runs `homebrain get` with a preview; read-only, one server at a time) |

Every tool takes `server`: a name, `tag:<tag>` or `all`.

### Tablets

An Android tablet can join the same hub with the Tablet Control app, which speaks the agents'
protocol: it dials out, signs in with its own key and decides on the tablet itself what needs
approval. It carries the tag `tablet`, set when it joins and fixed from then on.

| Tool | What it does |
|------|--------------|
| `tablet_status` | Android, battery, what is in front, its apps and which have an update waiting |
| `tablet_app` | Update or open an app at once; install a new one with approval (or an allow rule); uninstall with approval every time¹ |
| `tablet_device` | Wake the screen or restart at once (a second restart within 30 minutes asks); brightness, volume, screen timeout and the app's settings with approval (or an allow rule); give up management with approval every time¹ |
| `tablet_shell` | A command in the background with the rights of `adb shell`, with approval every time¹ |
| `tablet_screen` | A picture of the screen, and its texts and buttons |
| `tablet_touch` | Tap, swipe and type for 15 minutes, with approval every time¹ |

¹ No "always allow" rule can cover it. Hands-off mode does while it is on.

- Of the server tools only `system_info`, `policy_view` and `audit_log` work on a tablet, and only by
  name or tag: `all` still means every server. The tablet tools never reach a server.
- Allow rules keep to their kind: one made on a tablet's approval never applies to a server, also with
  the scope "all servers", and the other way round. A tablet's wording for a rule is only used when it
  names tablet actions in plain words.
- Hands-off mode covers everything on a tablet, also touching, uninstalling, giving up management and a second
  restart, without a code. The audit log has each as `approval_auto_granted`, or as `approval_granted` with
  `"via":"auto-approve"` when it was already waiting as the mode was switched on. One of those four that hadn't run
  when the mode ended asks again.

## Approvals dashboard and allow rules

Open `https://<your-hub>/approvals` and log in with the admin password and an
authenticator code. You stay logged in for 24 hours, even across hub restarts
(change with `dashboard_session_hours` in `hub.yaml`).

### Remembered devices

Tick **Remember this device** when you log in (or when you approve one action
with a code). That browser then stays logged in and approves without a code.
Its cookie lasts about 400 days and renews every time you use it, so a device
you use stays remembered. Exceptions:

- Requests that need their own OK every time (rebooting a Proxmox host) still
  need a current authenticator code, on the approval page and the dashboard.
  Hands-off mode approves those of tablets, never those of servers.
- **Rename** a device there (e.g. "Chris's phone"); the detected browser and
  system stay shown underneath.
- **Forget** a device in the *Remembered devices* list on the approvals page.
  Logging out forgets the browser you log out on, and
  `sudo csa-hub revoke-sessions` forgets every device and ends every login.

- **Approvals:** every pending action on one page, grouped by command across
  servers, with checkboxes. The buttons are **Approve + always allow** (on all
  servers, or only where each was requested), **Approve once** and **Deny**.
- **Recent decisions:** the last 15 decided actions. Each row shows whether an
  allow rule covers it now: **Always allow** turns a past action into a rule
  (on that server, a tag, or all servers), and **Revoke** deletes the rule so
  the action needs approval again. Actions that need their own OK every time
  can't be always-allowed.
- **Activity** (`/activity`): the same **Always allow** / **Revoke** column
  for every logged action, for the hub's events and each server's own log.
  It reads the hub's audit log, so it keeps working after hub restarts.
  Actions requested before v0.1.28 have no recorded rule and show no button.
- **Allow rules** (`/rules`): type a command such as `systemctl restart nginx`,
  optionally allow extra arguments, pick servers and click Add. It also lists
  every rule with a Remove button.
- **Claude can propose rules** with `request_rule`, e.g. "whitelist
  `docker compose pull` on all servers". The proposal appears on the
  approvals page and does nothing until you approve it.

## Policy (`/etc/csa/policy.yaml` on each server)

```yaml
allow:
  - id: restart-web
    argv: ["systemctl", "restart|reload", "nginx|php8.3-fpm"]
  - id: app-compose
    argv: ["docker", "compose", "-f", "/srv/app/compose.yml", "**"]
  - id: deploy-as-user
    argv: ["git", "-C", "/srv/app", "pull"]
    as: deploy
  - id: app-config
    write_paths: ["/srv/app/config/**"]
deny:
  - argv: ["reboot", "**"]
sensitive_paths: ["/srv/app/secrets/**"]
```

Pattern syntax for each argv element:

| Pattern | Matches |
|---------|---------|
| `a\|b` | Any of the alternatives |
| `*` | Any single argument (glob) |
| `=literal` | Exactly that text |
| `**` | Any remaining arguments (last element only) |

Useful commands on each server:
- `sudo csa-agent check -- <command>`: shows which tier a command falls into.
- `systemctl reload csa-agent`: applies your policy edits.
- `sudo csa-agent audit`: shows the server's audit log.

The hub can **add** allow rules ("always allow"), but it can never change
your local `policy.yaml` or override its deny rules. To ignore hub rules on a
server, set `accept_hub_rules: false` in that server's `policy.yaml`.

## n8n and automations

```bash
sudo csa-hub token create n8n --scope read                  # read-only
sudo csa-hub token create deploy-bot --scope full --servers tag:web
```

From n8n, use an **HTTP Request** node:
- `POST https://agents.yourdomain.com/api/v1/tools/run_command`
- Header: `Authorization: Bearer <token>`
- Body: `{"server": "web01", "argv": ["systemctl", "is-active", "nginx"]}`

Other endpoints: `GET /api/v1/servers`, `GET /api/v1/tools` (schemas) and
`GET /api/v1/approvals/<id>`.

For approval notifications, add one of these to `/etc/csa-hub/hub.yaml`, then
run `systemctl restart csa-hub`:
```yaml
notify:
  ntfy_url: https://ntfy.sh/<a-long-random-topic>
  webhook_url: https://n8n.yourdomain.com/webhook/csa-approvals
```

### Telegram approvals and alerts

```yaml
notify:
  telegram:
    bot_token_file: /etc/csa-hub/telegram.token   # root/csa-hub only, mode 600
    chat_id: 123456789                            # your private chat with the bot
    buttons: true    # Approve / Deny / Always buttons (approve without the code)
alerts:
  enabled: true
  offline_after_min: 5
  disk_pct: 90
  ignore_servers: [jessy-desktop]          # e.g. desktops that sleep
  ignore_units: []
  checks:                                   # optional, must be read-only or allowlisted
    - {name: proxmox-report, server: Proxmox, argv: [/usr/local/sbin/health-report], every: 6h, timeout_sec: 300}
```
- Buttons only appear on ordinary action approvals. Anything that needs its own OK every
  time (Proxmox reboots, other ask-always actions) and Claude's requests for new rules only get
  an **Open** link to the approval page, which asks for the code. Presses from any other
  Telegram account are refused and logged. Hands-off mode is unchanged: what it approves is not
  sent to Telegram at all.
- The hub fetches button presses itself (long polling), so the bot must not have a webhook set
  (`getWebhookInfo` shows an empty url).
- Alerts: one message when a problem starts (server offline, disk at `disk_pct`, a failed systemd
  unit, a check that exits non-zero or prints a line starting with `ALERT`) and one when it clears.
  A check that would need approval is reported as not allowlisted; it never asks for approval.
- With a standby hub, only the hub that is serving sends alerts and reads button presses.
- **Hands-off control bar**: send the bot anything (e.g. /start) and it shows a persistent button bar
  at the bottom of the chat: `Hands-off 1h` · `4h` · `8h`, `☐ Include Proxmox` (a one-use tick box;
  Proxmox reboots still always need their own OK) and `Status` (hands-off state + waiting approvals).
  While hands-off is on the bar shows `⏹ Stop hands-off (until hh:mm)`. It follows changes made on the
  dashboard and posts "Hands-off ended" when it runs out. Only your own chat is obeyed.

## Hub admin CLI (run as root on the hub)

```
csa-hub servers | rename <server> <new-name> | tag <server> <tags> | remove-server <server>
csa-hub join-token [--ttl 60] [--uses 1] [--tags a,b]
csa-hub approvals | approve <id> [--always --scope server|tag:x|all] | deny <id>
csa-hub rules | rule-delete <id>
csa-hub token create|list|revoke
csa-hub sessions | revoke-sessions          # log out every Claude connector, dashboard login and remembered device
csa-hub set-password | reset-totp
csa-hub call <tool> '<json>'                # e.g. csa-hub call list_servers
```

## Security notes

- **Exposure:** only the hub is reachable from the internet, and only through
  the tunnel. It listens on `127.0.0.1:7420`.
- **Claude's login:** OAuth 2.1 with PKCE. The login needs the admin password
  *and* an authenticator code, and failed attempts are rate-limited.
- **Dashboard cookies:** HttpOnly, Secure on https, SameSite=Lax (so links
  opened from the Claude app arrive logged in). Every form post is checked as
  same-origin, so another site cannot submit approvals. A remembered device
  is a long-lived cookie that the hub stores only as a hash; anyone who copied
  it could approve ordinary requests from that browser profile, so forget a
  device you lose.
- **Connector registration:** only redirect URLs on `claude.ai`/`claude.com`
  (and localhost, for Claude Code) can register. Change this with
  `allowed_redirect_hosts` in `hub.yaml`.
- **Secrets on the hub:** tokens are stored only as hashes. The hub service
  runs as an unprivileged, sandboxed `csa-hub` user.
- **Agent authentication:** each agent has an Ed25519 key, created when it
  enrolls. Join tokens are single-use and expire.
- **Agents run as root.** Anything you approve can do anything on that
  server, so read approval requests before approving. Approving a root shell
  on the **hub machine** gives full control of the hub too.
- **Audit logs:** `/var/log/csa/audit.jsonl` on every server, and
  `/var/log/csa-hub/audit.jsonl` on the hub.

## Development

```bash
go test -race ./...                          # includes an end-to-end test: OAuth → MCP → approval → rule
go build ./cmd/csa-hub ./cmd/csa-agent
```

The design notes are in [PLAN.md](PLAN.md).
