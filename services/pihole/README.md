# services/pihole

Reproducible config for the two Pi-hole LXCs that serve DNS for the lab subnet: `pihole` (vmid 103 on the HP, `192.168.50.5`, primary) and `pihole2` (vmid 201 on pve2, `192.168.50.6`, secondary; see runbook 09). Both get the same `hosts` file.

**Source of truth:** `hosts` in this directory. Everything else about Pi-hole (blocklists, upstream resolver, admin password, privacy level) is set once via the installer or the `pihole` CLI and does not need to be tracked here.

## What's here

- `hosts` — local DNS records for the lab (`pve.mancave.lab`, etc.), one record per line. Format: `<ip> <hostname>`.
- `README.md` — this file.

## Pi-hole v6 note

Pi-hole v6 moved local DNS records from `/etc/pihole/custom.list` (plain hosts file) into `/etc/pihole/pihole.toml`'s `dns.hosts` TOML array. The old file still exists on disk but isn't wired into dnsmasq on fresh v6 installs — writing to it does nothing. All deploys below go through `pihole-FTL --config dns.hosts`.

## Deploy

From the repo root on the Mac:

```bash
# Build the dns.hosts JSON array from hosts, excluding comments/blank lines.
HOSTS_JSON=$(awk 'NF && $1 !~ /^#/ {printf "\"%s %s\",", $1, $2}' services/pihole/hosts \
             | sed 's/,$//' | sed 's/^/[/;s/$/]/')

# Deploy to both resolvers. Pass different IPs to target only one.
for ip in 192.168.50.5 192.168.50.6; do
  ssh root@$ip "pihole-FTL --config dns.hosts '$HOSTS_JSON' && pihole reloaddns"
done
```

Always deploy to both, so the two resolvers keep answering lab names identically. Only the records are shared this way; blocklists, upstreams and privacy settings are set per instance and can drift (no sync yet).

Verify from any lab client, against each resolver:

```bash
for ip in 192.168.50.5 192.168.50.6; do
  dig @$ip pve.mancave.lab +short       # expect 192.168.50.10
  dig @$ip pihole2.mancave.lab +short   # expect 192.168.50.6
done
```

## Edits via the admin UI

The admin dashboard (Settings → Local DNS Records) writes directly to `pihole.toml`. Those edits will be **overwritten** the next time this file is deployed. Treat the UI as read-only for records — add them here and redeploy.

## Rollback

```bash
for ip in 192.168.50.5 192.168.50.6; do
  ssh root@$ip "pihole-FTL --config dns.hosts '[]' && pihole reloaddns"
done
```

Clears every local record on both resolvers (drop one IP to clear just one). Pi-hole falls back to pure upstream resolution for lab names (which won't resolve, since nothing public serves `mancave.lab` — this is the point of the whole thing).
