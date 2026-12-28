# mancave.lab: Topology

Living diagram of the homelab's physical and logical wiring. Update whenever the layout changes materially, and add a row to the Changelog in `context.md` so the two stay in sync.

**Conventions**

- Each diagram has an "as of" date and a short note on what's temporary.
- Physical links are solid arrows; overlay/logical links (e.g. Tailscale) are dashed.
- Subnets and fixed IPs are called out on the node or the link.

## Current: double NAT with isolated lab subnet

*As of 2026-12-28. **Three Proxmox hosts on the lab subnet, clustered as `mancave` (formed 2026-12-27): HP (`pve`, 192.168.50.10), ASUS (`pve2`, 192.168.50.11, USB-C gigabit NIC), and Dell Optiplex Micro (`pve3`, 192.168.50.101). All on the tailnet. NFS shared storage (200 GB) on the ASUS, mounted on all three nodes at `/mnt/nfs-shared`.** HP, pve2, pve3, VPS and phone meet on the tailnet; inbound from the internet is not relied on (CGNAT upstream). The install-day MacBook Internet Sharing path is retired — see runbooks 01 and 04 for how we got here. The `wizmood` LXC and its cross-subnet reach to the WiZ bulb landed 2026-10-18, see runbook 05. Pi-hole LXC serves DNS for the lab since 2026-10-19 (see runbook 06). **Observability stack went live 2026-11 (runbook 07): VPS runs Prometheus + Grafana + Alertmanager + alert-translator; node_exporter on every host and LXC; blackbox_exporter on ts; pihole-exporter on the pihole LXC; alerts route via Alertmanager → alert-translator → ntfy.sh → phone. Subnet routing is HA since 2026-12-26: both the `ts` LXC and `pve2` advertise 192.168.50.0/24, with automatic failover (tested).***

```mermaid
graph LR
    INET((Internet))
    JIO[Jio AirFiber<br/>192.168.31.0/24<br/>home LAN, CGNAT]
    TPL[TP-Link WR841N v14<br/>WAN: DHCP from AirFiber<br/>LAN: 192.168.50.0/24<br/>router mode + DHCP<br/>Wi-Fi SSID: mancave-lab]
    SW[TP-Link SG108E<br/>8-port gigabit switch<br/>flat L2, no VLANs<br/>uplink to WR841N at 100 Mbps]
    HP[HP Pavilion<br/>Proxmox VE 9.3.1<br/>pve.mancave.lab<br/>vmbr0: 192.168.50.10 reserved<br/>node_exporter :9100]
    TSLXC[LXC 101: ts<br/>Tailscale + subnet router<br/>advertises 192.168.50.0/24<br/>node_exporter + blackbox :9115]
    WIZLXC[LXC 102: wizmood<br/>Spotify → WiZ bulb<br/>nftables egress firewall<br/>dashboard :8080<br/>audio-tap UDP :38900]
    PIHOLE[LXC 103: pihole<br/>192.168.50.5 reserved<br/>lab DNS + ad/tracker block<br/>upstream 1.1.1.1/1.0.0.1 — degraded, ISP blocks 1.1.1.1<br/>node_exporter + pihole-exporter :9617]
    PVE2[ASUS X515JA<br/>Proxmox VE 9.3.1<br/>pve2.mancave.lab<br/>vmbr0: 192.168.50.11 static<br/>node_exporter :9100<br/>USB-C gigabit NIC enx&lt;MAC&gt;<br/>NFS server: /export/shared 200 GB<br/>also subnet router: 192.168.50.0/24]
    PVE3[Dell Optiplex Micro<br/>Proxmox VE 9.3.1<br/>pve3.mancave.lab<br/>192.168.50.101 DHCP reserved<br/>node_exporter :9100]
    PIHOLE2[LXC 201: pihole2<br/>on pve3/Dell, 192.168.50.6<br/>static in Proxmox config + TP-Link reservation<br/>secondary lab DNS, same records<br/>Dell local-lvm, independent of NFS<br/>no exporters yet]
    FUTURE[Planned:<br/>CI server LXC]
    BULB[Philips WiZ bulb<br/>192.168.31.215<br/>UDP :38899]
    VPS[VPS<br/>checkpoint.vikrant.app<br/>Prom + Grafana + Alertmanager<br/>+ alert-translator + node_exporter]
    PHONE[Phone]
    MAC[MacBook<br/>Wi-Fi: 192.168.31.x AirFiber<br/>Ethernet: 192.168.50.x TP-Link<br/>admin workstation]
    HOME[Other home devices<br/>on 192.168.31.0/24]

    INET --- JIO
    JIO --- HOME
    JIO --- BULB
    JIO -- Wi-Fi --- MAC
    JIO -- AirFiber LAN → TP-Link WAN --- TPL
    TPL -- "LAN port (100 Mbps uplink)" --- SW
    SW -- Ethernet gigabit --- HP
    SW -- "USB-C gigabit NIC" --- PVE2
    SW -- Ethernet gigabit --- PVE3
    TPL -. backup Wi-Fi .- MAC
    HP --- TSLXC
    HP --- WIZLXC
    HP --- PIHOLE
    HP --- FUTURE
    PVE3 --- PIHOLE2
    TPL -. DHCP hands out Pi-hole as DNS .- PIHOLE
    TPL -. DHCP hands out pihole2 as secondary DNS .- PIHOLE2
    INET --- VPS

    WIZLXC -. unicast UDP via NAT .- BULB
    MAC -. audio envelope UDP .- WIZLXC

    HP -. tailnet .- VPS
    HP -. tailnet .- PHONE
    MAC -. tailnet .- VPS
    MAC -. tailnet .- PHONE
    VPS -. tailnet .- PHONE
```

