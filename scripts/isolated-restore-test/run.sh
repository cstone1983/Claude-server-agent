#!/bin/bash
# Isolated restore test: restore Solar-Calc (100) and n8n (102, holds Solar's database) from the
# local PBS into test VMs 9500/9502 on a sealed bridge (vmbr99: no physical port, no host IP,
# runtime-only), give them their usual IPs, test website + database, then delete everything.
# Installed on Proxmox as /root/isolated-restore-test/run.sh (+ netsvc.py). Log:
# /var/log/isolated-restore-test.log
set -u
D=/root/isolated-restore-test; LOG=/var/log/isolated-restore-test.log
BR=vmbr99; NS=isotest; SRV=10.10.11.250
TAG=isolated-restore-test
declare -A SRC=([9500]=100 [9502]=102) MEM=([9500]=4096 [9502]=8192) NAME=([9500]=restore-test-solar [9502]=restore-test-n8n)
SNAP100=$(ls /mnt/pve-backups/pbs/vm/100 | grep ^20 | tail -1)
SNAP102=$(ls /mnt/pve-backups/pbs/vm/102 | grep ^20 | tail -1)
log() { echo "$(date '+%F %T') $*" | tee -a "$LOG"; }
macof() { qm config "$1" | sed -nE 's/^net0: virtio=([^,]+),.*/\1/p' | tr A-F a-f; }
P=0; F=0
ok()   { log "PASS: $*"; P=$((P+1)); }
bad()  { log "FAIL: $*"; F=$((F+1)); }

cleanup() {
  log "--- cleanup"
  for id in 9500 9502; do
    if [ -f /etc/pve/qemu-server/$id.conf ]; then
      if grep -q "tags:.*$TAG" /etc/pve/qemu-server/$id.conf; then
        qm stop $id --skiplock 1 >/dev/null 2>&1; qm destroy $id --purge 1 --destroy-unreferenced-disks 1 >/dev/null 2>&1 \
          && log "deleted test VM $id" || log "WARNING: could not delete test VM $id"
      else log "WARNING: VM $id exists without the $TAG tag - left alone"; fi
    fi
  done
  [ -n "${SVC:-}" ] && kill $SVC 2>/dev/null
  ip netns del $NS 2>/dev/null; ip link del iso0br 2>/dev/null; ip link del $BR 2>/dev/null
  left=$(ls /etc/pve/qemu-server/ | grep -cE '^950[02]\.conf$'); br=$(ip link show $BR 2>/dev/null | wc -l)
  log "CLEANUP: test VMs left: $left, test bridge left: $br"
  log "=== RESULT: $P passed, $F failed"
}
trap cleanup EXIT

log "=== Isolated restore test: Solar-Calc 100 ($SNAP100) + n8n 102 ($SNAP102)"
for id in 9500 9502; do [ -f /etc/pve/qemu-server/$id.conf ] && { log "ABORT: VMID $id already exists"; trap - EXIT; exit 1; }; done
ip link show $BR >/dev/null 2>&1 && { log "ABORT: $BR already exists"; trap - EXIT; exit 1; }

# sealed network: bridge with no physical port; the host side only via a namespace
ip link add $BR type bridge && ip link set $BR up
ip netns add $NS
ip link add iso0br type veth peer name iso0 netns $NS
ip link set iso0br master $BR up
ip netns exec $NS ip addr add $SRV/23 dev iso0
ip netns exec $NS ip link set iso0 up; ip netns exec $NS ip link set lo up
ip netns exec $NS python3 $D/netsvc.py iso0 $SRV \
  "$(macof 100)=10.10.11.100,$(macof 102)=10.10.11.102" \
  "n8n.localdomain=10.10.11.102,n8n=10.10.11.102,solar-calc.localdomain=10.10.11.100" > $D/netsvc.log 2>&1 &
SVC=$!
sleep 1
log "sealed network $BR up; members: $(ls /sys/class/net/$BR/brif | tr '\n' ' '); namespace routes: $(ip netns exec $NS ip -4 route | tr '\n' ';')"

