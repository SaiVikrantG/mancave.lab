# Runbook 08: pve2 — second Proxmox host on a USB-C Ethernet adapter

**When to use this:** building (or rebuilding) `pve2`, the second Proxmox host, on a laptop with no Ethernet port, joined to the lab subnet `192.168.50.0/24` through a USB gigabit adapter.

**Prereqs:**
- TP-Link cutover done and Pi-hole serving lab DNS (runbooks 04 and 06)
- Proxmox VE ISO on a USB stick (runbook 01 covers making one)
- USB-C gigabit adapter: TP-Link UE300C (Realtek RTL8153). Chipset matters: cheaper no-name and Zebronics UTE101 adapters were rejected because the chipset isn't disclosed and Linux/Proxmox support is unconfirmed.
- A free TP-Link LAN port and a short Ethernet cable
- Admin access to the TP-Link UI and the Pi-hole UI
- Repo clean on `main`

**Hardware used (2026-12-05):** ASUS X515JA (label X515JA-EJ322TS, made Dec 2020). CPU likely i3-1005G1; 8 GB RAM (verified); disk unconfirmed. Verify on the node with `lscpu`, `free -h`, `lsblk`, then update `context.md`.

**Expected time:** 60–90 min, plus extra if the NIC-name gotcha (step 5) bites.

## Steps

### 1. BIOS

- Enable VT-x, VT-d and Hyper-Threading. Leave AES-NI enabled.
- USB boot via the Esc boot menu. Boot order was left as Windows Boot Manager first, USB second. Windows is wiped by the install anyway.
- Plug the NIC into the **USB-C port (USB 3.2 Gen 1 data)** or the USB 3.2 Gen 1 USB-A port. The other USB-A port is USB 2.0 and would cap the adapter at roughly 300 Mbps.

### 2. Cable it

USB-C adapter → Ethernet cable → a **LAN** port on the TP-Link (not the WAN port). The TP-Link's ports are 10/100, so the link negotiates **100 Mbps regardless of the gigabit adapter**.

### 3. Install Proxmox

Boot the ISO (PVE 9.2) and pick ext4 on the whole disk (no ZFS: low RAM). In the network screen enter the values manually:

| Field | Value |
| --- | --- |
| Hostname | `pve2.mancave.lab` (needs a dot) |
| IP / CIDR | `192.168.50.11/24` |
| Gateway | `192.168.50.1` (TP-Link) |
| DNS | `192.168.50.5` (Pi-hole) |

`.11` is outside the TP-Link DHCP pool (.100–.199). See gotcha 1 if the installer pre-fills something else.

### 4. Post-install: repos and upgrade

Follow runbook 02: rename the enterprise `.sources` files to `.disabled`, add `pve-no-subscription.sources` (suite `trixie`), then:

```bash
apt update && apt dist-upgrade -y
reboot
pveversion        # expect 9.3.1
```

### 5. Fix the bridge port if the NIC isn't `nic0`

The installer may pin the NIC as `nic0` while the USB adapter actually appears as `enx<MAC>`. Check from the local console:

```bash
ip -br link        # is there a nic0? or only an enx... entry?
ip -br addr        # does vmbr0 have 192.168.50.11?
ping -c3 192.168.50.1
```

If there is no `nic0` and the ping gives "Destination Host Unreachable", edit `/etc/network/interfaces`:

```
iface enx<MAC> inet manual

auto vmbr0
iface vmbr0 inet static
    address 192.168.50.11/24
    gateway 192.168.50.1
    bridge-ports enx<MAC>
    bridge-stp off
    bridge-fd 0
```

Apply and test:

```bash
ifreload -a
ping -c3 192.168.50.1
```

### 6. Reserve the address on the TP-Link

Find the adapter's MAC (the `enx` name minus `enx`, in colon form, for example `enx001122aabbcc` becomes `00:11:22:aa:bb:cc`):

```bash
ip -br link show | grep enx
```

TP-Link UI → DHCP → Address Reservation: add that MAC → **`192.168.50.11`**, status Enabled. Not strictly needed because the host is static, but it stops the TP-Link handing `.11` to another device.

### 7. Add the Pi-hole record

Pi-hole UI → Local DNS → DNS Records: `pve2.mancave.lab` → `192.168.50.11`. Also add it to `services/pihole/hosts` in the repo so the records stay reproducible. Then:

```bash
dig +short pve2.mancave.lab @192.168.50.5
```

### 8. Record the real specs

```bash
lscpu | head -20
free -h
lsblk
dmidecode -t memory | grep -E 'Size|Locator|Speed'    # shows free SO-DIMM slots
```