**Notes**

- DHCP runs on the AirFiber for 192.168.31.0/24 and on the TP-Link for 192.168.50.0/24 — never two DHCP servers in the same subnet.
- Home devices on 192.168.31.0/24 cannot reach the lab subnet directly; access from the phone goes over the tailnet.
- The Mac is dual-homed: AirFiber Wi-Fi for everyday internet (192.168.31.x), USB-Ethernet dongle into the TP-Link when lab admin access is needed (192.168.50.x). Service Order on the Mac keeps Wi-Fi as the default internet route so sites still load while plugged into the TP-Link.
- HP reserved at 192.168.50.10 on the TP-Link (MAC `c8:d9:d2:93:53:93`). Pi-hole reserved at 192.168.50.5. Both outside the DHCP pool (.100–.199). Reservations are the source of truth; static configs inside guests are avoided (bit us when the subnet changed — see context changelog 2026-10-14).
- **pve3 (Dell Optiplex Micro)** is on the lab subnet at `192.168.50.101` (DHCP with TP-Link reservation) via the SG108E switch. On the tailnet since 2026-12-27 (key expiry off). node_exporter running, scraped by Prometheus as `pve3.mancave.lab:9100`. Hosts pihole2 (LXC 201) on Dell local-lvm — deliberately on separate storage from NFS so DNS survives ASUS/NFS failure. Part of the 3-node cluster `mancave` (formed 2026-12-27).
- **NFS shared storage** on the ASUS: `nfs-shared` LV (200 GB, ext4) exported at `/export/shared`, mounted at `/mnt/nfs-shared` on all three nodes (fstab persistent). Registered in Proxmox as `nfs-shared` storage (images, rootdir, vztmpl, backup). ASUS `data` thin pool resized to 50 GB; ~576 GB free in VG. NFS-backed LXC migration tested at 3 seconds (config-only move vs 55 seconds for local-lvm copy). NFS is SPOF: ASUS down → NFS-backed containers freeze.
- **SG108E gigabit switch** sits between the TP-Link router and all three Proxmox hosts. The uplink from a TP-Link LAN port to the switch is 100 Mbps (TP-Link's 10/100 ports are the ceiling); host-to-host traffic through the switch is gigabit. Flat L2 on 192.168.50.0/24, no VLANs configured. VLAN-capable if needed later.
- **ASUS (pve2) has no Ethernet port.** It uses a TP-Link UE300C USB-C gigabit adapter (Realtek RTL8153) on the USB 3.2 Gen 1 port; the Linux NIC name is `enx<MAC>`, not `nic0`, so `bridge-ports` in `/etc/network/interfaces` must name it explicitly (runbook 08 gotcha 2). pve2 is static at `192.168.50.11/24` (outside the DHCP pool) with a TP-Link reservation for the adapter's MAC as a guard, and a Pi-hole local record for `pve2.mancave.lab`. **Link speed is now gigabit** through the SG108E switch (previously 100 Mbps when directly on the TP-Link's 10/100 port). pve2 joined the tailnet on 2026-12-13, so it is reachable remotely directly as well as through the `ts` LXC's subnet route.
- TP-Link must be on its **WAN port** (not a LAN port) for it to actually route/NAT; this bit us during setup.
- **Lab DNS = Pi-hole.** TP-Link DHCP hands out `192.168.50.5` as Primary DNS and, since 2026-12-13, `192.168.50.6` (`pihole2`, on pve2) as Secondary; Tailscale Split DNS for `mancave.lab` lists both. The secondary was left blank until a lab replica existed, because a public secondary would be hit unpredictably and break lab-name resolution. Both Pi-holes hold the same local records from `services/pihole/hosts` (pve, pve2, pihole, pihole2, ts, wizmood, vps); everything else forwards to Cloudflare. Failover was checked by stopping pihole #1: lookups kept resolving through pihole2. **`pihole2` has a static address set in its Proxmox config** (a deliberate exception to "no static configs in guests": the TP-Link kept re-issuing an old DHCP lease despite the reservation, see runbook 09 gotcha 1), and the reservation stays as a guard. Records are reproducible from `services/pihole/hosts` in the repo. The AirFiber side (192.168.31.x) is unaffected — home devices and the WiZ bulb still use whatever the AirFiber hands them.
- TP-Link's own 2.4 GHz Wi-Fi (SSID `mancave-lab`) is enabled as a backup path to reach `192.168.50.x` from the Mac or phone when no cable is at hand. Not fast (10/100 and 2.4 GHz only), but useful when the dongle isn't plugged in.
- Put the AirFiber, TP-Link and HP on the same inverter/UPS circuit — otherwise a power cut takes connectivity down with the host.
- Double NAT itself isn't a problem for inbound: CGNAT upstream already blocks that regardless of local NAT layering. Cat 6 is sufficient for both runs (TP-Link's 10/100 ports are the actual ceiling).
- **Cross-subnet unicast works, broadcast doesn't.** The `wizmood` LXC (192.168.50.x) reaches the WiZ bulb (192.168.31.215) by unicast UDP on port 38899; the TP-Link NATs the packets out its WAN interface and the bulb replies to the NAT'd mapping. WiZ broadcast discovery to `255.255.255.255` dies at the TP-Link, which is why the bulb's IP is hardcoded in the service config. The home side cannot initiate anything *back* into the lab subnet — same NAT, opposite direction — which is the de facto IoT isolation. Lab → home is wide open, though; a compromised LXC can scan 192.168.31.0/24 freely, hence the `wizmood` LXC's nftables egress whitelist.
- **Audio tap over the lab subnet.** When active, the Mac runs a Python script that reads a BlackHole loopback device and ships a 20 Hz RMS envelope to `wizmood` on UDP 38900. Nothing crosses subnets for this path — Mac must be plugged into the TP-Link via its Ethernet dongle (lab-side) for packets to reach the LXC. 32 bytes/pkt × 20/s ≈ 640 B/s. Rate-limited at the LXC firewall to 60 pkt/s per source.

