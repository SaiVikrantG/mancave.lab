# Runbook 07: Lab observability — Prom + Grafana + Alertmanager on the VPS

**When to use this:** standing up end-to-end monitoring that covers the lab (HP + LXCs, over the tailnet) and the VPS itself (host + chckpoint stack), with alerts routed to ntfy. Also the first "lab watches VPS" link via blackbox_exporter on an LXC probing chckpoint's public URL.

**Prereqs:**
- Pi-hole LXC live (runbook 06), HP + `ts` LXC + VPS all on the tailnet
- chckpoint already deployed on the VPS via docker-compose (same pattern we're matching)
- Admin access to the Tailscale admin console (to approve advertised routes)
- Repo clean on `main`

**Not covered (deliberately):** cAdvisor, Loki, VPS Pi-hole replica, a second Prometheus on the lab, Pushgateway (slot reserved, uncomment when a benchmark run is actually imminent), chckpoint repo edits (`/metrics` exposure + Caddy admin — pattern documented at the end of this runbook, wiring is done in the chckpoint repo).

**Expected time:** 3–4 hrs if you don't get stuck; more if the Tailscale route approval or ntfy webhook misbehave.

# Operation: Eyes Everywhere

A monitoring adventure in 3 acts, 9 quests, and 1 real boss fight (a self-induced alert).
**Class:** Homelab Journeyman (Lv. 6 — just dinged after Pi-hole)
**Party:** you, the HP, the `ts` LXC, the VPS, and chckpoint standing in the back pretending it exposes `/metrics` already
**Final boss:** The Silent Oracle, who stores every truth but refuses to tell you when it changes *— defeated 2026-11-28* ✅
**Reward:** a Grafana you can open from your phone showing graphs of everything, and a phone that buzzes when something's on fire. *— claimed* 🏆

## 🎒 Loadout check

- [ ] Pi-hole LXC live (runbook 06), HP + `ts` LXC + VPS all on the tailnet (+10 XP for being here)
- [ ] chckpoint already deployed on the VPS via docker-compose (same pattern we're matching)
- [ ] Admin access to the Tailscale admin console
- [ ] Repo clean on `main`
- [ ] A drink. Still non-negotiable.

**Not covered (deliberately):** cAdvisor, Loki, VPS Pi-hole replica, a second Prometheus on the lab, Pushgateway (slot reserved, uncomment when a benchmark run is actually imminent), chckpoint repo edits — `/metrics` exposure + Caddy admin pattern is documented at the end of this runbook, wiring is done in the chckpoint repo.

## 🗺️ Quest map

| Act | # | Quest | Done |
|---|---|---|---|
| I | 1 | Open the Gate (subnet router on `ts`) | [x] |
| I | 2 | Raise the Watchtower (Prom + Graf + AM compose stack on VPS) | [x] |
| I | 3 | Plant the Sensors (node_exporter × 4; wizmood skipped) | [x] |
| I | 4 | Wire the Nerves (scrape config + placeholder jobs) | [x] |
| I | ⚔️ | **Mini-boss:** every target green on Prom's `/targets` page | [x] |
| II | 5 | Paint the Walls (community dashboards 1860, Caddy, Go) | [x] |
| II | 6 | Watch Outward (blackbox_exporter — first lab-watches-VPS link) | [x] |
| II | 7 | Count the Queries (`eko/pihole-exporter`) | [x] |
| III | 8 | Teach the Oracle to Speak (Alertmanager rules + ntfy) | [x] |
| III | ⚔️ | **Boss:** induce a real alert, phone buzzes, oracle wakes you | [x] |
| III | 9 | Mark the Timeline (Grafana annotations from CLI) | [~] *deferred* |
| III | 🎁 | Loot collection (topology + context + commit) | [x] |

---

## 🗺️ ACT I — "Lay the Pipes"

*Everything in this act is reversible. The stack exists but nothing on your phone depends on it yet. You can rage-quit any time.*

### 🎯 Quest 1 — Open the Gate (+100 XP)

**Objective:** teach `ts` to carry traffic for `192.168.50.0/24`, so the VPS (and the rest of the tailnet) reaches lab IPs directly over the overlay.

**Why `ts` and not the HP host:** the LXC is already the designated "network stuff" node — its whole reason for existing is Tailscale. Blast radius of a routing bug or a reauth stays inside vmid 101; the host stays "just the hypervisor." Downside: `ts` becomes load-bearing for VPS→lab scraping. Mitigated by the fact that if `ts` dies, HP probably died with it. Re-evaluate this choice if you later add bulk tailnet transfer (restic, Jellyfin, Loki).

**Three moves:**

1. Flip the kernel's forwarding switch for v4 and v6, in a drop-in under `/etc/sysctl.d/` so it survives reboots. Apply without a reboot.
2. On `ts`, tell `tailscaled` to advertise `192.168.50.0/24`. Keep MagicDNS off (`--accept-dns=false`) — Pi-hole owns resolv.conf on this LXC, don't let Tailscale touch it.
3. Approve the route in the Tailscale admin console (routes advertised ≠ routes approved — a human has to tick the box). Then on the VPS, consume routes with `--accept-routes`.

**Boss mechanic 1 — the silent dropper.** `tailscale up --advertise-routes` does **not** flip the `ip_forward` sysctl. Advertise without forwarding = Tailscale happily tells the tailnet "I'm your gateway," then the kernel drops every packet. No error, no log line screaming. First symptom is `tailscale ping` from VPS timing out. Set the sysctl *first*, verify with `sysctl` *before* running `tailscale up`.

**Boss mechanic 2 — the flag-eater.** `tailscale up` **replaces** the flag set, it doesn't merge. If `ts` already runs with any flags (SSH, exit-node, tags, hostname override), re-pass them in the advertise-routes command or they vanish. Check the current flags first — `tailscale status --json | jq '.Self'` is one way to find them, or `grep ExecStart /etc/systemd/system/tailscaled*` for a historical hint.

**Boss mechanic 3 — the admin console tick.** Advertising only *offers* the route. Until a human approves it in the admin console (Machines → `ts` → Edit route settings), no other tailnet peer sees it. If `tailscale status` on the VPS shows the route listed but packets don't flow, the tick is the thing to check.

**Achievement 🏆 "Route Approved"** — the admin console shows `192.168.50.0/24` ticked on `ts`, and `tailscale status` on the VPS lists `ts` as a subnet router.

**⚔️ Verification (the actual test, not just the UI):**

From the VPS:
- `tailscale ping 192.168.50.10` succeeds, output should name `via 192.168.50.0/24 subnet route from ts`. If it says `via DERP` or routes to a `100.x.x.x` address, the subnet route isn't the path being used — recheck console tick and `--accept-routes`.
- `curl -s http://192.168.50.5/admin/` returns Pi-hole admin HTML. ICMP working but TCP not = Tailscale ACL or Proxmox firewall issue, not routing.

From the HP host (sanity — advertising shouldn't touch local routing):
- `ping -c 2 192.168.50.5` still works. If this broke, something went very wrong — rollback.

**Rollback:** untick route in admin console (instant — all peers stop using it). `tailscale down && tailscale up` on `ts` without `--advertise-routes` to clear the offer side. `tailscale up` on VPS without `--accept-routes`. Leave the sysctl file alone, forwarding on an idle LXC is harmless.

**Gotchas vault:**
- `ip_forward` is not auto-set by `--advertise-routes`.
- `tailscale up` replaces flags, doesn't merge. Modern Tailscale (~1.60+) catches this and refuses to proceed unless you either pass `--reset` or re-pass every non-default flag it suggests. Don't rely on this safety net — check `tailscale debug prefs` beforehand anyway.
- Route needs admin console approval before anything flows. `tailscale debug prefs` shows `AdvertiseRoutes`; `PrimaryRoutes` only populates after approval.
- Subnet routes live in a **separate kernel routing table** (table 52 by default) via `ip rule`, not the main table. `ip route` on the accepting peer won't show them — use `ip route show table all | grep tailscale` or just `tailscale ping`.
- Lab-name resolution over the tailnet is a separate problem (Pi-hole isn't on the tailnet). This quest gives IP-level reach only, which is enough — Prom's scrape config will use IPs.
- **UDP GRO warning on subnet routers.** `tailscale up` prints a warning about `rx-udp-gro-forwarding` on the inbound interface. Cosmetic for low-bandwidth lab traffic (~KB/s metrics scrapes). Fix if/when `ts` routes bulk traffic (restic, Jellyfin, Loki). See [tailscale.com/s/ethtool-config-udp-gro](https://tailscale.com/s/ethtool-config-udp-gro).

---

### 🎯 Quest 2 — Raise the Watchtower (+120 XP)

**Objective:** three containers (`prometheus`, `grafana`, `alertmanager`) stand up on the VPS as a sibling docker-compose stack to chckpoint. UIs bound to the tailnet IP (not public). Prom retention 120d. Pushgateway slot commented out for later. Shared docker network with chckpoint so future `/metrics` scrapes work by container name.

**VPS baseline (measured 2026-11-11):** 48G disk, 42G free; 3.8G RAM, 3.2G available; 1 CPU core; no swap; `/var/lib/docker` at 634M. Comfortable headroom for 120d retention + stack footprint.

**Five moves:**

1. **Scaffold the repo structure.** Create `services/prometheus/`, `services/grafana/`, `services/alertmanager/`, and `services/observability/` (hosts the unified compose file). Each service dir holds its own configs (scrape, alerts, provisioning, routing); the compose file in `observability/` references them via relative mounts. Commit to repo.
2. **Write the configs** — minimal first-pass:
   - `prometheus/prometheus.yml`: one job scraping Prom itself (self-scrape). Scrape config for node_exporters and placeholder jobs lands in Quest 4.
   - `prometheus/alerts/`: empty directory with a `.gitkeep` — rules land in Quest 8.
   - `grafana/provisioning/datasources/prometheus.yml`: Prom as the default datasource, pointing at `http://prometheus:9090` (docker network name).
   - `grafana/provisioning/dashboards/`: provider config; dashboard JSONs land in Quest 5.
   - `alertmanager/alertmanager.yml`: skeleton with a null receiver (we wire ntfy in Quest 8).
3. **Write the compose file.** All three services, shared docker network (`observability_net`), tailnet-IP port binding (`100.113.225.49:<port>:<port>`), named volumes for persistence (`prom-tsdb`, `grafana-data`, `am-data`). Restart policy `unless-stopped`. Retention flag: `--storage.tsdb.retention.time=120d --storage.tsdb.retention.size=25GB` (size cap as safety net).
4. **Sync to VPS and bring up.** `scp -r services/` or git pull on the VPS; `docker compose -f services/observability/docker-compose.yml up -d`; watch for pull/start errors.
5. **Verify each UI over tailnet.** From the Mac on tailnet (not public!): `curl` and browser-check `http://100.113.225.49:9090` (Prom), `:3000` (Grafana — first-login `admin`/`admin`, forced password change), `:9093` (Alertmanager). Confirm docker network has chckpoint reachable (join the network; verify DNS resolution of chckpoint container name).

**Boss mechanic 1 — port binding.** docker-compose's default `ports: - "9090:9090"` binds to `0.0.0.0` (all interfaces), making Prom reachable publicly on `:9090`. The firewall currently drops public traffic to `9090` (we saw `nmap` only shows 80/443 as open), so it'd "work" — but relying on the firewall as the only barrier is bad defense-in-depth. Explicitly bind to the tailnet IP: `ports: - "100.113.225.49:9090:9090"`. Then even if the firewall is misconfigured later, the port isn't on `eth0` to begin with.

**Boss mechanic 2 — Grafana first-login dance.** Default creds are `admin`/`admin`. Grafana forces a password change on first UI login. If you miss that step and the container restarts mid-way, you may need to reset via `grafana-cli admin reset-admin-password <newpass>` inside the container. Set the password immediately after first login.

**Boss mechanic 3 — Prom config reload (updated 2026-11-17).** **DO NOT rely on `docker exec prometheus kill -HUP 1` after a `git pull`.** Reason: bind-mounted single files use inode-level binding. When `git pull` (or any editor's atomic-replace save) rewrites `prometheus.yml`, the file's **inode changes** — the host path points at a new inode while the container's bind mount still points at the orphaned old one. SIGHUP then reloads the old content silently. Hashes between host and container diverge and `/targets` shows stale config. **Fix:** `cd services/observability && docker compose restart prometheus` after `git pull`. Same recipe for Alertmanager after AM config changes. Grafana already requires a restart for provisioning changes. One uniform "restart after pull" rule for all three. SIGHUP still works if you edit the file *in place* preserving the inode (e.g. `cat new > existing` or `vim` with `:set backupcopy=yes`), but git pull doesn't, so assume restart.

**Boss mechanic 4 — shared docker network with chckpoint.** For Prom to scrape chckpoint by container name later (`checkpoint:8080/metrics`), both stacks must be on the same docker network. Either declare the network as `external: true` in the observability compose file (if chckpoint created it) or add chckpoint to a network created by observability. Pick one; document which.

**Achievement 🏆 "Three Towers Up"** — all three UIs load over tailnet, Prom's `/targets` shows its self-scrape as UP, Grafana has Prom as a provisioned datasource, Alertmanager status page loads.

**⚔️ Verification:**

- [ ] `docker compose ps` on VPS shows all three services `Up` and healthy
- [ ] `curl -sf http://100.113.225.49:9090/-/healthy` returns 200 (Prom healthy)
- [ ] `curl -sf http://100.113.225.49:3000/api/health | jq .database` returns `"ok"` (Grafana healthy)
- [ ] `curl -sf http://100.113.225.49:9093/-/healthy` returns 200 (AM healthy)
- [ ] `nmap -Pn -p 9090,3000,9093 200.141.5.77` from Mac shows all three as **filtered or closed** (not `open`) — proves nothing leaked to public
- [ ] `docker exec prometheus wget -qO- http://checkpoint:<port>/healthz` reaches chckpoint by container name (network wiring works)
- [ ] Grafana shows Prom as default datasource under Configuration → Data sources, with green "working" check

**Rollback:** `docker compose down -v` in `services/observability/` tears it all down including volumes. No changes to chckpoint's own compose required if we got the network wiring right. Firewall stays unchanged (never opened new public ports).

**Gotchas vault:**
- Binding to a specific IP requires that IP to exist on the host *when the container starts*. If Tailscale isn't up yet at Docker boot time, the container fails to start. Fix: `depends_on` won't help cross-service; instead, make Tailscale a `systemd` dependency of `docker.service`, or use `0.0.0.0` + firewall + explicit nftables rule.
- Grafana + SQLite (default) is fine for a lab; don't switch to Postgres unless you have a reason.
- Alertmanager without a route = silently drops alerts. Our skeleton uses a null receiver, which logs-but-discards — good for Quest 2, replaced in Quest 8.
- Prom's `--storage.tsdb.retention.size=25GB` is a secondary cap; `--retention.time=120d` is the primary. Whichever hits first wins. We set both as defense.
- `docker compose` (v2, no hyphen) vs `docker-compose` (v1, hyphenated) — use v2 on anything modern. Both work if installed; the configs are identical.
- **Don't guess image tags.** Plausible-looking versions (`grafana/grafana-oss:13.3.1` when the real latest is `13.0.2`) will cascade-fail the whole stack when one pull errors. Verify against `https://hub.docker.com/v2/repositories/<repo>/tags/?page_size=100&ordering=last_updated` — three curl calls in a loop with `jq` filtering to semver tags is faster than a browser visit.
- **Bind-mounted single files + `git pull` = inode trap.** When git atomically renames a file into place, bind mounts bound to the old inode don't follow. The container keeps seeing stale content; SIGHUP then "reloads" the old content. Debug: `md5sum` the file on host vs `docker exec <ctr> md5sum <path>` — mismatch is the signature. Fix: `docker compose restart <service>` after every config pull. Only `cat > file` / in-place edits preserve the inode. Alternative: bind-mount the directory (not the file) — but that can shadow image-shipped defaults; audit before switching.
- **`newgrp <group>`** refreshes group credentials in-place after `usermod -aG <group> <user>`, so the current shell sees the new membership without a logout/login. Spawns a subshell with that group as the primary; `exit` returns to the original shell.
- **Docker group = root-equivalent** via `/var/run/docker.sock`. Any member can mount `/` into a container and escape. Running compose as `vikrant` instead of `root` is a hygiene win (cleaner audit trail, SSH deploy keys stay in `/home/vikrant/.ssh`), not a security win.
- **Sparse-checkout in cone mode** is the clean way to put just one service dir on a VPS. `git sparse-checkout init --cone` + `set services/observability` + `checkout main`. `git pull` only touches the checked-out paths afterward.

### 🎯 Quest 3 — Plant the Sensors (+80 XP)

**Objective:** install `node_exporter` on all five hosts so each exposes host-level metrics (CPU, RAM, disk, network, load, filesystem) on `:9100`. VPS gets it as a docker container alongside the observability stack; lab hosts get it as a systemd binary. Verification per host is `curl :9100/metrics` from the VPS or the Mac over the tailnet — scrape config wiring deferred to Quest 4.

**Per-host approach:**

| Host | Deployment | Firewall step |
|---|---|---|
| **VPS** | docker container on `observability_net`, `pid: host` + mounted `/proc`, `/sys`, `/` read-only | none — docker DNS + tailnet-IP bind |
| **HP (`pve`)** | systemd + binary at `/usr/local/bin/node_exporter`, dedicated `node_exporter` system user | skip — Proxmox firewall layer complicates; trust LAN boundary |
| **ts** | systemd + binary, same pattern as HP | skip — bare LXC, no existing firewall |
| **pihole** | systemd + binary | ✅ amend `/etc/nftables.conf`: add `9100` to the existing `dport { 22, 53, 80 }` set, `systemctl restart nftables` |
| **wizmood** | ⛔ **skipped** | Host-level metrics tell you little about a Spotify-reactive bulb service. Covered in Quest 6 by a blackbox probe against `:8080` (the dashboard — proves "service is responding"). Later, instrument wizmood itself for Spotify API cache stats / audio-tap packet rate / etc. — same pattern as chckpoint's deferred `/metrics` exposure. |

**Five moves (one per host), in order of difficulty:**

1. **VPS** — add `node-exporter:v1.12.1` service to `services/observability/docker-compose.yml`, commit, pull on VPS, `docker compose up -d`.
2. **HP + ts** (shared systemd pattern) — download binary, SHA256-verify, install to `/usr/local/bin/`, create unprivileged `node_exporter` user, drop systemd unit, enable.
3. **pihole** — same systemd pattern + amend nftables.
4. **wizmood** — same systemd pattern + amend nftables.
5. **Verify each target** — `curl -sS http://<host-ip>:9100/metrics | head -5` from Mac returns Prom-format output. All five green = Move 5 done.

**Install recipe for systemd hosts (HP, ts, pihole, wizmood):**

```bash
NE_VERSION=1.12.1
cd /tmp

# Download tarball + checksums together
curl -sSL -O "https://github.com/prometheus/node_exporter/releases/download/v${NE_VERSION}/node_exporter-${NE_VERSION}.linux-amd64.tar.gz"
curl -sSL -O "https://github.com/prometheus/node_exporter/releases/download/v${NE_VERSION}/sha256sums.txt"

# Verify BEFORE extracting — do not proceed if this fails
sha256sum -c sha256sums.txt --ignore-missing
# Expected: node_exporter-X.Y.Z.linux-amd64.tar.gz: OK

tar xzf node_exporter-${NE_VERSION}.linux-amd64.tar.gz
sudo install -o root -g root -m 0755 node_exporter-${NE_VERSION}.linux-amd64/node_exporter /usr/local/bin/node_exporter
rm -rf /tmp/node_exporter-${NE_VERSION}.linux-amd64* /tmp/sha256sums.txt

sudo useradd --system --no-create-home --shell /usr/sbin/nologin node_exporter
```

Then the systemd unit at `/etc/systemd/system/node_exporter.service`:

```ini
[Unit]
Description=Prometheus node_exporter
Wants=network-online.target
After=network-online.target

[Service]
Type=exec
User=node_exporter
Group=node_exporter
ExecStart=/usr/local/bin/node_exporter --web.listen-address=:9100
Restart=on-failure
RestartSec=5
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
PrivateTmp=yes
PrivateDevices=yes

[Install]
WantedBy=multi-user.target
```

Then:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now node_exporter
sudo systemctl status node_exporter --no-pager -l | head -20
```

**Boss mechanic 1 — don't skip the SHA256 check.** `curl` over HTTPS verifies transport, not content. A compromised GitHub release or CDN mirror would still serve a plausible-looking tarball. Download the `sha256sums.txt` from the same release, verify with `sha256sum -c --ignore-missing` **before** extracting or installing. Don't delete the tarball until verification passes. For stricter paranoia levels, use Prometheus's GPG-signed releases — overkill for a homelab but documented in Prometheus's release notes.

**Boss mechanic 2 — the `node_exporter` user has no home and no shell.** `--no-create-home --shell /usr/sbin/nologin` means the service user can never interactively log in, has no writable home dir to persist tooling. Minimal attack surface. If the service is compromised, there's no profile to pivot through.

**Boss mechanic 3 — systemd hardening directives do real work.** `NoNewPrivileges` + `ProtectSystem=strict` + `ProtectHome` + the rest is ~10 extra lines in the unit file that cheaply lock the process to read-only `/`, invisible `/home` and `/root`, no device nodes, no kernel-tunable writes. node_exporter needs none of these so they're free wins.

**Boss mechanic 4 — Prom scrape source IP on lab LXCs.** Scrapes from VPS to `192.168.50.<pihole|wizmood>` arrive via the subnet route from `ts`, so the source IP seen by the target's nftables is `192.168.50.<ts's lease>`, NOT the VPS's tailnet IP. Allow rule must match the lab subnet (`192.168.50.0/24`), not the VPS's `100.113.225.49`.

**Achievement 🏆 "Eyes Across the Lab"** — all five `/metrics` endpoints answer with Prom-format output from the Mac, each `systemctl status node_exporter` is `active (running)`, docker container `Up` on VPS, nftables amendments live on pihole + wizmood.

**Gotchas vault:**
- **Checksum + published sums must both come from the same release URL.** Don't download `sha256sums.txt` from a mirror while the tarball came from GitHub, or vice-versa. Supply-chain verification only works if both sides come from the publisher.
- **`sha256sum -c --ignore-missing` is required** — the published sums file lists hashes for every platform (linux-amd64, darwin-arm64, etc.); without `--ignore-missing`, it errors on every one you didn't download.
- **`systemctl enable --now` first time is fine** — the service wasn't already running, so `--now` actually starts it. Compare to the runbook 06 nftables gotcha where `enable --now` was a no-op because the service was already up.
- **VPS node_exporter container needs `pid: host`** or it only sees its own PID 1 and reports 1 process total. Same for `/proc`, `/sys`, `/` mounts.
- **Proxmox's host firewall layer** (`pve-firewall`) can interact with nftables unpredictably. Skip host-level firewall on HP; the LAN trust boundary is already the real control.
- **Don't try to install node_exporter via apt on Debian 13 LXCs** — Debian's `prometheus-node-exporter` package tracks an older version (v1.6.x range typically). Fine for a lab, but you lose version pinning alignment with the compose stack. Install from upstream release for consistency.

### 🎯 Quest 4 — Wire the Nerves (+80 XP)

*To be fleshed out.* Scrape config under `services/prometheus/`. All node_exporters + chckpoint `/metrics` + Caddy admin as placeholder "down" jobs.

### ⚔️ Mini-boss — "Every light green" (+150 XP)

Prom's `/targets` page shows every job UP. Lab targets scrape via the subnet route, VPS-local targets scrape via the docker network, chckpoint + Caddy are legitimately `DOWN` (you haven't exposed them yet) — but their state is "deliberately down," not "misconfigured down."

**Act I cleared → Journeyman → Monitor Apprentice.** You can walk away for a week.

---

## 🗺️ ACT II — "Make Pictures"

*Visible, no alerts yet. Mistakes here are embarrassing but not pager-worthy.*

### 🎯 Quest 5 — Paint the Walls (+60 XP) ✅

**Goal.** Turn raw Prom metrics into glance-able pictures. Three community dashboards, provisioned from Git (not clicked in via Grafana's Import wizard) so they survive volume loss, diff in review, and deploy consistently.

**Imported.**

| Dashboard | Grafana.com ID | Folder | Status at import |
|---|---|---|---|
| Node Exporter Full | `1860` | `node/` | ✅ live data, 4 hosts across 2 jobs |
| Caddy Monitoring | `20802` | `web/` | 🟡 placeholder — waits on Caddy admin `/metrics`; Loki panels deliberately broken |
| Go Metrics | `10826` | `app/` | ✅ unexpectedly populated — node_exporter + Prom + Grafana + Alertmanager are all Go binaries |

**Moves run.**
1. Fetched 1860 JSON from `grafana.com/api/dashboards/1860/revisions/<rev>/download` (pinned revision, not `latest`, for reproducibility).
2. Normalized the datasource UID — set `uid: prometheus` in `provisioning/datasources/prometheus.yml` so community dashboards' `${DS_PROMETHEUS}` template var resolves against our provisioned Prom without wizard import.
3. Fetched Caddy + Go dashboards, same pattern. Both needed jq fix-up to rewrite baked-in datasource UIDs onto `prometheus` (upstream dashboards carry the exporter's own instance UIDs as artifacts).
4. Deployed: committed JSONs + YAML, pulled on VPS, `docker compose restart grafana`.
5. Verified in browser.

**Boss mechanics encountered.**
- **Datasource UID migration foot-gun.** Adding `uid: prometheus` to an already-provisioned datasource (originally created with an auto-generated UID in Quest 2) halted Grafana startup: the modern provisioner is UID-keyed, so the YAML looked like a new record while the name collided with the old one. Fix: added `deleteDatasources:` block to purge the old record before provisioning. Idempotent — no-op after first run. Fresh installs never hit this; it's pure migration pain.
- **Community dashboard datasource rot.** 1860 ships clean (`${DS_PROMETHEUS}` template var). 20802 and 10826 ship with the original author's instance UIDs baked in (`beok7uikyo1kwf` in Go's case) — all panels fail to resolve without fix-up. `jq` walk-and-rewrite is the one-liner cure; cost is that files no longer round-trip against upstream re-fetches.
- **K8s-biased template vars.** Dashboard 10826 (Go Metrics) uses `namespace` and `pod` template dropdowns for filtering — meaningless on bare-metal. All series render overlaid without filtering. Tolerable for ~6 Go processes; would need an `instance`/`job` rewrite or a swap if we add more Go services. Logged, not fixed.
- **Loki panels remain broken on Caddy.** Deliberate — Loki is out of scope. Caddy is a placeholder dashboard anyway; revisit when Caddy admin metrics are actually live.

**New gotcha (worth remembering):** Grafana datasource YAML changes (including uid) require a full container restart, not just SIGHUP — the provisioner only runs at process start. Dashboard JSON changes, by contrast, are picked up live by the file provisioner's polling loop.

**Realization from the dashboard surfing:** `go_*` metrics flow from every Go binary with `promhttp.Handler()`. Our stack has four Go processes we never thought to "instrument" — Prom, Grafana, Alertmanager, node_exporter — and all of them populate the Go runtime dashboard for free. The observability stack monitors itself before any user app opts in.

---

### 🎯 Quest 6 — Watch Outward (+80 XP) ✅

**Goal.** Flip monitoring direction — up to now everything was "boxes report on themselves" (white-box). Add outside-in probing: a probe pretends to be a user, hits a service, reports what it saw. Closes the "lab watches VPS" loop.

**Placement.** blackbox_exporter on `ts` LXC — picked over HP for thematic coherence (ts is already the tailnet edge) and over pihole to keep that LXC single-purpose. Resource math: ts has 256 MB RAM, ~53 MB used; blackbox adds ~15 MB idle — ~27% total after, totally comfortable. Portable later (binary + 20-line YAML = ~15 min to move anywhere).

**Probed.**
| Target | Module | Status at end of quest |
|---|---|---|
| `https://checkpoint.vikrant.app` | `http_2xx` (GET, expect 2xx) | ✅ UP, with known intermittent transit flakiness — see Boss mechanic |
| `wizmood.mancave.lab:8080` | `tcp_connect` (just open the port) | 🟡 UP when wizmood is running; DOWN otherwise — accurate signal, not a bug |

**Moves run.**
1. Installed blackbox_exporter v0.29.1 on ts via binary + systemd, same hardening shape as the Quest 3 node_exporter (dedicated system user, `--no-create-home --shell /usr/sbin/nologin`, systemd `NoNewPrivileges`/`ProtectSystem=strict` block).
2. Wrote `/etc/blackbox_exporter/blackbox.yml` with two modules (`http_2xx`, `tcp_connect`) — module timeout started at 5s, bumped to 10s mid-quest to stop false-positive timeouts on cold TLS handshakes.
3. Added two scrape jobs to `prometheus.yml` (`blackbox-http`, `blackbox-tcp`) using the `params:` + `relabel_configs:` pattern that rewrites `__address__` from the configured target to `ts.mancave.lab:9115` while preserving the real target as `instance`. Set `scrape_timeout: 12s` on both, leaving 3s headroom above the module timeout and 3s under the 15s scrape interval.
4. Imported community dashboard 7587 ("Prometheus Blackbox Exporter"). Needed jq fix-up on the named `${DS_SIGNCL-PROMETHEUS}` template var → provisioned `prometheus` UID.
5. Renamed `chckpoint` → `checkpoint` across the scrape config while in there (the deliberate misspelling was a codebase convention, not something the scrape config needed to inherit).

**Boss mechanic encountered — and resolved as "known, acceptable, document, move on":**

The checkpoint HTTP probe flapped — `probe_success` dipping to 0 every few minutes with `probe_duration_seconds = 10` (hard timeout). Per-phase breakdown showed `probe_http_duration_seconds{phase="connect"} = 0` — TCP handshake *never completed* during the failure windows.

Investigated with `mtr --tcp --port 443 -c 10 -r -n checkpoint.vikrant.app` during a failure. Key discoveries:
- checkpoint.vikrant.app is behind **Cloudflare** (hop 20 = `172.67.171.248`, Cloudflare's address range), not direct-to-VPS
- Real path: ts (home) → TP-Link → AirFiber CGNAT (`192.0.0.1`) → Jio transit (`103.198.140.x`) → international backbone (`149.14.125.1`, likely Cogent/BT) → Cloudflare edge
- Intermittent **40-90% packet loss at hops 17-19** — international transit to Cloudflare edge
- Middle-hop 100% loss (hops 7-14) is ICMP deprioritization, NOT real loss (classic traceroute trap)

So: target isn't actually down. The **public-internet path** from home ISP to Cloudflare is intermittently lossy. A user on a different network path would see different availability. This is monitoring telling the truth — just a truth about path, not target.

**Design implication for Quest 8 (alerts):** page only on `probe_success == 0 for 2m+`, so brief transit blips don't wake you. Separately alert on `probe_duration_seconds > 3 for 5m` to catch real degradation.

**Follow-up filed (not in-scope for this runbook):** add a **second blackbox on the VPS itself** probing checkpoint-via-loopback or via public URL. When lab-side and VPS-side probes disagree, you've triangulated "path problem." When they agree, "target problem." See context.md Learning backlog.

**New gotchas captured:**
- **Prom `UP` ≠ probe success.** `UP` on the /targets page means "Prom reached blackbox"; the actual probe result lives in `probe_success{...}`. Beginner trap.
- **Blackbox's `timeout` and Prom's `scrape_timeout` must be in order:** `blackbox module timeout < prom scrape_timeout < prom scrape_interval`. Our final values: 10s / 12s / 15s. Violating any gap means either silent scrape cutoffs or `UP` going red for bogus reasons.
- **Community dashboard datasource rot, again.** Dashboard 7587 ships with a named Prom var (`${DS_SIGNCL-PROMETHEUS}`), same class of issue as the Caddy/Go dashboards in Quest 5. Same `jq` walk-and-rewrite fix.
- **Grafana dashboard provisioner doesn't always live-poll.** New files sometimes need `docker compose restart grafana` to show up, even with `foldersFromFilesStructure: true`. YMMV by Grafana version.
- **`mtr --tcp` requires root** (raw sockets). Either run with `sudo` or `setcap cap_net_raw+ep $(which mtr)` once.
- **ICMP loss at middle hops is usually fake loss** (rate-limited router responses, not real drops). Always correlate with end-to-end TCP probe loss before concluding "that router is broken."

**Key realization:** blackbox gives you *vantage-specific* truth. One probe = one perspective. "Is my service down?" is a target-vs-path question that requires at least 2 vantages to answer definitively. Multi-vantage monitoring strategy noted for later in Learning backlog.

### 🎯 Quest 7 — Count the Queries (+60 XP) ✅

**Goal.** Make Pi-hole's own guts legible — queries/sec, blocked domain count, cache hit rate, upstream response times, top clients. Pi-hole has a rich internal API (via FTL) but speaks Pi-hole JSON, not Prom; the exporter is the translator.

**Deployed.** `eko/pihole-exporter` **v1.4.0** (Nov 2026, explicit Pi-hole v6 support) as **binary + systemd** on the pihole LXC. Chose binary+systemd over Docker because the pihole LXC runs native Pi-hole FTL (not Docker) — matching the host's dominant runtime beat the exporter's preferred packaging. Listening on `:9617`.

**Moves run.**
1. Pulled v1.4.0 release notes from GitHub API first — confirmed v6 support ("`/api/history` endpoint"-based query metrics) before installing.
2. Created `pihole_exporter` system user, same `--no-create-home --shell /usr/sbin/nologin` pattern as every exporter in the stack.
3. Installed binary to `/usr/local/bin/pihole_exporter`.
4. Set a Pi-hole admin password via `sudo pihole setpassword` (pragmatic unblock — Pi-hole v6's "app password" UI requires a hunt to find; admin password works for Quest 7 scope). Follow-up filed: generate proper app password via `POST /api/auth/app` API later.
5. Stored password in `/etc/pihole_exporter/pihole_password`, mode `0600`, owner `pihole_exporter`. Exporter uses `-pihole_password_file=` flag (never `-pihole_password=` — the latter exposes the password in `ps aux` and systemd journal).
6. systemd unit mirrors the node_exporter/blackbox hardening block (NoNewPrivileges, ProtectSystem=strict, etc.) plus an explicit `ReadOnlyPaths=/etc/pihole_exporter` so the hardened sandbox can still read the password file.
7. nftables on pihole LXC: amended the existing `dport { 22, 53, 80, 9100 } accept` set to include `9617` — same pattern as Quest 3 added 9100.
8. Added a `pihole` scrape job to `prometheus.yml` (no relabel dance needed — this is a normal direct scrape).
9. Imported Grafana community dashboard **10176** ("Pi-hole Exporter", maintained by `eko/pihole-exporter`'s own author Vincent Composieux). Panel queries worked immediately — their `${DS_PROMETHEUS}` references fall back to our default Prom. But the dashboard's **template variable** (`node`, which populates the host dropdown) *also* had `datasource: "${DS_PROMETHEUS}"` — and variable-level datasource refs don't fall back the same way query-level ones do. Result: `node` dropdown empty, every panel showed "No data" despite metrics flowing fine. Same `jq` walk-and-rewrite as the Caddy/Go/Blackbox dashboards fixed it.

**Boss mechanics encountered.**

- **Pi-hole v6's auth model shift.** v5 used static API tokens (`?auth=<token>`). v6 switched to session-based auth: POST password to `/api/auth` → receive a short-lived SID → pass SID on subsequent calls. Older exporter versions that only speak v5 silently fail — hence the explicit v1.4.0 version pin.
- **"App password" UI is hidden.** Pi-hole v6's app-password generation lives behind an expert-mode toggle and a specific tab ("Web interface / API → Application passwords") that took a search to find. For this quest, bypassed via `pihole setpassword` (admin password) as a pragmatic unblock; documented in follow-up to generate a scoped app password via `POST /api/auth/app` later.
- **Secret handling discipline** — using `-pihole_password_file=` instead of `-pihole_password=` keeps the password out of `ps aux`, journal logs, and systemd `ExecStart=` records. The file is `chmod 600` + owned by the service user; even root processes running under the exporter's sandbox can't leak it to shell history.
- **systemd `ProtectSystem=strict` + a password file in `/etc/`.** By default `ProtectSystem=strict` makes `/etc` read-only. Reading the password file would still work (read-only is fine; we're not writing). But if we ever wanted the exporter to write anything under `/etc/pihole_exporter/`, we'd need to add it to `ReadWritePaths=`. Not currently needed; captured as "know this if you add state to that dir later."

**New gotchas captured:**
- `sudo -u pihole_exporter tee /etc/pihole_exporter/pihole_password` is the clean incantation for writing a secret file as the right user — not `sudo tee` + `chown`, which creates a file briefly owned by root (small race window). Minor but worth the muscle memory.
- **Grafana template variables don't inherit the "default datasource" fallback that panel queries do.** A panel query with `datasource: "${DS_PROMETHEUS}"` silently resolves to the default Prom at render time. A *template variable* with the same datasource ref doesn't — it returns empty values. So every panel reading that variable shows "No data" even though the actual metrics are present. Always `jq`-rewrite both query-level AND variable-level datasource refs when provisioning community dashboards. First time this specific trap bit; adding to the standard dashboard-import recipe.

**Known follow-up:** generate a Pi-hole app password via `POST /api/auth/app` and swap the admin password for it in `/etc/pihole_exporter/pihole_password`. App password is revocable without rotating admin credentials.

---

## 🗺️ ACT III — "Wake Up for It"

*Phone starts buzzing. Rollback exists but if you break it with the family's wifi dependent on Pi-hole, you'll hear about it.*

### 🎯 Quest 8 — Teach the Oracle to Speak (+150 XP) ✅

**Goal.** Flip the stack from "read-only dashboards you must check" to "the phone tells you when something's wrong." Prom evaluates rules → Alertmanager groups/dedupes/routes → ntfy pushes to phone. Boss fight: deliberately break something, confirm the end-to-end pipeline fires AND resolves.

**8 alert rules shipped (`services/observability/prometheus/alerts/lab.yml`).** All `for:` floors deliberately chosen to filter the brief network blips documented in Quest 6:

| Alert | Expression | `for:` | Severity | Catches |
|---|---|---|---|---|
| `HostDown` | `up{job=~"node-.*"} == 0` | 2m | critical | node_exporter target silent — host crashed, partitioned, or rebooted |
| `PiholeDown` | `up{job="pihole"} == 0` | 2m | critical | pihole_exporter unreachable — DNS likely broken, family WiFi degraded |
| `CheckpointDown` | `probe_success{...checkpoint} == 0` | 2m | warning | Public URL unreachable — target down, Caddy misconfig, or sustained transit loss |
| `BlackboxExporterDown` | `up{job=~"blackbox-.*"} == 0` | 5m | warning | Blackbox itself silent — all probes stale, outside-in monitoring blind |
| `ProbeLatencyHigh` | `probe_duration_seconds > 3` | 10m | info | "Slow but working" — degradation separate from "down" (Quest 6 design) |
| `TLSCertExpiring` | `cert_expiry - time() < 14*86400` | 15m | warning | Let's Encrypt renewal failure before browsers show scary warnings |
| `DiskFillingUp` | `root FS > 85%` | 10m | warning | Log growth, docker image bloat, etc. — days of warning before "no space left" |
| `MemoryLow` | `MemAvailable/MemTotal < 10%` | 5m | warning | Real pressure (MemAvailable discounts reclaimable cache), 256MB LXCs most exposed |

**Alertmanager routing** (`services/observability/alertmanager/alertmanager.yml`): single `ntfy` receiver, POSTs to `https://ntfy.sh/mancave-lab-alerts-x7k9` with title + priority + tags set via URL params. `group_by: alertname`, `group_wait: 30s`, `repeat_interval: 6h`. `send_resolved: true` so recovery events also deliver.

**Deliberately NOT alerting** on these jobs (and why): `prometheus`/`grafana`/`alertmanager` self-scrapes (circular — if any dies, it can't notify about itself; needs external watchdog); `checkpoint-backend`/`caddy` placeholder jobs (intentionally DOWN by design, would be constant noise).

**Decision: ntfy.sh (public) over Discord.** User already had ntfy installed; dedicated alert channel beats mixing alerts into Discord chat noise; swap to Discord later is a 2-line Alertmanager change if needed.

**⚔️ Boss fight — "Make It Buzz" — cleared.**

Controlled failure: `sudo systemctl stop node_exporter` on ts. Timeline observed:
- t=0: node_exporter stopped
- t≈15s: Prom scrape fails, `up = 0` in TSDB
- t≈15s: HostDown transitions Inactive → Pending (visible at /alerts page)
- t≈2m15s: HostDown transitions Pending → Firing, Prom POSTs to Alertmanager
- t≈2m45s: Alertmanager finishes group_wait, POSTs to ntfy
- t≈2m50s: **📱 phone buzzed** with the raw-JSON alert payload

Recovery leg: `sudo systemctl start node_exporter`. ~2-3 minutes later, second ntfy notification arrived with the `[RESOLVED]` payload. Full fire-and-resolve cycle verified end-to-end.

**Boss mechanics captured.**
- **Alertmanager → ntfy integration is intentionally lo-fi.** The webhook POSTs raw JSON; ntfy shows that JSON in the notification body. Readable but not pretty — we use URL params (`?title=...&priority=...&tags=...`) for the notification header so it's identifiable at a glance. Follow-up: a translator sidecar (small Go/Python service or `prometheus-alertmanager-ntfy`) for proper formatting.
- **`for:` is the anti-flap mechanism.** Without it, a single bad scrape fires an alert. With it, the expression must be continuously true for the duration. Any one evaluation returning no result resets the timer. Our 2m HostDown floor + Quest 6's transit-blip findings = sensible lower bound; shorter and you'd get false pages from 14-second dips.
- **The `up` metric IS "scrape failed to reach target," not "target is alive."** This confused the Quest 6 debugging too. `up{} == 0` fires for DNS resolution failures, connection refused, timeouts, non-2xx responses — anything stopping a clean scrape.
- **Alertmanager groups alerts by `alertname` by default.** Stopping node_exporter on multiple hosts simultaneously would produce ONE grouped ntfy notification with all affected instances, not N separate ones. Behavior worth knowing when designing group_wait: too short and you don't get grouping; too long and alerts are delayed.
- **Recovery notifications require `send_resolved: true` explicitly.** Default is false. Without it, you'd only get "fire" alerts and never know if things self-healed.

**The circular-dependency clarification (deserves highlighting):** when Pi-hole dies, DNS resolution for `*.mancave.lab` fails on the VPS → all lab scrapes fail → `up = 0` across the board → HostDown + PiholeDown + BlackboxExporterDown fire simultaneously. But *alert delivery itself* still works because Alertmanager resolves `ntfy.sh` via the VPS's own hosting-provider DNS (not Pi-hole). Net effect: the "lab DNS died" case is loudly visible. Only if Prom itself dies, or VPS loses all DNS, do alerts go silent — and that's the external-watchdog problem we accepted as scope-out (likely addressed by Runbook 08's second Proxmox node).

**Known follow-ups filed:**
- ~~Pretty ntfy formatting (translator sidecar or `prometheus-alertmanager-ntfy`)~~ ✅ **resolved post-Quest-8** — custom Go translator in `services/observability/alert-translator/` (stdlib only, ~130 LOC, scratch-based 6 MB image). Receives Alertmanager webhooks, emits ntfy notifications with emoji-prefixed titles (`🚨 [CRITICAL] HostDown`, `✅ [RESOLVED] ...`), severity-mapped priority (`critical→urgent`, `warning→high`, `info→default`), tags, and formatted bodies. Alertmanager now POSTs to `http://alert-translator:5000/` instead of ntfy directly.
- Dead-man's-switch for VPS/Prom outages (deferred to second-node runbook)
- Generate Pi-hole app password via `POST /api/auth/app` and swap the admin password baked into `/etc/pihole_exporter/pihole_password` (follow-up from Quest 7)

**Inode-replace trap bit again** (same mechanic documented in Quest 4). After `git pull`-ing the new `alertmanager.yml` on the VPS and running `docker compose up -d --build`, Alertmanager's bind mount was still pointing at the orphan inode of the pre-pull file. Even though compose rebuilt the translator image and re-wired the dependency, it didn't re-create the alertmanager container (same image, container config hash hadn't changed enough). Fix: `docker compose up -d --force-recreate alertmanager`. **Recipe update**: whenever changing a single-file bind-mounted config via git pull AND the service's compose definition didn't materially change, always run `--force-recreate <service>` or `restart <service>` won't be enough. Capture: in Quest 4 the trap was Prom's config file (fixed with `docker compose restart prometheus`); here it was Alertmanager's (fixed only with `--force-recreate`). Pattern: the inode trap can be fixed by any action that creates a NEW container (restart-with-image-change, force-recreate), not by SIGHUP or plain restart of the existing one.

### ⚔️ Boss — "The Silent Oracle" (+200 XP)

Induce a real alert on purpose — e.g. stop node_exporter on `wizmood` for 5 minutes. Alert should fire, phone should buzz via ntfy, and the alert payload should contain enough context to act on without SSH'ing anywhere. Resolve → recovery notification lands.

If the alert fires but ntfy doesn't ping → webhook config. If ntfy pings but the body is unreadable → templating. If no alert fires at all → the rule's eval window or `for:` clause is wrong.

### 🎯 Quest 9 — Mark the Timeline (+80 XP) — *deferred*

**Status: intentionally deferred, not abandoned.** A `lab annotate "deployed chckpoint v2"` CLI that POSTs to Grafana's annotations API is genuinely useful *if* deploys become frequent enough to justify the keystroke. At current deploy cadence (sporadic chckpoint pushes), Grafana's built-in UI annotations suffice. ~30 min of bash + curl + an API token whenever actual deploy frequency motivates it. Shape sketch preserved here for Future You:

```bash
# services/grafana/bin/lab-annotate
# Usage: lab-annotate "deploy v2" [--tag deploy] [--tag chckpoint]
# POST to Grafana /api/annotations with { time: now_ms, text, tags: [...] }
# API token lives in ~/.config/mancave-lab/grafana-token (chmod 600)
```

### 🎁 Loot collection (+100 XP) ✅

- [x] `topology.md` updated — observability stack on VPS, node_exporters on every host, blackbox on ts as subnet router, pihole-exporter on pihole LXC. "Still open" section rewritten: subnet router / Split DNS / scrape-intermediary resolved; new opens for HA DNS, multi-vantage monitoring, dead-man's-switch, Pi-hole app password.
- [x] `context.md` changelog entries landed as each quest closed (dated, with gotchas inline): Quests 1, 2, 3, 4, 5, 6, 7, 8 + post-Q8 alert-translator ship.
- [x] All config under `services/observability/` (prometheus, alertmanager, grafana, alert-translator) committed to `main` in small, reviewable chunks.
- [x] Two major Learning backlog entries filed from Quest 6's mtr investigation (traceroute/mtr deep-dive + multi-vantage monitoring strategy).
- [x] Operation Eyes Everywhere: every quest cleared or consciously deferred. Runbook 07 closes.

🏆 **Achievement: "Codified"** — `git status` clean, every piece of the stack reproducible from Git, every decision + gotcha captured in writing so Future You doesn't re-discover them.

---

## 📜 Operation Eyes Everywhere — Retrospective

**Shipped.** Prometheus + Grafana + Alertmanager + custom Go alert-translator on VPS, scraping node_exporter on 4 hosts, blackbox_exporter on ts, pihole-exporter on the pihole LXC, over the tailnet via ts's subnet route. 8 alert rules firing on real conditions; notifications land on phone as human-readable ntfy pushes with severity emoji and formatted bodies. Full fire-AND-resolve pipeline verified via controlled boss fight.

**The two investigations that mattered most:**

1. **Quest 6's mtr rabbit hole.** blackbox probe to `checkpoint.vikrant.app` flapping led to a full-stack network forensics session — discovered checkpoint is behind Cloudflare (hop 20 = `172.67.171.248`), discovered 40-90% intermittent packet loss on international transit between Jio AirFiber and Cloudflare's edge. The target wasn't down; the **path from home ISP** was lossy. Reframed "is my service down?" into "is it down *from this vantage?*" — which seeded two Learning backlog entries and the planned multi-vantage monitoring design.
2. **The inode-replace trap, twice.** Single-file bind mounts + `git pull` atomic rename = container reads from an orphan inode. First surfaced in Quest 4 (Prom's config), fixed by `docker compose restart prometheus`. Resurfaced post-Quest-8 (Alertmanager's config), where plain restart wasn't enough and only `docker compose up -d --force-recreate alertmanager` cleared it. General pattern: any action that creates a NEW container works; SIGHUP or plain restart of the existing container doesn't.

**Deliberate out-of-scopes that survived the whole runbook:** Loki/log aggregation, cAdvisor container metrics, VPS Pi-hole replica, custom chckpoint business metrics, chckpoint repo edits, Pushgateway, Quest 9's annotate CLI.

**Natural follow-up: Runbook 08 — "Second Proxmox node + HA DNS + multi-vantage monitoring."** Resolves the HA DNS Open question, unblocks the multi-vantage design, creates a natural home for the dead-man's-switch watchdog, and lands the second Pi-hole. Already mapped out in context.md.

**Final state.** Dashboards you can glance at. Alerts that wake you. A translator that makes the alerts readable. A runbook that walks Future You from empty VPS to live stack in a day or two. 🎉

---

## chckpoint-side pattern (NOT this session — reference for later)

When you wire `/metrics` on the chckpoint repo, do it like this:

- **Go backend `/metrics`:** `promhttp.Handler()` mounted on the backend's own router, but **listen on the VPS's tailnet IP, not `0.0.0.0`**. Prom scrapes over the tailnet; the public Caddy frontend never sees `/metrics`.
  - Reason: `/metrics` leaks internals — Go version string, every HTTP route label (which maps your URL space for an attacker), internal histograms with timing side-channels. Tailnet-only is simpler than auth-gating a public endpoint and avoids a whole class of "oops I misconfigured the auth middleware" bugs.
- **Caddy admin endpoint (`:2019`):** same treatment — bind to the tailnet IP in the Caddyfile's `admin` directive. The admin endpoint exposes `/metrics` for Caddy itself (requests, upstream latencies, cert status) and also lets you reload Caddy over HTTP — definitely not public.
- **Prom scrape config stays unchanged** — the placeholder jobs from Quest 4 already target the tailnet IPs; they go from `down` to `up` the moment you deploy the chckpoint change.

## Gotchas carried over (from runbook 06 and earlier)

Reproduced here because they bite again every time:

- **`pct enter` is a non-login shell** — `PATH` missing `/usr/local/bin`. SSH in or source `/etc/profile` manually if a tool "isn't installed."
- **`pct enter` TTY can't drive whiptail** — use SSH, `pct console`, or `script -qc` wrap.
- **`systemctl enable --now` doesn't restart an already-running service** — use `restart` after editing config.
- **`dhclient -r` leaves stale addresses on the interface** — check `ip addr show`, `ip addr del` manually if needed.
- **`tailscale up` is flag-replace, not flag-merge** — always re-pass the full flag set the node already uses.

## Changelog

| Date | Entry |
|---|---|
| 2026-11-28 | **Operation Eyes Everywhere complete.** Act III wrapped: Quest 8 cleared (8 alerts, boss fight passed), post-Q8 Go alert-translator shipped (fixed the ugly-JSON notifications), Quest 9 (annotate CLI) deferred with shape preserved, Loot collection done — topology.md updated, context.md changelog complete, retrospective written. Runbook closes. Natural follow-up filed as Runbook 08 (second Proxmox node + HA DNS + multi-vantage monitoring). |
| 2026-10-21 | Runbook created. Quest 1 (subnet router on `ts`) written and ready to execute; Quests 2–9 stubbed. |
| 2026-11-11 | Quest 1 cleared. `ts` advertises `192.168.50.0/24`, VPS accepts routes (`--accept-routes --ssh`, SSH flag preserved thanks to Tailscale's reset-check), end-to-end verified: `tailscale ping` returns subnet-route pongs, `curl http://192.168.50.5/admin/` returns 302 from VPS. Added gotchas: Tailscale 1.60+ catches the flag-eater; subnet routes live in kernel routing table 52 (not main), so `ip route` alone won't show them; UDP GRO warning is cosmetic at lab scale. `--accept-dns=false` on `ts` preserved Pi-hole as resolver (resolv.conf = `192.168.50.5`, not MagicDNS). |
| 2026-11-14 | Quest 2 cleared. Observability stack live on VPS: `prom/prometheus:v3.16.0`, `grafana/grafana-oss:13.0.2`, `prom/alertmanager:v0.35.0`, all bound to `100.113.225.49` (tailnet IP), all three health endpoints return OK from Mac, `nmap -Pn -p 9090,3000,9093 <vps-public>` reports all three `filtered` (no public leak). Deployed via `vikrant`-user sparse-checkout of `mancave.lab` repo on VPS (deploy key, `services/observability` only). Compose joins `deploy_default` (chckpoint's network, external) so future Prom scrapes of chckpoint work by container name. New gotchas: don't guess image tags — always verify against hub.docker.com's tags API before committing (we burned a round-trip on a plausible-but-fake `grafana/grafana-oss:13.3.1`). Docker group membership = root-equivalent on the host via `/var/run/docker.sock`; `newgrp` refreshes group creds in-place after `usermod -aG`. |
| 2026-11-17 | Quest 4 cleared + Act I mini-boss defeated. `prometheus.yml` wired: 7 live scrape jobs (prometheus self, alertmanager, grafana, node-lab × 3 via Pi-hole hostnames + subnet route, node-vps container) + 2 placeholder jobs (chckpoint-backend, caddy) deliberately DOWN until wired on the chckpoint side. Lab targets use `pve.mancave.lab`/`pihole.mancave.lab`/`ts.mancave.lab` hostnames — Pi-hole circular dependency accepted intentionally (filed as HA DNS Open question). Service discovery tiered as Open questions: Tier 2 (Pi-hole-as-DHCP, auto-generated DNS from leases), Tier 3 (Consul etc.), Tier 1.5 (IaC) — see context.md. **Big new gotcha banked:** bind-mounting a single file + `git pull`-style atomic replace = inode trap. Host path's inode changes but container's bind mount still points at the old inode; SIGHUP then "reloads" the stale content. Signature: `md5sum` mismatch between host and container. Fix: `docker compose restart <service>` after every config pull; `kill -HUP 1` only works on in-place edits that preserve inode (which `git pull` doesn't do). Runbook's Quest 2 boss mechanic 3 updated accordingly. |
| 2026-11-17 | Quest 3 cleared. node_exporter v1.12.1 deployed on 4 of 5 planned hosts: VPS (docker container on `observability_net`), HP/`pve` (systemd + binary, no firewall step), `ts` LXC (systemd + binary), `pihole` LXC (systemd + binary + nftables amendment: `9100` added to existing `dport { 22, 53, 80 }` set). **Wizmood deliberately skipped** — host-level metrics add little value for a Spotify-reactive bulb service; coverage deferred to Quest 6 (blackbox probe against wizmood's `:8080` dashboard) and later service-specific instrumentation. All 4 endpoints return Prom-format output from Mac over the tailnet + subnet route. SHA256 verification baked into the install recipe after retroactive verify on HP's install. New gotchas: `curl` over HTTPS verifies transport only, not content — always `sha256sum -c sha256sums.txt --ignore-missing` BEFORE extract/install; `--no-create-home --shell /usr/sbin/nologin` for service users means zero attack surface beyond the running process's `/proc` entry; systemd `User=`/`Group=` is the only place `node_exporter` user is referenced, and systemd `setuid()`s before `exec()`. Scrape config wiring deferred to Quest 4. |
