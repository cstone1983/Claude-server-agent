#!/usr/bin/env bash
# Claude Server Agent installer.
#
#   Hub (once, on the machine that runs the Cloudflare Tunnel; also installs an agent for itself):
#     curl -fsSL https://raw.githubusercontent.com/cstone1983/Claude-server-agent/main/install.sh \
#       | sudo bash -s -- hub --public-url https://agents.example.com --cloudflare-token <tunnel-token>
#
#   Each other server:
#     curl -fsSL https://raw.githubusercontent.com/cstone1983/Claude-server-agent/main/install.sh \
#       | sudo bash -s -- agent --hub https://agents.example.com --join <token> [--name web01] [--tags web,prod]
#
#   Upgrade: re-run the same command (a join token is only needed the first time).
#   Update:  sudo csa-update [--check]   (or ask Claude: it sees "update available" in list_servers)
#   Remove:  sudo bash install.sh uninstall [--purge]
set -euo pipefail

REPO="cstone1983/Claude-server-agent"
BIN_DIR="/usr/local/bin"
GO_VERSION="1.26.0"

say()  { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
warn() { printf '\033[1;33mwarning:\033[0m %s\n' "$*" >&2; }
die()  { printf '\033[1;31merror:\033[0m %s\n' "$*" >&2; exit 1; }

usage() {
  sed -n '2,/^[^#]/p' "$0" 2>/dev/null | grep '^#' | sed 's/^# \{0,1\}//' || true
  cat <<'EOF'
Options:
  hub    --public-url URL [--cloudflare-token TOKEN] [--listen ADDR:PORT] [--name NAME] [--tags a,b] [--no-local-agent]
         --listen 0.0.0.0:7420 when cloudflared runs on a different machine (default 127.0.0.1:7420)
  agent  --hub URL [--join TOKEN] [--name NAME] [--tags a,b] [--replace]
         Without --name, the installer asks for a friendly name and tags.
  common [--version vX.Y.Z] [--from-source] [--ref BRANCH]
  update [--check] [--force]      install the latest GitHub release if it is newer (what csa-update runs)
  Updates never run on their own: run sudo csa-update, or let Claude run update_server when you approve.
  uninstall [--purge]
  proxmox-policy [--last-vms "102 105"]
                                  rewrite /etc/csa/policy.yaml with the current Proxmox careful-mode
                                  policy (the old file is kept as a timestamped backup) and install
                                  pve-safe-reboot; --last-vms sets the VMs it shuts down last
                                  (e.g. the VM that runs the hub)
EOF
}

MODE="${1:-}"; shift || true
LAST_VMS="" PUBLIC_URL="" LISTEN="" CF_TOKEN="" HUB_URL="" JOIN="" NAME="" TAGS="" VERSION="latest" FROM_SOURCE=0 REF="main" LOCAL_AGENT=1 PURGE=0 REPLACE=0 CHECK_ONLY=0 FORCE=0 NO_SOURCE_FALLBACK=0 QUIET=0
while [ $# -gt 0 ]; do
  case "$1" in
    --public-url) PUBLIC_URL="${2:?}"; shift 2 ;;
    --cloudflare-token) CF_TOKEN="${2:?}"; shift 2 ;;
    --listen) LISTEN="${2:?}"; shift 2 ;;
    --hub) HUB_URL="${2:?}"; shift 2 ;;
    --join) JOIN="${2:?}"; shift 2 ;;
    --name) NAME="${2:?}"; shift 2 ;;
    --tags) TAGS="${2:?}"; shift 2 ;;
    --version) VERSION="${2:?}"; shift 2 ;;
    --from-source) FROM_SOURCE=1; shift ;;
    --ref) REF="${2:?}"; shift 2 ;;
    --no-local-agent) LOCAL_AGENT=0; shift ;;
    --purge) PURGE=1; shift ;;
    --replace) REPLACE=1; shift ;;
    --last-vms) LAST_VMS="${2:?}"; shift 2 ;;
    --check) CHECK_ONLY=1; shift ;;
    --force) FORCE=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown option: $1 (see --help)" ;;
  esac
done

need_root() { [ "$(id -u)" -eq 0 ] || die "run as root (sudo)"; }

