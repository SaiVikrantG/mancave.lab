# Runbook 09: pihole2 — second Pi-hole on pve2 (DNS redundancy)

**When to use this:** building (or rebuilding) `pihole2` (vmid 201 on `pve2`, `192.168.50.6`), a second Pi-hole so lab DNS survives one resolver or one node going down. Follows runbook 06 (the first Pi-hole) closely; this file records only what differs and what went wrong.

**Prereqs:**
- `pve2` up on the lab subnet and on the tailnet (runbook 08)
- Pi-hole #1 (`192.168.50.5`) serving lab DNS (runbook 06)
- Admin access to the TP-Link UI and the Tailscale admin console
- SSH from the Mac to the lab subnet (dongle, `mancave-lab` Wi-Fi, or the tailnet)
- Repo clean on `main`

**Built:** 2026-12-13.

## Steps

### 1. Pre-checks on pve2

```bash
pvesm status      # expect `local` (dir) and `local-lvm` (lvmthin)
pveam list local  # Debian 13 template present?
pct list          # vmid 201 free?
```

`local` holds templates and backups; `local-lvm` holds guest disks. pve2 had no Debian 13 template, so:

```bash
pveam update
pveam available | grep debian-13
pveam download local debian-13-standard_13.6-1_amd64.tar.zst
```

(Use whatever filename `pveam available` lists; `13.6-1` was current on 2026-12-13.)

### 2. Create the LXC

```bash
pct create 201 local:vztmpl/debian-13-standard_13.6-1_amd64.tar.zst \
  --hostname pihole2 \
  --cores 1 \
  --memory 512 \
  --swap 512 \
  --rootfs local-lvm:4 \
  --net0 name=eth0,bridge=vmbr0,ip=dhcp,firewall=1 \
  --unprivileged 1 \
  --features nesting=0 \
  --onboot 1 \
  --password
pct start 201
pct exec 201 -- ip link show eth0 | awk '/ether/ {print $2}'    # MAC; ours was bc:24:11:d8:9b:ec
```

### 3. Reserve `.6` on the TP-Link, then set it statically

TP-Link UI → DHCP → Address Reservation: `bc:24:11:d8:9b:ec` → `192.168.50.6`, Enabled. `.6` is outside the `.100–.199` pool.

**What went wrong (gotcha 1):** after the reservation was saved, the container kept getting `192.168.50.103` from DHCP. A reboot, a stop/start and `ip addr flush dev eth0` + restarting `systemd-networkd` did not change it. Likely cause (inferred, not confirmed in the router): the TP-Link was still holding an active lease for that MAC, and the flush never sent a DHCP release. Waiting out the lease or rebooting the router would probably have fixed it; we did neither.

**What we did instead:** set the address in the Proxmox config, the same pattern as pve2 (static outside the pool, reservation as a guard):

```bash
pct set 201 --net0 name=eth0,bridge=vmbr0,hwaddr=BC:24:11:D8:9B:EC,ip=192.168.50.6/24,gw=192.168.50.1,firewall=1
pct set 201 --nameserver 192.168.50.5
pct reboot 201
pct exec 201 -- ip -4 addr show eth0      # expect only 192.168.50.6/24
```

This deviates from runbook 06's "no static config in guests". It is accepted here because the static value lives in the Proxmox config, visible in one place, and the reservation prevents the address being given to another MAC. A stale `.103` entry in the router's client list is cosmetic; it expires on its own.

### 4. Base packages and SSH

```bash
pct enter 201
apt update && apt upgrade -y
apt install -y openssh-server curl      # curl is not in the template
sed -i 's/^#*PermitRootLogin.*/PermitRootLogin yes/' /etc/ssh/sshd_config
systemctl restart ssh
echo 'export PATH=/usr/local/sbin:/usr/local/bin:$PATH' >> /root/.bashrc
exit
```

From the Mac: `ssh root@192.168.50.6 'echo ok'`.

### 5. Install Pi-hole (over SSH, not `pct enter`)

```bash
ssh root@192.168.50.6
curl -sSL https://install.pi-hole.net -o basic-install.sh
bash basic-install.sh
```

Choices are identical to runbook 06 step 5: interface `eth0`; custom upstream `1.1.1.1` and `1.0.0.1`; default blocklists; web admin yes; log queries yes; privacy mode 0; IPv6 upstream no; accept the static-IP notice. Then:

```bash
pihole setpassword
pihole status
systemctl is-active pihole-FTL
ss -tlnp | grep -E ':(53|80)\b'
```

**Gotcha 2:** `systemctl is-active lighttpd` reports inactive. This is expected on Pi-hole v6, which (to the best of our knowledge) serves the admin web interface from `pihole-FTL` itself. Runbook 06's `lighttpd` check is a v5 leftover. Check `pihole-FTL` and ports 53/80 instead.

### 6. Deploy the lab records to both resolvers

`services/pihole/hosts` is the source of truth and now includes `192.168.50.6 pihole2.mancave.lab`. From the repo root on the Mac:

```bash
HOSTS_JSON=$(awk 'NF && $1 !~ /^#/ {printf "\"%s %s\",", $1, $2}' services/pihole/hosts \
             | sed 's/,$//' | sed 's/^/[/;s/$/]/')

for ip in 192.168.50.5 192.168.50.6; do
  ssh root@$ip "pihole-FTL --config dns.hosts '$HOSTS_JSON' && pihole reloaddns"
done
```