## Tailnet overlay (logical)

*Independent of physical wiring. Shown separately because the tailnet cuts across whichever physical layout is current. Both the HP host and the `ts` LXC are tailnet peers in their own right — two independent paths into the box.*

```mermaid
graph TB
    subgraph Tailnet
        VPS[VPS]
        PHONE[Phone]
        MAC[MacBook<br/>owner's daily driver]
        TSLXC[LXC 101: ts<br/>on HP Pavilion<br/>verified 2026-10-13<br/>re-IP'd 2026-10-14]
        HP[HP Pavilion host<br/>pve.mancave.lab<br/>joined — see context changelog]
        PVE2[pve2 host<br/>pve2.mancave.lab<br/>joined 2026-12-13<br/>key expiry off]
        PVE3[pve3 host<br/>pve3.mancave.lab<br/>joined 2026-12-27<br/>key expiry off]
    end

    VPS --- PHONE
    VPS --- MAC
    PHONE --- MAC
    TSLXC --- VPS
    TSLXC --- PHONE
    HP --- VPS
    HP --- PHONE
    HP --- MAC
    PVE2 --- HP
    PVE3 --- HP
    PVE3 --- VPS
    TSLXC -. same physical box .- HP

    classDef done stroke:#2a2,stroke-width:2px
    class TSLXC done
    class HP done
    class PVE2 done
    class PVE3 done
```