check_os() {
  [ "$(uname -s)" = "Linux" ] || die "Linux only"
  if [ -r /etc/os-release ]; then
    # Read it in a subshell: os-release defines NAME and VERSION, which would
    # overwrite this script's --name and --version settings.
    local os_id os_name
    # shellcheck source=/dev/null
    os_id="$(. /etc/os-release; echo "${ID:-}${ID_LIKE:-}")"
    # shellcheck source=/dev/null
    os_name="$(. /etc/os-release; echo "${PRETTY_NAME:-unknown}")"
    case "$os_id" in
      *ubuntu*|*debian*) ;;
      *) warn "untested distribution $os_name; continuing" ;;
    esac
  fi
  command -v systemctl >/dev/null || die "systemd is required"
  command -v curl >/dev/null || { apt-get update -qq || true; apt-get install -y -qq curl ca-certificates; }
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64) ARCH=amd64; GO_ARCH=amd64; CF_ARCH=amd64 ;;
    aarch64|arm64) ARCH=arm64; GO_ARCH=arm64; CF_ARCH=arm64 ;;
    # 32-bit ARM (Pi Zero/1 = armv6l, 32-bit OS on Pi 2/3/4 = armv7l): one ARMv6 build runs on both
    armv6l|armv7l|armv8l|armhf|arm) ARCH=armv6; GO_ARCH=armv6l; CF_ARCH=arm ;;
    *) die "unsupported CPU architecture $(uname -m)" ;;
  esac
}

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

download_release() {
  local base
  if [ "$VERSION" = "latest" ]; then
    base="https://github.com/$REPO/releases/latest/download"
  else
    base="https://github.com/$REPO/releases/download/$VERSION"
  fi
  local tarball="csa_linux_${ARCH}.tar.gz"
  say "Downloading $tarball ($VERSION)"
  curl -fsSL -o "$TMP/$tarball" "$base/$tarball" || return 1
  curl -fsSL -o "$TMP/checksums.txt" "$base/checksums.txt" || return 1
  (cd "$TMP" && grep " $tarball\$" checksums.txt | sha256sum -c --quiet -) || die "checksum mismatch for $tarball"
  tar -xzf "$TMP/$tarball" -C "$TMP"
}

build_from_source() {
  say "Building from source ($REF)"
  command -v git >/dev/null || { apt-get update -qq || true; apt-get install -y -qq git; }
  local gobin
  if command -v go >/dev/null && go version | grep -Eq 'go1\.(2[6-9]|[3-9][0-9])'; then
    gobin="$(command -v go)"
  else
    say "Fetching Go $GO_VERSION toolchain (temporary)"
    curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${GO_ARCH}.tar.gz" | tar -xz -C "$TMP"
    gobin="$TMP/go/bin/go"
  fi
  git clone -q --depth 1 --branch "$REF" "https://github.com/$REPO.git" "$TMP/src" \
    || die "could not download the source (branch '$REF') from github.com/$REPO; pass --ref <branch> if main does not exist yet"
  local ver; ver="$(cd "$TMP/src" && git describe --tags --always 2>/dev/null || echo source)"
  (cd "$TMP/src" && GOFLAGS=-trimpath CGO_ENABLED=0 GOCACHE="$TMP/gocache" GOPATH="$TMP/gopath" "$gobin" build \
     -ldflags "-s -w -X github.com/cstone1983/Claude-server-agent/internal/version.Version=$ver" -o "$TMP" ./cmd/csa-hub ./cmd/csa-agent)
}

fetch_binaries() {
  detect_arch
  if [ "$FROM_SOURCE" -eq 1 ]; then
    build_from_source
  elif ! download_release; then
    [ "$NO_SOURCE_FALLBACK" -eq 0 ] || die "could not download release $VERSION"
    warn "no release download available; building from source instead"
    build_from_source
  fi
  [ -x "$TMP/csa-agent" ] || die "csa-agent binary missing"
}

install_bin() {
  install -m 0755 "$TMP/$1" "$BIN_DIR/$1.new" && mv -f "$BIN_DIR/$1.new" "$BIN_DIR/$1"
  say "Installed $BIN_DIR/$1 ($("$BIN_DIR/$1" version))"
}

is_proxmox() { [ -d /etc/pve ] || command -v pveversion >/dev/null 2>&1; }

