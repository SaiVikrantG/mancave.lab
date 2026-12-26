# mancave.lab — current state

Homelab on three machines running Proxmox VE 9.3.1 (standalone, not yet clustered): the HP Pavilion (8 GB, 2 TB HDD, i7-8565U), ASUS X515JA `pve2` (8 GB, USB-C gigabit NIC), and `pve3` Dell Optiplex Micro (16 GB, 512 GB NVMe, i7-8700). Paired with a VPS, connected over Tailscale (pve3 not yet on the tailnet). Goal: hands-on infra practice (virtualization, IaC, monitoring, networking). Last reviewed 2026-12-26.

## Topology

```
Phone, MacBook, VPS ── Tailnet ──┬─ HP host (pve.mancave.lab, 192.168.50.10)
                                 ├─ pve2 host (pve2.mancave.lab, 192.168.50.11)
                                 └─ via ts or pve2 → 192.168.50.0/24 (HA subnet route, behind TP-Link, behind AirFiber/CGNAT)
pve3 (pve3.mancave.lab, 192.168.50.101) — on lab subnet, not yet on tailnet
```

## What's up

| vmid | LXC      | IP       | Role                                               |
| ---- | -------- | -------- | -------------------------------------------------- |
| 101  | ts       | .102     | Tailnet peer; advertises 192.168.50.0/24 subnet route (HA: pve2 also advertises) |
| 102  | wizmood  | .104     | Spotify-reactive Philips WiZ bulb driver           |
| 103  | pihole   | .5       | DNS + blocklist for the lab (`*.mancave.lab`)       |
| 201  | pihole2  | .6 (on pve2) | Secondary DNS, same records from `services/pihole/hosts`; static address in Proxmox config; no exporters yet |

**VPS:** Prometheus + Grafana + Alertmanager (compose), scraping node_exporter on HP + pve2 + pve3 + 3 LXCs + VPS (not on pihole2 yet). Also hosts my own service (`chckpoint`). HP host and `ts` LXC are independent tailnet peers. **Planned:** 3-node Proxmox cluster `mancave` (pve + pve2 + pve3); not yet formed.

## What's next (in order)

1. Alerting wired up (AM → ntfy) + community Grafana dashboards + blackbox_exporter probing VPS from lab
2. **IaC loop** — Terraform/OpenTofu + Ansible + cloud-init, full destroy-and-rebuild
3. ~~HA DNS~~ — done 2026-12-13 (runbook 09): second Pi-hole on pve2, failover verified. Follow-ups: exporters/alerts and settings sync for pihole2
4. Tier-2 service discovery: move DHCP from TP-Link to Pi-hole/dnsmasq (auto DNS from leases)
5. Parallel WireGuard mesh VPS↔HP as tailnet-outage fallback

## Known constraints / risks

- 8 GB RAM, 5400 RPM HDD, CGNAT upstream (no inbound) → Tailscale is the only remote access
- Dead CMOS cell (BIOS + clock reset on power loss), dead laptop battery, inverter stands in as UPS
- Single disk, no redundancy — backups to VPS planned, not done
- Two Pi-holes now (pihole on the HP, pihole2 on pve2), but both share one TP-Link and one inverter; no settings sync between them
- ASUS (pve2) has no built-in Ethernet (USB-C gigabit NIC); now gigabit through the SG108E switch (TP-Link uplink still 100 Mbps for internet-bound traffic)