**Resolved:**

- **HA DNS (2026-12-13).** Second Pi-hole (`pihole2`, LXC 201 on pve2, `192.168.50.6`) deployed from the same `hosts` file; TP-Link DHCP Secondary DNS and the Tailscale Split DNS rule both list it. Failover verified by stopping pihole #1 (lookups still resolved). See runbook 09.
- **pve2 joined the tailnet (2026-12-13).** Independent peer, so it stays reachable if the `ts` LXC dies. `tailscale ping pve` shows a direct LAN path (2 ms). Key expiry is disabled and `--accept-dns` is decided yes, matching the HP. `RouteAll` stays false: the `192.168.50.0/24` route is unnecessary on a node already on that subnet. Auto-update choice still open.
- **Tailscale in an LXC.** Unprivileged `ts` LXC (vmid 101, hostname `ts.mancave.lab`, shows truncated as `ts` on the tailnet — expected Tailscale behavior). Verified via `tailscale status` listing it alongside VPS and phone, and a successful round-trip `tailscale ping` to another peer. Session was re-authed on 2026-10-14 after the subnet cutover temporarily knocked it offline.
- **Tailscale on the HP host itself.** Host is now a first-class tailnet peer in its own right, independent of the `ts` LXC. If the LXC dies, remote access to the host still works — and vice versa. The `same physical box` dashed edge in the diagram is informational: both nodes happen to run on the same hardware but neither depends on the other for tailnet connectivity.

- **Subnet router (HA since 2026-12-26).** `ts` LXC and `pve2` (ASUS) both advertise `192.168.50.0/24` to the tailnet; VPS accepts routes. Tailscale fails over automatically — tested by stopping the `ts` LXC and confirming Grafana stayed reachable from outside the LAN via the ASUS route. `pve2` has `net.ipv4.ip_forward=1` persisted in `/etc/sysctl.d/99-tailscale-forward.conf`. This is how Prom on the VPS scrapes lab targets (`pve.mancave.lab`, `pihole.mancave.lab`, etc. resolve via Split DNS → Pi-hole, then route via ts or pve2). See runbook 07 Quest 1 (resolved 2026-11-11).
- **Tailscale Split DNS**: `*.mancave.lab` queries routed to Pi-hole (`192.168.50.5`) from any tailnet device. Phone over cellular can resolve lab names via tailnet (resolved 2026-11-11).
- **ts LXC as scrape intermediary + probe origin**: blackbox_exporter listens on ts:9115 and probes public targets from the home-ISP vantage. All lab scrapes transit through ts's subnet route (resolved 2026-11-20 / 2026-11-27).

**Still open:**

- ~~3-node cluster formation~~ — **done 2026-12-27.** Cluster `mancave` formed: pve + pve2 + pve3, quorum 2 of 3, knet transport, secure auth.
- ~~NFS shared storage~~ — **done 2026-12-28.** 200 GB on the ASUS, mounted on all three nodes, registered in Proxmox. Migration tested (3 seconds for NFS-backed LXC).
- **Proxmox HA for app-tier workloads** — fencing infra ready (softdog + watchdog-mux + quorum on all 3 nodes). HA reserved for app-tier services, not DNS/subnet routing (those are redundant at their own layer: dual piholes on separate nodes/storage, dual Tailscale subnet routers with auto-failover). Keepalived VIP for DNS is a nice-to-have.
- **Fix pihole1 upstream DNS** — ISP blocks `1.1.1.1`; pihole2 switched to Google DNS (`8.8.8.8`/`8.8.4.4`), pihole1 still on Cloudflare (degraded, falls back to `1.0.0.1`).
- **pve3 follow-ups** — auto-update choice TBD, no LXCs yet.
- **Tier 2 service discovery** — move DHCP from TP-Link to Pi-hole/dnsmasq so DNS follows leases automatically. HA DNS itself is done (see Resolved, runbook 09).
- **pihole2 follow-ups** — no node_exporter or pihole-exporter on it yet, so `HostDown`/`PiholeDown` do not cover it; no settings sync between the two Pi-holes (records are shared via `hosts`, but blocklists and settings can drift); re-run the failover test from the `wizmood` LXC, where a `getent` looked stuck during the first test (unexplained, likely the normal resolver delay). Both resolvers share one TP-Link and one inverter, so this covers node/Pi-hole failures, not a power or router outage.
- **Multi-vantage monitoring** — second blackbox on the VPS (or external) to triangulate "target down" vs "path from home down" when checkpoint probes dip. See context.md Learning backlog (filed from Quest 6 mtr investigation).
- **Dead-man's-switch for VPS/Prom outages** — in-stack alerts can't fire when the stack itself dies. Likely addressed by the second Proxmox node running a tiny external Prom that watches the main one.
- **Pi-hole app password** — `/etc/pihole_exporter/pihole_password` on the pihole LXC currently contains the admin password; generate a scoped app password via `POST /api/auth/app` and swap. See runbook 07 Quest 7.