# On a Proxmox VE host the installer writes a careful-mode policy: reads and
# backup work run freely, every other change needs approval (approving with
# "always allow" for this server whitelists it), and the built-in allow list
# (apt upgrade) is off. The hub also skips "all servers" rules for servers
# tagged proxmox. This file lives only on the host: the hub cannot change it.
write_proxmox_policy() {
  cat > /etc/csa/policy.yaml <<'PVE'
# Claude Server Agent: local policy for a PROXMOX VE HOST (careful mode).
#
# - Read-only commands run without asking, so Claude can check before and
#   after every change.
# - Backup work runs freely: running backups (vzdump) and creating or editing
#   backup jobs. Deleting jobs or pruning backups still asks.
# - Any other change needs your approval. "Approve + always allow" for this
#   server (or tag:proxmox) whitelists it from then on.
# - Rules approved for ALL servers are not applied here (keep the tag
#   "proxmox" on this server), and apt upgrade is not automatic.
# - Rebooting the host always needs its own approval, on its own (ask_always),
#   and scripts that contain a reboot are refused. Use pve-safe-reboot: it shuts
#   the VMs down cleanly one by one (the "last" VMs, e.g. the hub, last) and
#   only then reboots. "pve-safe-reboot --dry-run" shows the plan.
# - Shutting the host down is never allowed: do that yourself.
# - Nothing else is blocked outright. To block something permanently, add e.g.:
#     deny:
#       - argv: ["qm|pct", "destroy", "**"]
#
# Check a command:  csa-agent check -- qm list
# After editing:    systemctl reload csa-agent

disable_builtin_allow: true

read:
  - id: pve-qm-read
    argv: ["qm", "list|status|config|pending|listsnapshot", "**"]
  - id: pve-pct-read
    argv: ["pct", "list|status|config|pending|listsnapshot|df", "**"]
  - id: pve-storage-read
    argv: ["pvesm", "status|list", "**"]
  - id: pve-api-read
    argv: ["pvesh", "get|ls", "**"]
  - id: pve-version
    argv: ["pveversion", "**"]
  - id: pve-tasks
    argv: ["pvenode", "task", "list|log|status", "**"]
  - id: pve-zfs-read
    argv: ["zpool|zfs", "list|status", "**"]
  - id: pve-lvm-read
    argv: ["lvs|vgs|pvs", "**"]
  - id: pve-safe-reboot-plan
    argv: ["pve-safe-reboot", "--dry-run"]

allow:
  - id: pve-backup-run
    argv: ["vzdump", "**"]
  - id: pve-backup-jobs
    argv: ["pvesh", "create|set", "/cluster/backup|/cluster/backup/*", "**"]

# Rebooting the host takes every VM down. It always needs its own approval,
# on its own: never bundled, never "always allowed".
ask_always:
  - id: pve-safe-reboot
    argv: ["pve-safe-reboot", "**"]
    not_args: ["--dry-run"]
  - id: pve-host-reboot
    argv: ["reboot", "**"]
  - id: pve-host-reboot-shutdown-r
    argv: ["shutdown", "**"]
    any_arg: ["-r", "--reboot"]
  - id: pve-host-reboot-systemctl
    argv: ["systemctl", "reboot|soft-reboot|kexec", "**"]

deny:
  # Never shut the host down: the owner does that by hand. (shutdown -r, a
  # reboot, and shutdown -c, cancelling one, are still possible.)
  - id: pve-no-poweroff
    argv: ["poweroff|halt", "**"]
  - id: pve-no-shutdown
    argv: ["shutdown", "**"]
    not_args: ["-r", "--reboot", "-c"]
  - id: pve-no-systemctl-poweroff
    argv: ["systemctl", "poweroff|halt", "**"]
  # A reboot must be requested as its own command, not inside a script.
  - {id: pve-no-power-in-scripts-reboot, shell: "reboot"}
  - {id: pve-no-power-in-scripts-shutdown, shell: "shutdown"}
  - {id: pve-no-power-in-scripts-poweroff, shell: "poweroff"}

sensitive_paths: ["/etc/pve/priv/**", "/etc/pve/**/*.key", "/etc/pve/**/*.pem", "/root/.config/rclone/**"]
PVE
  chmod 0644 /etc/csa/policy.yaml
  say "Proxmox VE detected: careful-mode policy installed (see /etc/csa/policy.yaml)"
}

