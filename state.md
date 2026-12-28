# mancave.lab — current state

Homelab on three machines running Proxmox VE 9.3.1, clustered as `mancave`: the HP Pavilion (8 GB, 2 TB HDD, i7-8565U), ASUS X515JA `pve2` (8 GB, USB-C gigabit NIC), and `pve3` Dell Optiplex Micro (16 GB, 512 GB NVMe, i7-8700). Paired with a VPS, connected over Tailscale. Goal: hands-on infra practice (virtualization, IaC, monitoring, networking). Last reviewed 2026-12-26.

## Topology

```
Phone, MacBook, VPS ── Tailnet ──┬─ HP host (pve.mancave.lab, 192.168.50.10)
                                 ├─ pve2 host (pve2.mancave.lab, 192.168.50.11)
                                 └─ via ts or pve2 → 192.168.50.0/24 (HA subnet route, behind TP-Link, behind AirFiber/CGNAT)
pve3 (pve3.mancave.lab, 192.168.50.101) — on lab subnet and tailnet
```

## What's up

| vmid | LXC      | IP       | Role                                               |
| ---- | -------- | -------- | -------------------------------------------------- |
| 101  | ts       | .102     | Tailnet peer; advertises 192.168.50.0/24 subnet route (HA: pve2 also advertises) |
| 102  | wizmood  | .104     | Spotify-reactive Philips WiZ bulb driver           |
| 103  | pihole   | .5       | DNS + blocklist for the lab (`*.mancave.lab`)       |
| 201  | pihole2  | .6 (on pve3/Dell) | Secondary DNS, same records from `services/pihole/hosts`; static address in Proxmox config; on Dell local-lvm (independent of NFS/ASUS); no exporters yet |

**VPS:** Prometheus + Grafana + Alertmanager (compose), scraping node_exporter on HP + ASUS + Dell + 3 LXCs + VPS (not on pihole2 yet). Also hosts my own service (`chckpoint`). HP host and `ts` LXC are independent tailnet peers. **Cluster:** 3-node Proxmox cluster `mancave` (pve + pve2 + pve3); quorum = 2 of 3. **NFS shared storage:** `nfs-shared` (200 GB, ext4) on the ASUS, mounted at `/mnt/nfs-shared` on all three nodes, registered in Proxmox for images/rootdir/vztmpl/backup. ASUS thin pool resized to 50 GB; ~576 GB free in VG. **NFS monitoring:** 5 alert rules (NFSStorageFilling, NFSMountMissing, NFSRetransmissionsHigh, NFSServerUnreachable via TCP probe to port 2049, NFSStaleHandles) + custom Grafana dashboard (server health, I/O throughput, client ops by method, RPC health, volume usage).

## What's next (in order)

1. **Deploy app-tier workload + Proxmox HA** — fencing infra ready (softdog + watchdog-mux + quorum on all 3 nodes); HA reserved for app-tier services (CI server, web app, database etc.), not DNS/subnet routing which are redundant at their own layer
2. **Keepalived for DNS** (nice to have) — floating VIP between pihole1 + pihole2 for instant failover (~2s) instead of client-side timeout (~3-5s)
3. **IaC loop** — Terraform/OpenTofu + Ansible + cloud-init, full destroy-and-rebuild
4. ~~HA DNS~~ — done 2026-12-13 (runbook 09): second Pi-hole on pve2, failover verified. Follow-ups: exporters/alerts and settings sync for pihole2
5. Tier-2 service discovery: move DHCP from TP-Link to Pi-hole/dnsmasq (auto DNS from leases)
6. Parallel WireGuard mesh VPS↔HP as tailnet-outage fallback

## Known constraints / risks

- 8 GB RAM, 5400 RPM HDD, CGNAT upstream (no inbound) → Tailscale is the only remote access
- Dead CMOS cell (BIOS + clock reset on power loss), dead laptop battery, inverter stands in as UPS
- Single disk, no redundancy — backups to VPS planned, not done
- Two Pi-holes (pihole on HP, pihole2 on Dell) on separate nodes and separate local storage; no settings sync between them. ISP blocks `1.1.1.1`; pihole2 switched to Google DNS, pihole1 still degraded (falls back to `1.0.0.1`). Both share one TP-Link and one inverter
- NFS shared storage is SPOF: if the ASUS goes down, all NFS-backed containers freeze. Critical services (pihole, ts, wizmood) stay on local storage
- ASUS (pve2) has no built-in Ethernet (USB-C gigabit NIC); now gigabit through the SG108E switch (TP-Link uplink still 100 Mbps for internet-bound traffic)