Update the pve2 row in `context.md` (CPU, RAM, disk, whether a RAM upgrade is possible).

## Verification

- `pveversion` reports 9.3.1.
- `ip -br addr` shows `vmbr0` with `192.168.50.11/24`; `ip -br link` shows the `enx` NIC as a bridge member and UP.
- `ping 192.168.50.1` works from pve2; `ping 192.168.50.11` works from a machine on the lab subnet.
- `https://pve2.mancave.lab:8006` loads by name (also over the tailnet, via the `ts` subnet route).
- Reboot once and re-check: the `/etc/network/interfaces` fix must survive.
- `ethtool <enx-name> | grep Speed` shows 100Mb/s (router-limited); if it shows 10, suspect the cable.

## Rollback

- Bad network config: use the local console, restore the previous `/etc/network/interfaces` (keep a copy: `cp /etc/network/interfaces /root/interfaces.bak` before step 5), then `ifreload -a`.
- Abandon the node: remove the TP-Link reservation and the Pi-hole record (plus the line in `services/pihole/hosts`), and drop the pve2 row/diagram node from `context.md` and `topology.md`.
- Windows is gone after the install; there is no dual-boot to fall back to.

## Gotchas learned the hard way

1. **Installer fallback IP.** If the installer gets no DHCP lease it pre-fills `192.168.100.2/24` with gateway/DNS `192.168.100.1`. That is the installer's own default, **not** an address from the router. Enter the real static values manually.
2. **USB NIC name mismatch.** The installer wrote `bridge-ports nic0` but the adapter appeared as `enx<MAC>`. Result: `vmbr0` had the right IP but no uplink, `ping 192.168.50.1` gave "Destination Host Unreachable" and the host was unreachable from the LAN. Fix in step 5. Diagnostic order: `ip -br link` (no nic0, an enx entry exists), `ip -br addr`, `ping` the gateway, `lsusb`, `dmesg`.
3. **Which MAC for the DHCP reservation.** Use the adapter's MAC (the enx name minus `enx`, colon form). `vmbr0` copies its port's MAC, so it matches.
4. **macOS: Tailscale subnet route goes missing (Homebrew `tailscaled`, CLI only, no GUI app).**
   - Symptom: on AirFiber Wi-Fi the Mac can't reach any 192.168.50.x address or hostname, while the phone works. `tailscale ping 192.168.50.10` still succeeds because it goes through the daemon, not the OS routing table.
   - Diagnosis: `route -n get 192.168.50.10` shows `interface: en0, gateway: 192.168.31.1` (default route out Wi-Fi) and `netstat -rn | grep 192.168.50` is empty. `tailscale status` shows `PrimaryRoutes` containing `192.168.50.0/24`, and `RouteAll` and `CorpDNS` are true, so the route is approved and accepted but not installed in the macOS table.
   - Fix: `tailscale down && tailscale up`. It recurred after switching Wi-Fi networks, so repeat the bounce each time. Suggested alias: `alias tsfix='tailscale down && tailscale up'`. Longer-term: `brew upgrade tailscale && sudo brew services restart tailscale`, or switch to the Tailscale macOS app.
   - Not a bug: when the Mac is on the lab Wi-Fi (`mancave-lab`) or wired into the TP-Link, the local 192.168.50.x route wins over the tailnet route.
   - A stale cloned host route can also mask the tailnet route: `sudo route -n delete 192.168.50.10`.
5. **USB port choice.** NIC on USB-C or the USB 3.2 Gen 1 port. The USB 2.0 port caps throughput at roughly 300 Mbps.
6. **100 Mbps ceiling.** The TP-Link's ports are 10/100, so the gigabit adapter runs at 100 Mbps. Fine for a lab; matters for big backups or migrations between `pve` and `pve2`.

## Open items after this runbook

- [x] `tailscale up --accept-dns=false` on pve2 (2026-12-13). Verify with `tailscale status` and `tailscale ping pve`. Use the peer's tailnet name or `100.x` IP: `pve.mancave.lab` gives "no matching peer" because it is a LAN address, not a peer.
- [x] Key expiry disabled for pve2 in the Tailscale admin console
- [x] `--accept-dns` decided: yes, to match the HP. Apply with `tailscale set --accept-dns=true`, then check `/etc/resolv.conf` and that `dig +short pve.mancave.lab` still resolves
- [ ] Decide auto-update (the HP has Apply on; `tailscale set --auto-update=false` stops unattended `tailscaled` restarts)
- [ ] Decide: cluster with `pve` (two nodes need a QDevice for a third vote) or stay standalone
- [ ] Record verified CPU and disk (RAM confirmed at 8 GB) and decide on a RAM upgrade