# pve-safe-reboot: shut every running VM down cleanly, one at a time (the VMs
# in LAST_VMIDS, e.g. the one running the hub, last), and only then reboot.
# If a VM does not stop in time, it aborts and the host is NOT rebooted.
install_pve_safe_reboot() {
  cat > /usr/local/sbin/pve-safe-reboot <<'SAFE'
#!/bin/bash
# pve-safe-reboot [--dry-run]
# Shuts down every running VM cleanly, one at a time (VMs listed in
# LAST_VMIDS in /etc/pve-safe-reboot.conf go last), then reboots the host.
# If a VM does not stop within TIMEOUT seconds it stops there and does NOT
# reboot. Log: /var/log/pve-safe-reboot.log
set -u
CONF=/etc/pve-safe-reboot.conf
LOG=/var/log/pve-safe-reboot.log
STATE=/var/lib/pve-safe-reboot.last-running
TIMEOUT=180
LAST_VMIDS=""
# shellcheck source=/dev/null
[ -r "$CONF" ] && . "$CONF"

running_vms() { qm list | awk 'NR > 1 && $3 == "running" { print $1 }'; }
name_of() { qm config "$1" | sed -n 's/^name: //p'; }
onboot_of() { if qm config "$1" | grep -q '^onboot: 1'; then echo yes; else echo NO; fi; }

ORDER=()
build_plan() {
  local first=() last=() id want
  for id in $(running_vms); do
    if [[ " $LAST_VMIDS " == *" $id "* ]]; then continue; fi
    first+=("$id")
  done
  for want in $LAST_VMIDS; do
    for id in $(running_vms); do [ "$id" = "$want" ] && last+=("$id"); done
  done
  ORDER=("${first[@]}" "${last[@]}")
}

blockers() {
  if pgrep -x vzdump >/dev/null; then echo "a backup (vzdump) is running"; fi
}

build_plan
if [ "${1:-}" = "--dry-run" ]; then
  echo "Plan (nothing is done now): shut down these running VMs in this order, then reboot the host."
  echo "Each VM gets up to ${TIMEOUT}s to stop; if one does not stop, the reboot is cancelled."
  n=1
  for id in "${ORDER[@]}"; do
    printf '  %d. VM %s  %-20s start at boot: %s\n' "$n" "$id" "$(name_of "$id")" "$(onboot_of "$id")"
    n=$((n + 1))
  done
  [ ${#ORDER[@]} -eq 0 ] && echo "  (no VMs are running)"
  echo "Shut down last: ${LAST_VMIDS:-<none set>}"
  b=$(blockers); [ -n "$b" ] && echo "BLOCKED right now: $b"
  exit 0
fi

if [ -z "${INVOCATION_ID:-}" ]; then
  # Run detached from whoever called us, so losing the connection (e.g. when
  # the VM that runs the hub stops) does not interrupt it.
  b=$(blockers); if [ -n "$b" ]; then echo "Not starting: $b." >&2; exit 1; fi
  systemd-run --unit="pve-safe-reboot-$(date +%s)" --collect --quiet /usr/local/sbin/pve-safe-reboot || exit 1
  echo "Safe reboot started: ${#ORDER[@]} VM(s) will be shut down one by one, then the host reboots."
  echo "Progress: $LOG"
  exit 0
fi

log() { echo "$(date '+%F %T') $*" >> "$LOG"; }
log "=== safe reboot started; order: ${ORDER[*]:-none} ==="
printf '%s\n' "${ORDER[@]}" > "$STATE"
for id in "${ORDER[@]}"; do
  log "Shutting down VM $id ($(name_of "$id"))..."
  if qm shutdown "$id" --timeout "$TIMEOUT" >> "$LOG" 2>&1 && qm status "$id" | grep -q 'status: stopped'; then
    log "VM $id stopped cleanly."
  else
    log "ERROR: VM $id did not stop within ${TIMEOUT}s. CANCELLED: the host was NOT rebooted. Already stopped: see above."
    exit 1
  fi
done
log "All VMs stopped. Rebooting the host now."
sync
systemctl reboot
SAFE
  chmod 0755 /usr/local/sbin/pve-safe-reboot
  if [ -n "$LAST_VMS" ]; then
    printf 'LAST_VMIDS="%s"\n' "$LAST_VMS" > /etc/pve-safe-reboot.conf
  elif [ ! -f /etc/pve-safe-reboot.conf ]; then
    printf '%s\n' '# VM IDs to shut down last, e.g. the VM that runs the Claude Server Agent hub:' 'LAST_VMIDS=""' > /etc/pve-safe-reboot.conf
  fi
  say "Installed pve-safe-reboot ($(grep '^LAST_VMIDS' /etc/pve-safe-reboot.conf))"
}

write_default_policy() {
  [ -f /etc/csa/policy.yaml ] && return 0
  mkdir -p /etc/csa && chmod 0755 /etc/csa
  if is_proxmox; then write_proxmox_policy; install_pve_safe_reboot; return 0; fi
  cat > /etc/csa/policy.yaml <<'EOF'
# Claude Server Agent — local policy for this server.
#
# Tiers:
#   read      built-in read-only commands (df, ps, systemctl status, journalctl, ...) run freely
#   allowed   anything matching an "allow" rule below runs freely
#   elevated  everything else needs your approval (link + authenticator code)
#   denied    "deny" rules can never run, even with approval
#
# Rules match the command's argv element by element:
#   "restart|reload"  any of the alternatives      "*"   any single argument (glob)
#   "=lit*ral"        exact literal                "**"  (last element) any remaining arguments
# "as" is the user the command runs as ("" = root, "*" = any).
#
# Check a command:  csa-agent check -- systemctl restart nginx
# After editing:    systemctl reload csa-agent
#
# "Approve + always allow" rules from the hub are kept separately in
# /var/lib/csa/hub-rules.yaml. Set accept_hub_rules: false to ignore them.

allow: []
#  - id: restart-web
#    argv: ["systemctl", "restart|reload", "nginx|php8.3-fpm"]
#  - id: apt-refresh
#    argv: ["apt-get", "update"]
#  - id: app-compose
#    argv: ["docker", "compose", "-f", "/srv/app/compose.yml", "**"]
#  - id: app-config
#    write_paths: ["/srv/app/config/**"]
#  - id: nightly-script
#    shell: "/usr/local/bin/backup.sh && echo done"

deny: []
#  - id: no-reboot
#    argv: ["reboot", "**"]
#  - id: no-db-files
#    write_paths: ["/var/lib/postgresql/**"]

# Extra paths whose reads need approval (keys, .env, /etc/shadow, ... are built in).
sensitive_paths: []

# accept_hub_rules: true
EOF
  chmod 0644 /etc/csa/policy.yaml
}

write_agent_unit() {
  cat > /etc/systemd/system/csa-agent.service <<'EOF'
[Unit]
Description=Claude Server Agent (connects this server to the csa hub)
Documentation=https://github.com/cstone1983/Claude-server-agent
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/csa-agent run
ExecReload=/bin/kill -HUP $MAINPID
Restart=always
RestartSec=5
# Background jobs (e.g. upgrades) keep running if the agent itself restarts.
KillMode=process
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
EOF
  mkdir -p /var/lib/csa /var/log/csa
  chmod 0700 /var/lib/csa
  chmod 0750 /var/log/csa
}

write_hub_unit() {
  id csa-hub >/dev/null 2>&1 || useradd --system --home-dir /var/lib/csa-hub --shell /usr/sbin/nologin csa-hub
  cat > /etc/systemd/system/csa-hub.service <<'EOF'
[Unit]
Description=Claude Server Agent hub (MCP connector endpoint)
Documentation=https://github.com/cstone1983/Claude-server-agent
After=network-online.target
Wants=network-online.target

[Service]
User=csa-hub
Group=csa-hub
ExecStart=/usr/local/bin/csa-hub serve
Restart=always
RestartSec=5
RuntimeDirectory=csa-hub
RuntimeDirectoryMode=0700
StateDirectory=csa-hub
StateDirectoryMode=0700
LogsDirectory=csa-hub
LogsDirectoryMode=0750
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
LockPersonality=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
CapabilityBoundingSet=
AmbientCapabilities=

[Install]
WantedBy=multi-user.target
EOF
}

wait_for_hub() {
  for _ in $(seq 1 30); do
    curl -fsS -o /dev/null http://127.0.0.1:7420/healthz 2>/dev/null && return 0
    sleep 1
  done
  journalctl -u csa-hub -n 30 --no-pager >&2 || true
  die "hub did not start"
}

install_cloudflared() {
  if ! command -v cloudflared >/dev/null; then
    say "Installing cloudflared"
    curl -fsSL -o "$TMP/cloudflared.deb" "https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-${CF_ARCH}.deb"
    dpkg -i "$TMP/cloudflared.deb" >/dev/null
  fi
  if systemctl list-unit-files cloudflared.service >/dev/null 2>&1 && systemctl is-enabled cloudflared >/dev/null 2>&1; then
    say "cloudflared service already installed; leaving it as is"
  else
    say "Registering the Cloudflare Tunnel"
    cloudflared service install "$CF_TOKEN"
  fi
}

# can_ask: true when a person is at a terminal (also works with curl | sudo bash,
# where stdin is the script, by reading from /dev/tty).
can_ask() { { : </dev/tty >/dev/tty; } 2>/dev/null; }

# ask "question" "default" -> prints the answer (or the default).
# drain_tty discards anything already typed or pasted (e.g. the extra line
# break from pasting a multi-line command), so it can't answer a prompt.
drain_tty() {
  while IFS= read -r -t 0.3 -n 4096 _ </dev/tty 2>/dev/null; do :; done
}

ask() {
  local q="$1" def="$2" ans=""
  if can_ask; then
    drain_tty
    if [ -n "$def" ]; then printf '%s [%s]: ' "$q" "$def" >/dev/tty; else printf '%s: ' "$q" >/dev/tty; fi
    IFS= read -r ans </dev/tty || ans=""
  fi
  printf '%s' "${ans:-$def}"
}

valid_name() { printf '%s' "$1" | grep -Eq '^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$'; }

current_agent_name() { { sed -n 's/^name: *//p' /etc/csa/agent.yaml 2>/dev/null || true; } | tr -d '"'; }

# generic_name: names that say nothing about the machine (many VM images use
# them as hostnames), so they are never accepted as a server name.
generic_name() {
  case "$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')" in
    ""|ubuntu|ubuntu-server|localhost|localhost.localdomain|debian|linux|server|host|vm|default) return 0 ;;
  esac
  return 1
}

# machine_name: the kernel's hostname (short form). Unlike `hostname -s`, this
# never does a DNS lookup, which on some VMs returns a shared name like "Ubuntu".
machine_name() { uname -n | cut -d. -f1; }

enroll_agent() {
  local hub="$1" name="$NAME" tags="$TAGS" out
  if [ -n "$name" ] && generic_name "$name"; then
    warn "'$name' is too generic to tell servers apart; ignoring --name"
    name=""
  fi
  if [ -n "$name" ]; then
    say "Using server name '$name' (from --name)"
  fi
  if [ -z "$name" ]; then
    local def; def="$(current_agent_name)"; generic_name "$def" && def="$(machine_name)"
    generic_name "$def" && def=""
    if ! can_ask; then
      [ -n "$def" ] || die "no usable server name: pass --name <friendly-name> (generic names like 'Ubuntu' are not allowed)"
      say "No terminal to ask on; using '$def' as the server name (rename later with: sudo csa-hub rename)"
      name="$def"
    else
      printf '\n\033[1;32m===== Last step: name this server =====\033[0m\n' >/dev/tty
      if [ -n "$def" ]; then
        printf 'This is how you and Claude will refer to it. Press Enter to use "%s".\n' "$def" >/dev/tty
      else
        printf 'This is how you and Claude will refer to it (e.g. plex, web01, jessy-desktop).\n' >/dev/tty
      fi
      while :; do
        name="$(ask "Friendly name" "$def")"
        if [ -z "$name" ]; then
          warn "please type a name"
        elif generic_name "$name"; then
          warn "'$name' is too generic; pick a name that identifies this machine"
        else
          break
        fi
      done
      if [ -z "$TAGS" ]; then
        tags="$(ask "Tags, comma-separated (optional, e.g. web,prod; Enter to skip)" "")"
      fi
    fi
    say "Server name: $name${tags:+ (tags: $tags)}"
  fi
  while :; do
    until valid_name "$name"; do
      can_ask || die "invalid server name '$name' (letters, digits, . _ -; max 63)"
      warn "'$name' is not a valid name (letters, digits, . _ -; max 63)"
      name="$(ask "Friendly name for this server" "")"
    done
    if generic_name "$name"; then
      can_ask || die "'$name' is too generic; pass --name <friendly-name>"
      warn "'$name' is too generic"
      name="$(ask "Friendly name for this server" "")"
      continue
    fi
    local args=(--hub "$hub" --join "$JOIN" --name "$name")
    [ -n "$tags" ] && args+=(--tags "$tags")
    # Re-enrolling this same machine under its current name replaces its old entry.
    if [ "$REPLACE" -eq 1 ] || { agent_enrolled && [ "$(current_agent_name)" = "$name" ]; }; then
      args+=(--replace)
    fi
    if out="$("$BIN_DIR/csa-agent" enroll "${args[@]}" 2>&1)"; then
      echo "$out"
      return 0
    fi
    if printf '%s' "$out" | grep -q "already exists" && can_ask; then
      warn "a server named '$name' is already on the hub"
      name="$(ask "Pick a different name (or re-run with --replace to replace it)" "")"
      continue
    fi
    die "$out"
  done
}

agent_enrolled() { [ -f /etc/csa/agent.yaml ] && grep -q '^agent_id: .\+' /etc/csa/agent.yaml; }

start_agent() {
  systemctl daemon-reload
  systemctl enable --quiet csa-agent
  systemctl restart csa-agent
  sleep 2
  if systemctl is-active --quiet csa-agent; then
    say "csa-agent is running"
  else
    journalctl -u csa-agent -n 30 --no-pager >&2 || true
    die "csa-agent failed to start"
  fi
}

do_hub() {
  case "${LISTEN:-}" in
    ""|127.0.0.1:7420|0.0.0.0:7420) ;;
    *) die "--listen must be 127.0.0.1:7420 (cloudflared on this machine) or 0.0.0.0:7420 (cloudflared elsewhere)" ;;
  esac
  [ -n "$PUBLIC_URL" ] || [ -f /etc/csa-hub/hub.yaml ] || die "--public-url is required (e.g. https://agents.example.com)"
  fetch_binaries
  [ -x "$TMP/csa-hub" ] || die "csa-hub binary missing"
  install_bin csa-hub
  install_bin csa-agent
  write_hub_unit

  local first=0
  if [ ! -f /etc/csa-hub/hub.yaml ]; then
    first=1
    mkdir -p /etc/csa-hub
    echo
    local pw="" pw2=""
    if can_ask; then
      while :; do
        printf 'Choose an admin password (at least 10 characters; Enter to generate one): ' >/dev/tty
        IFS= read -rs pw </dev/tty || pw=""; echo >/dev/tty
        [ -z "$pw" ] && break
        if [ "${#pw}" -lt 10 ]; then warn "too short"; continue; fi
        printf 'Repeat it: ' >/dev/tty
        IFS= read -rs pw2 </dev/tty || pw2=""; echo >/dev/tty
        [ "$pw" = "$pw2" ] && break
        warn "they don't match"
      done
    fi
    CSA_ADMIN_PASSWORD="$pw" "$BIN_DIR/csa-hub" init --public-url "$PUBLIC_URL" --listen "${LISTEN:-127.0.0.1:7420}"
    echo
  elif [ -n "$LISTEN" ]; then
    sed -i "s/^listen: .*/listen: $LISTEN/" /etc/csa-hub/hub.yaml
  fi
  chown -R csa-hub:csa-hub /etc/csa-hub
  chmod 0700 /etc/csa-hub
  chmod 0600 /etc/csa-hub/hub.yaml
  PUBLIC_URL="$(sed -n 's/^public_url: *//p' /etc/csa-hub/hub.yaml | tr -d '"')"

  systemctl daemon-reload
  systemctl enable --quiet csa-hub
  systemctl restart csa-hub
  wait_for_hub
  say "csa-hub is running on 127.0.0.1:7420"

  if [ -n "$CF_TOKEN" ]; then
    install_cloudflared
  fi
  if grep -q '^listen: 0\.0\.0\.0' /etc/csa-hub/hub.yaml; then
    warn "the hub accepts connections on all interfaces (port 7420). Allow only your cloudflared machine, e.g.:"
    warn "  sudo ufw allow from <CLOUDFLARED-IP> to any port 7420 proto tcp && sudo ufw deny 7420/tcp"
  fi

  if [ "$LOCAL_AGENT" -eq 1 ]; then
    write_default_policy
    write_agent_unit
    if ! agent_enrolled; then
      say "Enrolling this machine as a server on its own hub"
      JOIN="$("$BIN_DIR/csa-hub" join-token --quiet --ttl 5 --tags hub)"
      enroll_agent "http://127.0.0.1:7420"
    fi
    start_agent
  fi
  write_update_units

  [ "$QUIET" -eq 1 ] && return 0
  cat <<EOF