for id in 9502 9500; do
  src=${SRC[$id]}; snap=$([ $src = 100 ] && echo $SNAP100 || echo $SNAP102); t0=$SECONDS
  log "--- restoring VM $src as $id from pbs-main:backup/vm/$src/$snap"
  if ! qmrestore "pbs-main:backup/vm/$src/$snap" $id --storage VM >>$LOG 2>&1; then bad "restore of VM $src"; exit 1; fi
  mac=$(qm config $id | sed -nE 's/^net0: virtio=([^,]+),.*/\1/p')
  qm set $id --name ${NAME[$id]} --tags $TAG --onboot 0 --memory ${MEM[$id]} --balloon 0 \
     --net0 virtio=$mac,bridge=$BR,firewall=0 >/dev/null
  qm config $id | grep -qE "^net0:.*bridge=$BR" || { bad "VM $id not on the sealed bridge"; exit 1; }
  ok "VM $src restored as $id in $((SECONDS-t0)) s ($(qm config $id | grep -c '^scsi[0-9]') disk), NIC on $BR only"
  qm start $id >>$LOG 2>&1 || { bad "start of $id"; exit 1; }
done
log "members now: $(ls /sys/class/net/$BR/brif | tr '\n' ' ')"

# wait for both to take their IPs and the website to answer (up to 8 min)
for _ in $(seq 96); do
  ip netns exec $NS curl -s -m 3 -o /dev/null http://10.10.11.100:8080/ && break; sleep 5; done
sleep 20
N() { ip netns exec $NS "$@"; }
for ip in 10.10.11.100 10.10.11.102; do grep -q "ACK .* -> $ip" $D/netsvc.log && ok "DHCP gave $ip" || bad "no DHCP lease for $ip"; done
N ping -c2 -W2 10.10.11.100 >/dev/null && ok "Solar copy answers ping" || bad "Solar copy no ping"
N ping -c2 -W2 10.10.11.102 >/dev/null && ok "n8n copy answers ping" || bad "n8n copy no ping"
N nc -z -w3 10.10.11.100 22 && ok "Solar copy SSH port open" || bad "Solar copy SSH closed"
N nc -z -w3 10.10.11.102 5433 && ok "n8n copy: Solar database port 5433 open" || bad "n8n copy: database port 5433 closed"
code=$(N curl -s -m 10 -o /tmp/iso-web.html -w '%{http_code}' http://10.10.11.100:8080/)
[ "$code" = 200 ] && ok "Solar website HTTP 200 ($(wc -c </tmp/iso-web.html) bytes, title: $(grep -o '<title>[^<]*' /tmp/iso-web.html | cut -c8-))" || bad "Solar website HTTP $code"
for _ in 1 2 3 4 5 6; do
  N curl -s -m 15 http://10.10.11.100:8080/api/health > /tmp/iso-health.json; grep -q '"db":{[^}]*"ok":true' /tmp/iso-health.json && break; sleep 10; done
python3 - /tmp/iso-health.json <<'PY' | tee -a "$LOG"
import json,sys
try: h=json.load(open(sys.argv[1]))
except Exception as e: print("HEALTH unreadable:", e); sys.exit()
db=h.get("db",{})
print(f"HEALTH ok={h.get('ok')} build={h.get('short')} deploy={h.get('deploy',{}).get('state')} db_ok={db.get('ok')} db='{db.get('detail')}'")
for t in h.get("data",{}).get("tables",[]): print(f"  table {t.get('tbl')}: newest {t.get('newest')}")
PY
grep -q '"db":{[^}]*"ok":true' /tmp/iso-health.json && ok "Solar app connected to its restored database" || bad "Solar app database check"
grep -q '"tables":\[{' /tmp/iso-health.json && ok "database tables readable" || bad "database tables not readable"
log "DNS lookups of n8n.localdomain from the copies: $(grep -c 'n8n.localdomain 1 -> 10.10.11.102' $D/netsvc.log)"
log "outside lookups refused (proves no outside access): $(grep -c NXDOMAIN $D/netsvc.log)"
rm -f /tmp/iso-web.html /tmp/iso-health.json
