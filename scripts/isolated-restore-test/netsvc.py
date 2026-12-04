#!/usr/bin/env python3
# Minimal DHCP + DNS server for the sealed restore-test network (runs inside a network
# namespace on an isolated bridge with no uplink). Gives each restored VM its usual IP by MAC,
# answers A queries for the names below, NXDOMAIN for everything else. No router is handed out.
#   netsvc.py IFACE SERVER_IP MAC=IP[,MAC=IP...] NAME=IP[,NAME=IP...]
import socket, struct, sys, threading, time

IFACE, SRV, macs, names = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4]
LEASES = {m.split("=")[0].lower(): m.split("=")[1] for m in macs.split(",")}
NAMES = {n.split("=")[0].lower().rstrip("."): n.split("=")[1] for n in names.split(",")}
MASK = "255.255.254.0"

def log(*a):
    print(time.strftime("%H:%M:%S"), *a, flush=True)

def dhcp():
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.setsockopt(socket.SOL_SOCKET, socket.SO_BROADCAST, 1)
    s.setsockopt(socket.SOL_SOCKET, 25, IFACE.encode())       # SO_BINDTODEVICE
    s.bind(("", 67))
    while True:
        data, _ = s.recvfrom(2048)
        if len(data) < 240 or data[0] != 1:
            continue
        xid, flags = data[4:8], data[10:12]
        mac = ":".join(f"{b:02x}" for b in data[28:34])
        opts, i, mtype = data[240:], 0, None
        while i < len(opts) and opts[i] != 255:
            if opts[i] == 0:
                i += 1; continue
            code, ln = opts[i], opts[i + 1]
            if code == 53: mtype = opts[i + 2]
            i += 2 + ln
        ip = LEASES.get(mac)
        if not ip or mtype not in (1, 3):
            log("dhcp: ignored", mac, "type", mtype); continue
        rtype = 2 if mtype == 1 else 5
        pkt = bytes([2, 1, 6, 0]) + xid + b"\0\0" + flags + b"\0" * 4 + socket.inet_aton(ip) \
            + socket.inet_aton(SRV) + b"\0" * 4 + data[28:44] + b"\0" * 192 + b"\x63\x82\x53\x63"
        o = bytes([53, 1, rtype]) + bytes([54, 4]) + socket.inet_aton(SRV) \
            + bytes([51, 4]) + struct.pack("!I", 3600) + bytes([1, 4]) + socket.inet_aton(MASK) \
            + bytes([6, 4]) + socket.inet_aton(SRV) + bytes([15, 11]) + b"localdomain" + bytes([255])
        s.sendto(pkt + o, ("255.255.255.255", 68))
        log("dhcp:", "OFFER" if rtype == 2 else "ACK", mac, "->", ip)

def dns():
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    s.bind((SRV, 53))
    while True:
        data, addr = s.recvfrom(512)
        try:
            i, labels = 12, []
            while data[i]:
                labels.append(data[i + 1:i + 1 + data[i]].decode()); i += 1 + data[i]
            qname, qtype = ".".join(labels).lower(), struct.unpack("!H", data[i + 1:i + 3])[0]
            q = data[12:i + 5]
            ip = NAMES.get(qname)
            if ip and qtype == 1:
                ans = b"\xc0\x0c" + struct.pack("!HHIH", 1, 1, 60, 4) + socket.inet_aton(ip)
                hdr = data[:2] + b"\x81\x80" + struct.pack("!HHHH", 1, 1, 0, 0)
            else:
                ans = b""
                rc = b"\x81\x80" if ip else b"\x81\x83"           # known name, no AAAA: empty; else NXDOMAIN
                hdr = data[:2] + rc + struct.pack("!HHHH", 1, 0, 0, 0)
            s.sendto(hdr + q + ans, addr)
            log("dns:", addr[0], qname, qtype, "->", ip if ip and qtype == 1 else ("empty" if ip else "NXDOMAIN"))
        except Exception as e:
            log("dns error:", e)

threading.Thread(target=dhcp, daemon=True).start()
log("netsvc up on", IFACE, SRV, LEASES, NAMES)
dns()