$(say "Hub ready")
  Connector URL:  ${PUBLIC_URL}/mcp

  1. Cloudflare Zero Trust → Networks → Tunnels → your tunnel → Public Hostname:
       $(echo "$PUBLIC_URL" | sed 's#https\?://##')  →  http://localhost:7420
$( [ -z "$CF_TOKEN" ] && ! systemctl is-active --quiet cloudflared && echo "     (cloudflared is not running here: install it with 'cloudflared service install <token>', or point a route on your existing tunnel at this machine)" )
  2. Claude → Settings → Connectors → Add custom connector → paste the connector URL.
     Log in with the admin password and an authenticator code$( [ $first -eq 1 ] && echo " shown above" ).
  3. Add servers: run 'sudo csa-hub join-token' here and paste the command it prints on each server.

  Approvals: 'sudo csa-hub approvals' — or open the link Claude shows you.
  Optional push notifications: set notify.ntfy_url or notify.webhook_url in /etc/csa-hub/hub.yaml,
  then 'systemctl restart csa-hub'.
EOF
}

do_agent() {
  if ! agent_enrolled; then
    [ -n "$HUB_URL" ] && [ -n "$JOIN" ] || die "--hub and --join are required for a new server (get a token with 'csa-hub join-token' on the hub)"
  fi
  fetch_binaries
  install_bin csa-agent
  write_default_policy
  write_agent_unit
  write_update_units
  # Questions come last, after all downloads and setup.
  if [ -n "$JOIN" ]; then
    [ -n "$HUB_URL" ] || HUB_URL="$(sed -n 's/^hub_url: *//p' /etc/csa/agent.yaml)"
    enroll_agent "$HUB_URL"
    say "Enrolled with $HUB_URL"
  fi
  start_agent

  [ "$QUIET" -eq 1 ] && return 0
  cat <<EOF

$(say "Server connected")
  It now appears in Claude via list_servers. Local policy: /etc/csa/policy.yaml
  Test a command's tier:  sudo csa-agent check -- systemctl restart nginx
  Audit log:              sudo csa-agent audit
EOF
}