**Known gap (not a topology issue, but relevant context):** no root password or SSH is set up on the `ts` LXC yet — only reachable via `pct enter` from the Proxmox host console. The host being on the tailnet directly means this gap is less urgent (you can reach the host via tailnet SSH, then `pct enter` from there) but still worth closing. Tracked in `context.md`.

## Changelog

| Date | Change |
| --- | --- |
| 2026-12-28 | **NFS shared storage live on the ASUS.** `nfs-shared` LV (200 GB ext4) exported via NFS, mounted at `/mnt/nfs-shared` on all three nodes (fstab persistent), registered in Proxmox as `nfs-shared` storage. ASUS `data` thin pool resized from 794 GB to 50 GB; pihole2 backed up and restored. Migration test: NFS-backed LXC migrated in 3 seconds (config-only). ISP blocks `1.1.1.1`; pihole2 upstream switched to Google DNS. pihole1 still degraded on Cloudflare. "Still open" gains fencing/HA and pihole1 DNS fix items. |
| 2026-12-27 | **3-node Proxmox cluster `mancave` formed.** Cluster open item resolved. pve3 added to tailnet overlay with `done` styling. See context.md changelog for full detail. |
| 2026-12-26 | **Dell Optiplex `pve3` + SG108E gigabit switch added.** New `PVE3` node and `SW` (TP-Link SG108E) in the current diagram. All three hosts now connect through the switch at gigabit; TP-Link uplink to the switch is 100 Mbps. PVE3 (192.168.50.101 DHCP reserved) not yet on the tailnet (no tailnet overlay entry). HP version bumped to PVE 9.3.1. ASUS link speed updated from 100 Mbps to gigabit. "Still open" gains cluster formation and pve3 bring-up items. DNS record added to `services/pihole/hosts`; Prometheus scrape target pre-added in `prometheus.yml`. |
| 2026-12-26 | **HA subnet routing.** `pve2` (ASUS) now advertises `192.168.50.0/24` alongside the `ts` LXC, giving two independent subnet routers. IP forwarding enabled and persisted on pve2 (`/etc/sysctl.d/99-tailscale-forward.conf`). Failover tested: stopped the `ts` LXC, Grafana stayed reachable from outside the LAN via pve2's route, alerts fired only for the LXC itself and its blackbox exporter (expected). pve2 node label updated; subnet-router resolved entry rewritten for HA. |
| 2026-12-13 | **Second Pi-hole `pihole2` added (HA DNS).** New `PIHOLE2` node (LXC 201 on pve2, `192.168.50.6`) with an edge from pve2 and a dashed DHCP edge from the TP-Link; `FUTURE` trimmed to the CI server LXC only. Lab DNS note rewritten: Secondary DNS is now `.6` (previously deliberately blank), Split DNS lists both, `pihole2` documented as a static-address exception. "Still open" HA DNS entry replaced by a Resolved entry plus a `pihole2` follow-ups entry (no exporters, no settings sync, wizmood re-test). pve2's tailnet note updated. See runbook 09. |
| 2026-12-13 | **pve2 joined the tailnet.** `PVE2` added to the tailnet overlay as a first-class peer (`done` styling) with an edge to the HP. Prometheus scrapes it as `pve2.mancave.lab:9100` (noted on the node label). Intro wording updated; Resolved list gains a pve2 entry. |
| 2026-12-05 | **Second Proxmox host `pve2` added.** New `PVE2` node in the current diagram (ASUS X515JA, PVE 9.3.1, 192.168.50.11 static) with a physical edge from the TP-Link labelled as a USB-C gigabit NIC capped at 100 Mbps by the router's ports. "Planned" placeholder trimmed: second Proxmox node removed, second Pi-hole now noted as targeting pve2. New note explaining the no-Ethernet/USB NIC setup, `enx<MAC>` naming and the static + reservation + Pi-hole record trio. HA DNS open item updated to point at pve2. Tailnet overlay unchanged: pve2 is not yet a peer. As-of date bumped to 2026-12-05. |
| 2026-11-28 | **Observability stack landed (runbook 07 — Operation Eyes Everywhere complete).** Current diagram updated: `ts` LXC now annotated as subnet router advertising `192.168.50.0/24` + blackbox_exporter + node_exporter; `pihole` LXC gains `node_exporter + pihole-exporter :9617`; HP gains `node_exporter :9100`; VPS gains `Prom + Grafana + Alertmanager + alert-translator + node_exporter`; "Future LXCs" placeholder tightened to name the actual planned ones (second Pi-hole, CI server, second Proxmox node). Tailnet-overlay "Still open" section rewritten: subnet router / Split DNS / scrape-intermediary role promoted to resolved rows with dates and runbook pointers; new open items added for HA DNS, multi-vantage monitoring, dead-man's-switch, and the Pi-hole app-password follow-up. As-of date bumped to 2026-11-28; intro paragraph expanded to one-sentence observability summary. |
| 2026-10-19 | Pi-hole LXC (103, 192.168.50.5) added to the current diagram, with a new dashed "DHCP: DNS=192.168.50.5" edge from TP-Link to the LXC making the service pattern explicit. HP reservation at `.10` promoted from "planned" to done in the HP node label. The "Future LXCs" placeholder trimmed (Pi-hole removed from the list). Notes updated: the earlier "if the AirFiber blocks custom DNS…" entry replaced with a concrete description of the Pi-hole DNS setup — Primary = `.5`, Secondary deliberately blank, local records sourced from `services/pihole/hosts`, AirFiber side unaffected. HP/Pi-hole reservation note consolidated into one line referencing the "don't hardcode in guest configs" lesson. "Still open: subnet router" tightened — Pi-hole landing makes the phone-reaches-lab-DNS question concrete and names split-DNS as the next step. |
| 2026-10-18 | `wizmood` LXC (102) added to current diagram alongside the existing `ts` LXC; previously-unnamed VMs/LXCs block split into three nodes — `ts`, `wizmood`, and "Future LXCs" placeholder. New BULB node on the home subnet (192.168.31.215) with a dashed "unicast UDP via NAT" edge from `wizmood`. New dashed edge from Mac to `wizmood` for the audio-envelope UDP feed. Notes section adds entries explaining cross-subnet unicast vs. broadcast behaviour and the audio-tap packet shape. |
| 2026-10-14 | HP host joined to the tailnet directly — second tailnet node on the box alongside the `ts` LXC. Tailnet overlay updated: HP node promoted from "not yet joined" (dashed/greyed) to a first-class peer with `done` styling; `same physical box` edge kept but reframed as informational rather than a dependency. "Still open: Tailscale on host" removed from the open-items list. Subnet-router question updated to list both candidates (`ts` LXC or HP host) rather than defaulting to the LXC. New gotcha added for `ip_forward` sysctl. |
| 2026-10-14 | TP-Link cutover complete: "Planned" layout promoted to "Current" with as-of 2026-10-14. "Install-day setup via MacBook Internet Sharing" section removed — captured in runbook_01 and runbook_04. HP now on 192.168.50.x via TP-Link DHCP (reservation at .10 planned). `ts` LXC re-IP'd onto 192.168.50.x via DHCP after its hardcoded 192.168.2.50 broke on the subnet change; Tailscale session re-authed after the outage. Mac added to the current diagram as a dual-homed admin workstation (AirFiber Wi-Fi + TP-Link Ethernet). TP-Link backup Wi-Fi path (SSID `mancave-lab`) added. |
| 2026-10-13 | Tailnet overlay updated: Tailscale LXC (vmid 101) added and marked resolved/verified, replacing the old "planned, not yet joined" placeholder for the HP. Install-day diagram updated to show the LXC and flag the MacBook-dependency limitation explicitly. Planned double-NAT diagram annotated: TP-Link WAN port confirmed, re-IP need for both host and LXC noted, double-NAT/CGNAT and Cat 6 clarified as non-issues. New "still open" note added for the subnet-router question (separate from the now-resolved "where does Tailscale run" question). |
| 2026-10-12 | Initial version: install-day setup via MacBook Internet Sharing, planned double-NAT layout, tailnet overlay |