Smoke test pihole2 directly:

```bash
dig @192.168.50.6 pve.mancave.lab +short       # 192.168.50.10
dig @192.168.50.6 pihole2.mancave.lab +short   # 192.168.50.6
dig @192.168.50.6 vps.mancave.lab +short       # 100.113.225.49
dig @192.168.50.6 open.spotify.com +short      # real IP
dig @192.168.50.6 doubleclick.net +short       # 0.0.0.0
```

### 7. Firewall the LXC

Same ruleset as runbook 06 step 7 (input policy drop; allow lab-subnet ICMP; allow from `192.168.50.0/24` TCP `22, 53, 80, 9100, 9617` and UDP `53`; forward drop; output accept). `9100` and `9617` are the exporter ports, opened in advance; **no exporters are installed on pihole2 yet**, so they stay closed until something listens.

```bash
nft -c -f /etc/nftables.conf && echo "syntax OK"
systemctl restart nftables          # restart, not enable --now (runbook 06 gotcha)
systemctl enable nftables
nft list ruleset
```

From the Mac, `nc -zv 192.168.50.6 22`, `53` and `80` succeed; `nc -zvw 2 192.168.50.6 443` and `8080` time out.

### 8. Lock down SSH

```bash
# Mac
ssh-copy-id root@192.168.50.6
ssh -o PreferredAuthentications=publickey root@192.168.50.6 'echo key-auth works'

# LXC, only after the test above succeeds
sed -i 's/^PermitRootLogin yes/PermitRootLogin prohibit-password/' /etc/ssh/sshd_config
systemctl restart ssh
```

Check that a password attempt is now refused: `ssh -o PubkeyAuthentication=no -o PreferredAuthentications=password root@192.168.50.6`. `pct enter 201` from pve2 is the fallback if locked out.

### 9. Advertise both resolvers

Only after the smoke test in step 6 passes, so no client is told about a resolver that isn't ready:

- **TP-Link UI → DHCP Settings:** Primary DNS `192.168.50.5`, Secondary DNS `192.168.50.6`. Existing leases keep the old DNS until they renew.
- **Tailscale admin console → DNS:** add `192.168.50.6` as a second nameserver for the `mancave.lab` Split DNS rule, next to `.5`.

Refresh a lab client's lease (Mac: `sudo ipconfig set enX BOOTP && sudo ipconfig set enX DHCP`, then `scutil --dns | grep nameserver`; LXCs: renew their DHCP lease or `pct reboot`) and confirm both servers are listed.

### 10. Failover test

```bash
# on pve (the HP)
pct stop 103
# from a client that has both resolvers
dig pve.mancave.lab +short
dig open.spotify.com +short
# afterwards
pct start 103
```

Result on 2026-12-13: with pihole #1 stopped, other hosts kept resolving lab and public names through pihole2. Stopping `.5` also fires the Pi-hole/host alerts and the ntfy notifications; that is expected.

## Verification

- `pihole status` and `systemctl is-active pihole-FTL` on pihole2
- `dig @192.168.50.6` returns the same lab records as `@192.168.50.5`
- `nc` checks from step 7 behave as described
- `scutil --dns` (or `cat /etc/resolv.conf`) on a refreshed client lists both `.5` and `.6`
- Failover test passes with `.5` stopped
- `pct reboot 201`, wait 20 s, DNS resolves again

## Rollback

- **Back out of redundancy:** clear Secondary DNS in the TP-Link DHCP settings and remove `192.168.50.6` from the Tailscale Split DNS rule. Clients drift back to `.5` only as leases renew.
- **Remove the replica:** `pct stop 201 && pct destroy 201` on pve2, delete the TP-Link reservation, remove the `pihole2` line from `services/pihole/hosts` and redeploy to `.5`.

## Gotchas learned the hard way

1. **DHCP kept returning the old address after the reservation was saved.** See step 3. Cause is probably a stale lease on the router; a static address in the Proxmox config sidesteps it.
2. **`lighttpd` is not used on Pi-hole v6.** Don't check it; check `pihole-FTL` and ports 53/80.
3. **`ip addr flush` does not release a DHCP lease.** It removes the address locally and tells the router nothing.
4. **The template has no `curl`.** Install it before downloading the Pi-hole installer.
5. **Don't advertise a resolver before it is tested.** A dead secondary can cause random multi-second delays on some clients (step 9 ordering).

## Open items after this runbook

- [ ] No exporters or Prometheus targets for pihole2, so `HostDown` and `PiholeDown` do not cover it. Add node_exporter (`:9100`) and pihole-exporter (`:9617`) and scrape both. Ports are already open in the firewall.
- [ ] No settings sync. Records come from `hosts`, but blocklists, upstreams and privacy settings can drift. Compare periodically, or add Teleporter / `nebula-sync`.
- [ ] Re-run the failover test from the `wizmood` LXC: a `getent` there looked stuck during the first test and its `resolv.conf` was never inspected. Likely just the ~5 s resolver delay, but unconfirmed.
- [ ] Both resolvers share one TP-Link and one inverter: this covers node and Pi-hole failures, not a power or router outage.
- [ ] Parameterize the deploy script in `services/pihole/README.md` (hard-coded to `.5`).