write_update_units() {
  # csa-update: fetch the installer from the latest GitHub release and run it in
  # update mode. Run by hand or by the agent's update_server tool; nothing runs it
  # automatically.
  cat > /usr/local/sbin/csa-update <<EOF
#!/bin/sh
# Claude Server Agent updater. Usage: sudo csa-update [--check] [--force]
set -eu
tmp="\$(mktemp)"
trap 'rm -f "\$tmp"' EXIT
if ! curl -fsSL -o "\$tmp" "https://github.com/$REPO/releases/latest/download/install.sh"; then
  echo "csa-update: no release published yet (or GitHub unreachable); nothing to do"
  exit 0
fi
bash "\$tmp" update "\$@"
EOF
  chmod 0755 /usr/local/sbin/csa-update
}

installed_version() {
  local bin
  for bin in "$BIN_DIR/csa-agent" "$BIN_DIR/csa-hub"; do
    if [ -x "$bin" ]; then "$bin" version | awk '{print $2}'; return; fi
  done
}

latest_release() {
  # The /releases/latest page redirects to /releases/tag/<tag>; this avoids API rate limits.
  curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest" 2>/dev/null | sed -n 's#.*/releases/tag/##p'
}

do_update() {
  [ -x "$BIN_DIR/csa-agent" ] || [ -x "$BIN_DIR/csa-hub" ] || die "Claude Server Agent is not installed here"
  local current latest
  current="$(installed_version)"
  latest="$(latest_release)"
  [ -n "$latest" ] || { say "No release published on GitHub yet; nothing to do"; return 0; }
  if [ "$current" = "$latest" ] && [ "$FORCE" -eq 0 ]; then
    say "Up to date ($current)"
    return 0
  fi
  if [ "$CHECK_ONLY" -eq 1 ]; then
    say "Update available: $current -> $latest (run: sudo csa-update)"
    return 0
  fi
  say "Updating $current -> $latest"
  VERSION="$latest" NO_SOURCE_FALLBACK=1 QUIET=1
  if [ -f /etc/csa-hub/hub.yaml ]; then
    agent_enrolled && LOCAL_AGENT=1 || LOCAL_AGENT=0
    do_hub
  else
    agent_enrolled || die "agent is not enrolled; re-run the installer with --hub and --join"
    do_agent
  fi
  say "Updated to $latest"
}

