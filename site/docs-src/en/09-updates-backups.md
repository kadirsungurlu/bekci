---
id: updates
title: Updates, backups and rollback
nav: Updates, backups, rollback
description: Update Bekci safely, pin its version, find the automatic backups, copy backups off the server, restore them and go back to an older version if needed.
section: Maintenance and reference
order: 9
slug: updates-backups
---

## Version tags {#tags}

Bekci images are published for amd64 and arm64 on Docker Hub as [`kadirsungurlu/bekci`](https://hub.docker.com/r/kadirsungurlu/bekci/tags) (the same images are on GitHub Container Registry as `ghcr.io/kadirsungurlu/bekci`). Only released versions go to Docker Hub; development builds (short commit code) exist on GHCR only:

| Tag | Content | When |
|---|---|---|
| `latest` | Latest released stable version | If you always want the latest stable version |
| `postgres` | Deprecated: latest stable version, embedded PostgreSQL 18 | Existing embedded installs only |
| `1.0.0`, `1.0` | A specific version | To pin the version and to roll back (recommended) |
| `1.0.0-postgres`, `1.0-postgres` | Deprecated: a specific version, embedded PostgreSQL | Existing embedded installs only |
| `ghcr.io/kadirsungurlu/bekci:2718268`, `…:postgres-2718268` | A specific development build (short commit code); GHCR only, for every build of the main branch | To go back to a development build you saw in the log |

Two-part tags such as `1.0` follow the latest patch of that series (e.g. once `1.0.1` is out, `1.0` points to it).

> [!IMPORTANT]
> Changing the tag isn't enough to move from SQLite or embedded PostgreSQL to the default setup; follow the [Database and migration](/en/docs/database/) guide.

## Release notes {#release-notes}

### 1.11.0 {#release-1-11-0}

- **More than 300 new monitor types:** most are experimental and carry an "Experimental" badge in the form. The list and what it means: [Experimental types](/en/docs/first-steps/#experimental).
- **Also new:** multi-step API checks, incoming alerts, merging incidents, grouped outage summary, command palette, TV display, iOS notifications. The full list is in the [release notes on GitHub](https://github.com/kadirsungurlu/bekci/releases/tag/v1.11.0).
- **Upgrading:** the database schema moves from 57 to 122 in seconds. PostgreSQL gets no automatic migration backup; [take a dump with `pg_dump`](#external-postgresql) first. Older agents keep working with the new panel.
- **Going back:** once the schema is upgraded, 1.10.0 will not start. [Restore the pre-upgrade dump](#external-postgresql), then use the 1.10.0 tag; data written after the dump is lost.

### 1.8.0 {#release-1-8-0}

- **Live topology rebuilt:** problem board; server, check location, channel and monitor columns; relation view, search, grouping, keyboard use and a phone layout. See [Live topology](/en/docs/first-steps/#topology).
- **Monitor to server link:** the [Runs on server](/en/docs/first-steps/#runs-on-server) field in the monitor form.
- **Metadata fields:** check locations and servers accept role, region, provider and code.
- **Channel delivery counters:** last send, last error and hourly send count.
- **Upgrading:** the database schema moves from 47 to 50 in seconds. Take a backup first; PostgreSQL gets no automatic migration backup. Older agents keep working with the new panel. Once the schema is upgraded, 1.7.0 will not start; to go back, restore the pre-upgrade dump, then use the old tag.

Earlier versions: [releases on GitHub](https://github.com/kadirsungurlu/bekci/releases).

## Before you update {#before}

1. **Take a backup.** The [full backup](#full-backup) below is the safest. With SQLite, Bekci also takes its own backup before updates that change the database structure ([automatic backups](#automatic-backups)).
2. **Read the release notes:** [releases on GitHub](https://github.com/kadirsungurlu/bekci/releases).

## Updating {#update}

:::tabs key=install label="Install path"
@tab Docker Compose
```bash
cd /opt/bekci
docker compose pull
docker compose up -d
```

The commands are the same for the [Caddy install](/en/docs/install/caddy/).
@tab docker run
```bash
docker pull kadirsungurlu/bekci:latest
docker stop bekci && docker rm bekci
```

Then start the container again with your original `docker run` command (with the same `-v bekci-data:/data` and `-e` values; see the [Docker guide](/en/docs/install/docker/#base-url)).
@tab Coolify
Click **Redeploy** (or **Deploy**) on the application's page. If you use a fixed version, change the tag to the new version first ([Coolify guide](/en/docs/install/coolify/#update)).
:::

> [!CHECK]
> The log should show a new start line (`docker compose logs bekci | grep "Bekci başladı"`). The `sürüm=` (version) field is the running version (e.g. `1.3.0`; the short commit code on GHCR commit images, e.g. `2718268`); it should have changed after the update:
>
> ```text
> level=INFO msg="Bekci başladı" sürüm=… adres=:8080 veri=/data
> ```
>
> If the database structure changed, you'll also see `msg="migration öncesi yedek alındı"` (“pre-migration backup taken”) and `msg="migration uygulandı"` (“migration applied”) lines just above it.

## Pinning the version {#pinning}

The `latest` tag brings the newest version with every `pull`. If you want to decide when to update, use a specific version tag:

- **Docker Compose:** in `docker-compose.yml`, change `image: kadirsungurlu/bekci:latest` to `image: kadirsungurlu/bekci:⟦1.0.0⟧`.
- **Caddy install:** set `UPTIME_TAG=⟦1.0.0⟧` in `/opt/bekci/.env` (for embedded PostgreSQL `1.0.0-postgres`).
- **Coolify:** enter `1.0.0` in the **Tag** field.

To move to a new version, change the tag and run `docker compose up -d` (redeploy on Coolify).

## Verifying the image {#verify-image}

Release images from 1.11.0 on are signed with [cosign](https://docs.sigstore.dev/) during the release (keyless: the signature is bound to the GitHub Actions identity and recorded in the Sigstore log). The images also carry an SBOM and SLSA provenance. To check that an image comes from this repository's release workflow:

```sh
cosign verify kadirsungurlu/bekci:⟦1.11.0⟧ \
  --certificate-identity-regexp '^https://github.com/kadirsungurlu/bekci/\.github/workflows/imajlar\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

On success it prints the signature and the image digest (`sha256:...`). For a strict pin, use that digest instead of a tag in your Compose file: `image: kadirsungurlu/bekci@sha256:⟦...⟧`. The same works for the database image (`docker buildx imagetools inspect timescale/timescaledb:2.31.0-pg18` shows its digest).

## Automatic backups {#automatic-backups}

Bekci takes two kinds of backups on its own. Both live inside the data volume, in `/data/backups/`.

| Backup | File name | When |
|---|---|---|
| Nightly backup (SQLite) | `uptime-2026-09-28.db` | Once a day, after 03:00 (in the `TZ` time zone); the last 7 are kept by default. If Bekci starts after 03:00, that day's backup is taken within a few minutes |
| Nightly backup (PostgreSQL) | `uptime-2026-09-28.dump` | The same, in `pg_dump` format |
| Pre-update backup (SQLite) | `pre-migrate-v16-to-v17-20260928-030000.db` | Right before a new version changes the database structure |

- Change how many nightly backups are kept under **Settings → General → Nightly backups to keep** (0 turns nightly backups off).
- If the pre-update backup can't be taken (e.g. the disk is full), the update isn't applied and Bekci doesn't start; it starts once there's space again. These files are never deleted automatically; you can delete old ones by hand.
- With **PostgreSQL** the nightly backup is written under `/data/backups` with the `pg_dump` in the image. Restoring a TimescaleDB dump needs [extra steps](/en/docs/database/#backup).

To list the backups:

```bash
docker exec bekci ls -la /data/backups
```

In a Compose install the container is named `bekci-bekci-1`; or, from inside `/opt/bekci`, use `docker compose exec bekci ls -la /data/backups`.

> [!WARNING] Copy backups off the server too
> Automatic backups sit on the same disk: if the server or the disk is lost, so are the backups. Copy them somewhere else regularly.

## Copying backups off the server {#off-server}

Copy the backup folder from the container to the server:

```bash
cd /opt/bekci
docker compose cp bekci:/data/backups ./bekci-backups
```

(For a `docker run` install: `docker cp bekci:/data/backups ./bekci-backups`.)

Then download it **from your own computer**:

```bash
scp -r ⟦root@SERVER-IP⟧:/opt/bekci/bekci-backups ./
```

We recommend automating these steps with a cron job or your backup tool (restic, rsync, your provider's backup service…).

### Full backup (the whole data volume) {#full-backup}

To capture the whole data volume, database included, in a single file, stop Bekci briefly (a database file copied while it's open can be inconsistent):

```bash
cd /opt/bekci
docker compose stop bekci
docker run --rm -v bekci_bekci-data:/data -v "$PWD":/yedek alpine \
  tar czf /yedek/bekci-data-$(date +%F).tgz -C /data .
docker compose start bekci
```

The volume is named `bekci_bekci-data` in a Compose install and `bekci-data` in a `docker run` install (`docker volume ls` shows it). The command creates a file such as `/opt/bekci/bekci-data-2026-09-28.tgz`.

## Restoring {#restore}

:::tabs key=restore label="Backup type"
@tab From an SQLite backup
To restore a nightly or pre-update backup:

```bash
cd /opt/bekci
docker compose exec bekci ls /data/backups          # pick the file name
docker compose stop bekci
docker run --rm -v bekci_bekci-data:/data alpine sh -c \
  'cd /data && cp backups/⟦uptime-2026-09-28.db⟧ uptime.db && rm -f uptime.db-wal uptime.db-shm && chown 1000:1000 uptime.db'
docker compose start bekci
```

The `uptime.db-wal` and `uptime.db-shm` files belong to the old database and must be deleted. For a `docker run` install the volume is named `bekci-data` and the stop and start commands are `docker stop bekci` and `docker start bekci`.
@tab From a full backup (.tgz)
```bash
cd /opt/bekci
docker compose stop bekci
docker run --rm -v bekci_bekci-data:/data -v "$PWD":/yedek alpine sh -c \
  'find /data -mindepth 1 -delete && tar xzf /yedek/⟦bekci-data-2026-09-28.tgz⟧ -C /data'
docker compose start bekci
```

This deletes the current content of the volume entirely and replaces it with the backup.
@tab Embedded PostgreSQL
With the `postgres` image the nightly backups are `uptime-…dump` files. Take a dump by hand before updating:

```bash
docker exec ⟦bekci⟧ pg_dump -h /run/postgresql -U postgres --format=custom --file=/data/backups/elle.dump uptime
```

To restore, while the container is running:

```bash
docker exec ⟦bekci⟧ createdb -h /run/postgresql -U postgres uptime_yeni && \
docker exec ⟦bekci⟧ pg_restore -h /run/postgresql -U postgres --exit-on-error --no-owner -d uptime_yeni /data/backups/⟦uptime-2026-09-28.dump⟧ && \
docker exec ⟦bekci⟧ dropdb -h /run/postgresql -U postgres --force uptime && \
docker exec ⟦bekci⟧ psql -h /run/postgresql -U postgres -d postgres -c "ALTER DATABASE uptime_yeni RENAME TO uptime"
docker restart ⟦bekci⟧
```

The dump is first loaded into an empty database named `uptime_yeni`; it replaces the old one only if that finishes without errors. If a step fails, the following ones do not run and your current database stays in place; if `uptime_yeni` was created, delete it with `docker exec ⟦bekci⟧ dropdb -h /run/postgresql -U postgres uptime_yeni` before trying again. You need disk space for two copies.

Do not use `pg_restore --clean`: tables added by the newer version stay in place, old and new data get mixed, and Bekci may fail to start on the next update. If you are going back to an older version, do not run the `docker restart` on the last line; stop the container and recreate it from the old tag (e.g. `1.10.0-postgres`) with the same `/data` volume.
@tab External PostgreSQL {#external-postgresql}
Besides the nightly backup you can also take one by hand with `pg_dump`. For the setup from the [Docker Compose guide](/en/docs/install/docker-compose/):

```bash
cd /opt/bekci
docker compose exec -T db pg_dump -U bekci --format=custom bekci > bekci-$(date +%F).dump
```

Restore with:

```bash
cd /opt/bekci
docker compose exec -T db pg_restore --list < ⟦bekci-2026-09-28.dump⟧ > /dev/null && echo OK
docker compose stop bekci
docker compose exec -T db dropdb -U bekci --force bekci
docker compose exec -T db createdb -U bekci bekci
docker compose exec -T db psql -U bekci -d bekci -c "CREATE EXTENSION IF NOT EXISTS timescaledb" -c "SELECT timescaledb_pre_restore()"
docker compose exec -T db pg_restore -U bekci --no-owner -d bekci < ⟦bekci-2026-09-28.dump⟧
docker compose exec -T db psql -U bekci -d bekci -c "SELECT timescaledb_post_restore()"
docker compose start bekci
```

The first command checks that the dump is readable; do not go on unless it prints `OK`. The rest deletes the current database and rebuilds it from the dump. On TimescaleDB do not use `pg_restore --clean` or `-j`: the measurement history comes back incomplete. On PostgreSQL without the TimescaleDB extension, skip the two `psql` lines. If you are going back to an older version, change the `image:` tag before the last line and run `docker compose up -d` instead of `docker compose start`.
:::

> [!CHECK]
> After restoring, sign in to the panel: your monitors should look the way they did when the backup was taken.

### JSON backup of your configuration {#json-backup}

**Settings → Backup / Restore → Download backup** exports monitors (with their location setup, check locations referenced by name, and SLA targets), notification channels, tags, status pages and settings into a single JSON file. Check history, the audit log, check locations and servers aren't included; on restore, locations are linked to the check location with the same name and unmatched ones are skipped with a note. You can import this file into another Bekci install (SQLite or PostgreSQL, it doesn't matter) with **Restore** in the same section.

Two options:

- **Include users:** accounts with their roles, emails, customer restrictions (monitors and tag rules) and **password hashes** (bcrypt; not the passwords). On restore users are always merged: an existing username is skipped, a new one is added and signs in with its old password. With **Also include 2FA secrets** the TOTP secret and recovery code hashes travel too; otherwise imported users arrive with two-factor authentication turned off. Replace mode never deletes users; existing users' monitor/tag restrictions, server and check-location notification links, maintenance window monitors and tags, status page webhook subscribers, incoming alert addresses and the system mail channel are preserved by name. Maintenance windows are part of the file: they link to monitors by their file IDs and to tags and servers by name; a window with the same title and schedule is not added twice, and links to servers missing on this install are skipped and noted in the preview. Incoming alert addresses do not move (only a hash of the token is stored): generate a new address on the new install and give it to the sending system. Status page webhook and Slack subscribers travel with their page, including signing secrets; they attach to the page by its slug, and an address the page already has is not added again. Receivers keep verifying signatures with the same secret. Sessions and API keys are not part of the backup.
- **Status page subscribers:** confirmed and pending email subscribers (confirmation/sign-up date, language) and the page's subscription setting are always included. After a restore, unsubscribe links in earlier emails and unexpired confirmation links keep working. Older backups without subscribers restore as before. Backups written under the old name (`uptime-kadir`) can still be restored.
- **Encrypt the file:** the file is encrypted with a password (key derived with Argon2id, AES-256-GCM). The encrypted file is still JSON but its content is unreadable; when restoring, enter the same password in the **Backup password** field. If you lose the password the backup is unusable. An unencrypted backup contains notification tokens, webhook signing secrets, SMTP passwords and (if selected) password hashes in plain text; keep it somewhere safe.

The same backup is available from the command line with `curl -H "Authorization: Bearer upk_…" -X POST -d '{"users":true,"password":"…"}' https://⟦bekci.example.com⟧/api/export` (`GET /api/export` returns the plain backup without users).

## Importing from other tools {#import}

**Settings → Backup / Restore** has cards for importing from other monitoring tools. Each one starts with **Preview**: it lists, row by row, what will be added, what will be skipped and which value was adjusted; **Import** is enabled only after a preview. Imports always merge: your existing monitors are not removed. Monitor names are not checked for duplicates, so running the same import twice adds the monitors twice. Tags are matched by name and an existing tag is reused. Attach notification channels to the monitors after the import.

**UptimeRobot:** in UptimeRobot, open **Integrations & API → API**, create a **Read-only API key** and paste it into the card. The key is not stored; it is used for that request only. What is imported:

- HTTP(S) and keyword monitors (method, basic auth credentials, custom headers, keyword absence and case settings included) → HTTP monitor,
- ping → ping, port → TCP (predefined port types such as HTTP, FTP and SMTP use their own port number),
- heartbeat → push monitor; a **new push URL** is created, so replace the UptimeRobot URL in your cron jobs.

Paused monitors are added paused. A check interval outside Bekci's limits is moved to the nearest allowed value and noted in the preview. Alert contacts, maintenance windows, status pages and history are not imported; unsupported types (for example DNS, UDP) are skipped. Up to 5000 monitors are read.

**Healthchecks.io:** in Healthchecks, open the project settings, create an API key under **API Access** (read-only is enough) and paste it into the card; for a self-hosted Healthchecks, enter its address in **Self-hosted instance URL** (empty means healthchecks.io). Every check becomes a push monitor:

- with a simple schedule the **Period** becomes the check interval; with a cron schedule the cron expression and time zone are kept,
- **Grace** becomes the grace period (a value above Bekci's limit is lowered and noted),
- description and tags are kept, paused checks are added paused.

Cron expressions Bekci cannot parse are skipped and shown in the preview. Notification channels (integrations), ping history and ping body filters are not imported. Each monitor gets a **new push URL**: replace `hc-ping.com/...` in your jobs with the Bekci URL. Bekci's push paths are compatible with Healthchecks (`/start`, `/fail`, exit code), so only the address changes.

**Better Stack Uptime:** in Better Stack, copy a team API token from **Settings > API tokens** and paste it into the **Import from Better Stack** card; the token is not stored. HTTP (status, expected status code), keyword and keyword absence monitors become HTTP monitors, ping and TCP monitors their equivalents, and heartbeats become push monitors (with period and grace). Interval, timeout, expected status codes, method, body, headers, SSL verification and redirect setting are carried over; paused monitors are added as paused. UDP, DNS, SMTP/IMAP/POP and Playwright monitors are skipped and listed in the preview; escalation policies, regions, status pages and history are not imported. Heartbeats get a **new push URL**: replace the Better Stack URL in your jobs with the Bekci URL.

**Uptime Kuma:** upload the JSON file from **Settings → Backup → Export** in Kuma (Kuma 1.x) or the `kuma.db` file from its data folder (up to 200 MB; copy `kuma.db` while Kuma is stopped). Monitors, notification channels and tags are imported; history, status pages and maintenance windows are not. Push URLs are kept: in your cron jobs only change the host name.

The same import works from the command line with an API key; `?dry_run=1` returns the preview:

```bash
curl -H "Authorization: Bearer upk_…" -H "Content-Type: application/json" -X POST \
  -d '{"api_key":"⟦UPTIMEROBOT_KEY⟧"}' "https://⟦bekci.example.com⟧/api/import/uptimerobot?dry_run=1"
curl -H "Authorization: Bearer upk_…" -H "Content-Type: application/json" -X POST \
  -d '{"api_key":"⟦HC_KEY⟧","base_url":""}' "https://⟦bekci.example.com⟧/api/import/healthchecks?dry_run=1"
```

To add monitors in bulk from a spreadsheet, use the **Bulk monitors (CSV)** card on the same page.

## Going back to an older version {#rollback}

If a new version causes trouble, you can go back to the tag of the old one:

1. Find the tag to go back to: published versions (e.g. `1.0.0`) are listed [on Docker Hub](https://hub.docker.com/r/kadirsungurlu/bekci/tags). If the old `sürüm=` (version) value from the log is a released version (e.g. `1.2.0`), use it directly as the tag; to go back to a development build (short code, e.g. `0ae7b6d`) use `ghcr.io/kadirsungurlu/bekci:0ae7b6d` (GHCR only).
2. **If the new version upgraded the database** (the log has a `migration uygulandı` line), the old version may not be able to open the new database. First [restore](#restore) the pre-update backup: the `pre-migrate-…db` file on SQLite, or the dump you took with `pg_dump` before updating on PostgreSQL. Changes made after that backup are lost.
3. Switch the tag back to the old version and start it, e.g. `image: kadirsungurlu/bekci:⟦1.0.0⟧` and `docker compose up -d`.

## PostgreSQL major version upgrade {#postgresql-upgrade}

This section only applies to the `postgres` image with embedded PostgreSQL. If Bekci ever moves to a new major PostgreSQL version (e.g. from 18 to 19), the data folder can't be opened directly. The container then won't start and writes a step-by-step explanation to its log under the heading `HATA: PostgreSQL ana sürümü uyuşmuyor.` (“ERROR: PostgreSQL major version mismatch.”). In short:

1. Stop the container and go back to the **old** image (the tag that contains the old PostgreSQL version).
2. While the old image is running, take a backup and copy the file off the server too:

   ```bash
   docker exec ⟦bekci⟧ pg_dump -h /run/postgresql -U postgres --format=custom --file=/data/backups/tasima.dump uptime
   ```

3. Stop the container and rename the `/data/postgres` folder instead of deleting it (e.g. `/data/postgres-18-old`).
4. Start the new image; an empty database is created.
5. Restore the backup and restart the container:

   ```bash
   docker exec ⟦bekci⟧ createdb -h /run/postgresql -U postgres uptime_yeni && \
   docker exec ⟦bekci⟧ pg_restore -h /run/postgresql -U postgres --exit-on-error --no-owner -d uptime_yeni /data/backups/tasima.dump && \
   docker exec ⟦bekci⟧ dropdb -h /run/postgresql -U postgres --force uptime && \
   docker exec ⟦bekci⟧ psql -h /run/postgresql -U postgres -d postgres -c "ALTER DATABASE uptime_yeni RENAME TO uptime"
   docker restart ⟦bekci⟧
   ```

6. Once everything works, delete the old folder.

## Moving to another server {#moving}

1. Take a [full backup](#full-backup) on the old server and copy the file to the new server.
2. Install Bekci the same way on the new server, then stop it and [restore](#restore) the backup.
3. Point the domain's DNS record to the new server.

Because the address stays the same, server agents reconnect without being reinstalled: the IP lock looks at the agent's IP address, not the panel's.