do_uninstall() {
  rm -f /usr/local/sbin/csa-update
  for svc in csa-agent csa-hub; do
    if systemctl list-unit-files "$svc.service" >/dev/null 2>&1; then
      systemctl disable --now "$svc" 2>/dev/null || true
      rm -f "/etc/systemd/system/$svc.service"
    fi
  done
  systemctl daemon-reload
  rm -f "$BIN_DIR/csa-agent" "$BIN_DIR/csa-hub"
  if [ "$PURGE" -eq 1 ]; then
    rm -rf /etc/csa /var/lib/csa /var/log/csa /etc/csa-hub /var/lib/csa-hub /var/log/csa-hub
    id csa-hub >/dev/null 2>&1 && userdel csa-hub || true
    say "Removed Claude Server Agent and all its data"
  else
    say "Removed services and binaries (config and logs kept; use --purge to delete them)"
  fi
  say "cloudflared was left installed; remove it with: cloudflared service uninstall && apt-get remove cloudflared"
}

do_proxmox_policy() {
  is_proxmox || die "this is not a Proxmox VE host"
  mkdir -p /etc/csa && chmod 0755 /etc/csa
  if [ -f /etc/csa/policy.yaml ]; then
    local bak; bak="/etc/csa/policy.yaml.bak-$(date +%Y%m%d-%H%M%S)"
    cp -a /etc/csa/policy.yaml "$bak"
    say "Old policy saved as $bak"
  fi
  write_proxmox_policy
  install_pve_safe_reboot
  /usr/local/bin/csa-agent check -- pve-safe-reboot || true
  systemctl reload csa-agent 2>/dev/null || systemctl restart csa-agent
  say "Policy reloaded"
}

main() {
  case "$MODE" in
    hub) need_root; check_os; do_hub ;;
    agent) need_root; check_os; do_agent ;;
    update) need_root; check_os; do_update ;;
    uninstall) need_root; do_uninstall ;;
    proxmox-policy) need_root; do_proxmox_policy ;;
    -h|--help|help|"") usage ;;
    *) die "unknown mode '$MODE' (hub, agent, update, uninstall or proxmox-policy)" ;;
  esac
}

main
