---
id: first-steps
title: First steps
nav: First steps
description: Your first ten minutes after installing - admin account, first monitor, notification channel, status page, language settings and adding Bekci to your phone.
section: Usage
order: 7
slug: first-steps
---

Bekci is running and you can open the panel in your browser. This page walks you through what to do in the first ten minutes. On desktop the menu is on the left; on a phone it's at the bottom of the screen, and some sections such as **Settings** are inside the **More** menu.

## 1. Admin account {#admin}

The first time you open the panel, the **Welcome** screen asks you to create the admin account:

- **Username:** 3–32 characters; letters, digits, periods, hyphens and underscores.
- **Password:** at least 8 characters. Type the same in **Password (again)**.

Click **Create account** and you're taken straight into the panel. This screen appears only once, while there are no users yet.

> [!TIP] Turn on two-factor authentication
> With **Settings → My account → Two-factor authentication → Enable** you can also require the code from an authenticator app on your phone (Google Authenticator, Authy, 1Password…) at sign-in. Keep the recovery codes somewhere safe. If you forget your password: [password reset](/en/docs/troubleshooting/#password-reset).

> [!NOTE]
> The panel follows your browser's language on the sign-in screen, and there's a language switch there too. You can change your own interface language any time ([language settings](#language)).

## 2. Add your first monitor {#first-monitor}

1. On the **Monitors** page, click **Add monitor** (or **New** at the top right).
2. Choose **HTTP(S)** as the **Monitor type** (to watch a website or an API).
3. Give it a clear **Name** (e.g. “Company website”) and enter the site's address in **URL** (e.g. `https://example.com`).
4. **Check interval** is how often it's checked: at least 5 seconds, at most 24 hours. 60 seconds is a good start; short intervals such as 5-15 seconds write a record on every check, so use them only for targets that really need fast detection. The timeout cannot be longer than the check interval.
5. Click **Add monitor**.

![New monitor form: monitor type picker with web, network, database and system categories](/img/yeni-monitor-1600.webp)

> [!CHECK]
> The monitor appears in the list and the first check runs within a few seconds. If the site is up, it turns green; the response time and status bars update after every check without reloading the page.

> [!TIP] Recent checks
> The **Recent checks** section on a monitor's detail page lists the last 50 checks one by one: time, result, response time, message (e.g. `200 OK`, `timeout`) and, for multi-location monitors, the locations that produced the result. It answers "why did this count as an outage?" faster than the chart and refreshes itself as new results arrive.

> [!TIP] Domain expiry alert
> For HTTP(S), DNS and TLS certificate monitors Bekci also watches the domain registration: it resolves the target's registrable name (e.g. `www.example.co.uk` → `example.co.uk`), queries it over RDAP once a day and shows the result in the **Domain** card on the detail page (days left, expiry date, registrar). When it reaches the thresholds in **Settings → General → Domain alert days** (default 30, 14, 7, 1) the attached channels are notified: 7 days or less is critical, more is a warning; once per threshold. Only the main server queries, and monitors sharing a domain are updated with a single lookup. For TLDs without RDAP (some country codes) the card says "RDAP lookup is not available" and nothing is sent; on a network error the previous information is kept and no false alert is produced. You can turn the alert off per monitor with the **Domain expiry alert** checkbox in the monitor form.

> DNS monitors have four more options. **DNSSEC validation**: the query asks for DNSSEC and the monitor goes down if the server does not mark the answer as authenticated (AD). Validation is done by the DNS server, so pick a validating resolver (1.1.1.1, 8.8.8.8). **Query all authoritative servers**: every authoritative name server of the domain (up to 8) is queried directly; if one does not answer or the answers differ (e.g. an out-of-sync secondary), the monitor goes down and the message lists what each server returned. The name servers must be reachable on port 53. **Propagation resolvers**: tracks whether a domain or record change has reached public resolvers, for example during a migration. The same query goes to every resolver in the list (up to 10; e.g. `1.1.1.1, 8.8.8.8, 9.9.9.9`, or `address:port`); if one does not answer or its answer set differs from the DNS server above, the monitor goes down and the message says how many resolvers differ and what they returned. If an expected value is set, the sets are not compared and each answer must contain that value instead; use this for answers that vary by location, such as CDNs. **Notify when the record changes**: if the answer set (order ignored) differs from the previous check, one notification goes out with the old and new values and the monitor status does not change. It catches unauthorized changes to records that should stay put, such as MX, NS, SPF or the apex A record; changing the name or record type silently takes the new value as the baseline. It is sent to channels with the "Page content, DNS record or certificate changed" event enabled.

> [!TIP] Monitor templates
> If you keep setting up similar monitors, use **Save as template** at the top of the form to store the settings under a name; in a new monitor pick it from **Start from a template** and the form is filled in. A template carries the type, check interval, timeout, retries, notification channels, tags and locations; the address and type-specific settings (headers, body, expected value and so on) are not carried and are entered per monitor. Editors and admins add and delete templates; monitors created from a template are not affected when it changes or is deleted. Templates are not included in backups, and the iOS app form has no template picker.

> [!TIP] Slow response alert
> To hear about a site that is up but slow, fill in **Advanced settings → Response-time threshold (ms)** (e.g. 2000). When the average response time of the last N successful checks (**Averaging window**, default 3) exceeds the threshold, the monitor gets a **Slow** badge, a “responding slowly” notification goes to its channels and an incident of type “Slow response” opens on the **Incidents** page; it closes with once the average drops below 90% of the threshold. The status stays “Up” and uptime is not affected; if the monitor goes down, the slow-response incident closes quietly and a normal outage incident opens.
>
> If a fixed number is hard to pick, use **Slower than usual (x)** (e.g. 3): the same slow response incident opens when response time exceeds this multiple of its usual value (p95) for the same hour over the last 7 days. **At least (ms)** keeps small swings on very fast services from alerting. The baseline comes from the hourly summary, so this threshold only takes effect after a few days of data; used together with the fixed threshold, the lower one applies. The incident cause shows the usual value and the factor.

> [!TIP] Recovery confirmation
> On a flapping service a “recovered” alert after a single successful check can be premature. Set **Advanced settings → Recovery confirmation** to a number of extra successful checks (0-10, e.g. 2): a down monitor stays in the retrying state with the message “Confirming recovery (1/3)” until that many extra consecutive checks succeed; the incident stays open and no alert is sent, and checks run at the retry interval. A failed check in between resets the counter. 0 (default) recovers on the first success.

> [!TIP] Flapping detection
> To stop a service that keeps going down and up from sending an alert on every change, set **Advanced settings → Flapping threshold** to a number of changes (3-20) and **Flapping window** to minutes (5-1440, default 30). If the monitor changes between down and up that many times within the window it is marked as flapping: incidents are still opened and closed and a “Flapping” entry is added to the incident history, but down, recovery and reminder alerts are held. When there is no change for a whole window, flapping ends; if the final state differs from the last one you were told, a single alert is sent with the message “Flapping ended (N state changes)”, otherwise nothing is sent. 0 (default) turns it off. The state is kept in memory; counting starts over when the panel restarts.

### Monitor types {#monitor-types}

The **Monitor type** picker offers 34 types in four groups:

| Group | Types | What for |
|---|---|---|
| Web | HTTP(S), HTTP (multi-step), Certificate transparency, External status page, Uptime Kuma status page, WordPress | Websites and APIs, status pages of services you depend on; headers, body, authentication, keyword and JSON query checks, SSL and domain expiry alerts |
| Network and protocols | TCP Port, UDP Port, Ping, DNS, TLS certificate, SMTP, IMAP, POP3, Mail round-trip, RBL blacklist, Email domain (SPF/DMARC/DKIM), Microsoft SNDS, NTP time server, SFTP, SSH host key, FTP / FTPS, WebSocket, gRPC, MQTT, Mosquitto, EMQX, RabbitMQ, Beanstalkd, Gearman, ClamAV, Rspamd, OpenVPN, Kafka, Kafka Connect, Redpanda, Centrifugo, SIP (OPTIONS), RADIUS, Game server, SNMP, dnsdist, Technitium DNS, mailcow, NetBird, MikroTik RouterOS, OpenWrt, FortiGate | Servers, ports, domains, mail servers, time servers, PBXs, file transfer, message queues, event streams and network devices |
| Database | MySQL / MariaDB, PostgreSQL, Microsoft SQL Server, Redis, Memcached, MongoDB, Elasticsearch / OpenSearch, ZooKeeper, HashiCorp Vault / OpenBao, Consul, Nomad, CouchDB, Couchbase, PgBouncer, Pgpool-II, ProxySQL, MariaDB MaxScale, ArangoDB, YugabyteDB, etcd, NATS, ClickHouse, InfluxDB, Kapacitor, Patroni, CockroachDB, Apache Solr, Trino / Presto, ScyllaDB, Dgraph, Qdrant, Weaviate, Milvus, Apache Doris, Apache Pinot, ksqlDB, Quickwit, Vespa, Manticore Search | Connects to the database and runs a simple query |
| System and signals | Docker container, Prometheus targets, Prometheus Pushgateway, Alertmanager, Traefik, Caddy, Envoy, Kong Gateway, Tyk Gateway, Apache APISIX, Woodpecker CI, Woodpecker pipeline result, Drone build result, Travis CI build result, AppVeyor build result, Semaphore CI pipeline result, Bitbucket Pipelines result, GoCD pipeline result, Concourse job result, Argo Workflows last run, CircleCI pipeline result, TeamCity, TeamCity build result, Portainer, Rundeck, Camunda 8 / Zeebe, Mattermost, Zammad, Ollama, vLLM, NVIDIA Triton, Hugging Face TGI, LiteLLM, Langfuse, Unleash, OpenFGA, MLflow, Hasura, PocketBase, Directus, Paperless-ngx, Ory Kratos, BookStack, Chatwoot, Frigate NVR, Gatus, Coder, Healthchecks.io, Sonarr / Radarr (*arr), Plausible CE, Gotify, Gotenberg, VMware vCenter, Gitea / Forgejo, Graylog, Netdata, Glances, Scrutiny, changedetection.io, SABnzbd, Proxmox Backup Server, Beszel, Coolify, LibreNMS, Octopus Deploy, oVirt / OLVM, AWX / Ansible Automation Platform, Rancher, Veeam Backup & Replication, TrueNAS, OPNsense, UniFi Network, PRTG, Nagios XI, Zabbix, Icinga 2, Checkmk, Home Assistant, Unraid, OpenMediaVault, Synology DSM, Xen Orchestra, TP-Link Omada, JFrog Artifactory, Headscale, Tailscale, Wazuh, Nginx Proxy Manager, Grafana, Grafana Loki, Immich, Jellyfin, Emby, Plex, Kopia, UrBackup, Duplicati, Speedtest Tracker, Traccar, qBittorrent, Transmission, NZBGet, Bazarr, Matrix Synapse, Deluge, aria2, FlareSolverr, cPanel / WHM, Plesk, HestiaCP, DirectAdmin, GitHub Actions runners, GitHub Actions workflow, GitHub Actions queue, Gitea / Forgejo Actions, GitLab runners, Azure DevOps agent pool, Azure Pipelines, Buildkite agents, Buildkite build result, Bitrise build result, Codemagic build result, Bamboo build result, Buddy.Works pipeline result, AWS CodePipeline result, Google Cloud Build result, Google Cloud Run service, GitLab pipeline, Watchtower, authentik, Cloudflare Tunnel, Argo CD, Redash, OpenProject, Supabase, Listmonk, SonarQube, Prefect, n8n, Syncthing, AdGuard Home / Pi-hole, Nextcloud, Jenkins, Jenkins job result, Apache Airflow, Harbor, MinIO, SeaweedFS, Garage, Jitsi Videobridge, Keycloak, GitLab, Apache Tomcat, Sonatype Nexus, Logstash, Apache Flink, Apache Spark, Hadoop HDFS, Hadoop YARN, Apache NiFi, Fluentd, Apache Storm, Grafana Tempo, VictoriaMetrics vmalert, Celery, PowerDNS, BIND, Unbound, Sentry, Push, Incoming alert, Manual, Group | Container health; cron jobs sending regular signals; turning Alertmanager/Grafana alerts into incidents; combining several monitors into one status (group rules: "any", "all" or "more than N% down") |

#### Experimental types {#experimental}

Types marked **Experimental** next to their name in the type picker have not been tested against the real service yet, only against test servers that mimic the service's documented responses. They work, but an unexpected response format in a real installation may give a wrong result; if you see one, please report it. A type loses the mark once it has been tested against the real service. The current list is also in the API: `GET /api/monitor-types` (`experimental` field).

New types tested against the real service: `apisix`, `ct`, `dnsfilter`, `garage`, `nextcloud`, `pgbouncer`, `pgpool`, `proxysql`, `pushgateway`, `syncthing`, `trino`, `unbound`.

Experimental types (85): <!-- deneysel-liste -->`amplify_job`, `aws_acm`, `aws_apprunner`, `aws_autoscaling`, `aws_backup`, `aws_batch`, `aws_beanstalk`, `aws_cloudformation`, `aws_cloudwatch`, `aws_codebuild`, `aws_codedeploy`, `aws_codepipeline`, `aws_config`, `aws_datasync`, `aws_dms`, `aws_dynamodb`, `aws_ec2_status`, `aws_ecs`, `aws_efs`, `aws_eks`, `aws_elasticache`, `aws_elb_targets`, `aws_emr`, `aws_firehose`, `aws_fsx`, `aws_glue`, `aws_kms`, `aws_lambda`, `aws_mq`, `aws_msk`, `aws_mwaa`, `aws_network_firewall`, `aws_rds`, `aws_rds_cluster`, `aws_redshift`, `aws_route53_health`, `aws_sagemaker`, `aws_secrets`, `aws_ses`, `aws_sqs`, `aws_stepfunctions`, `aws_storage_gateway`, `aws_tgw`, `aws_transfer`, `aws_vpn`, `aws_workspaces`, `azure_agents`, `bamboo_build`, `bitrise_build`, `buddy_pipeline`, `buildkite_agents`, `buildkite_build`, `cfpages_deploy`, `codemagic_build`, `cpanel`, `directadmin`, `doapp_deploy`, `flyio_machines`, `fortigate`, `gcp_cloudbuild`, `gcp_cloudrun`, `harness_pipeline`, `heroku_release`, `koyeb_deploy`, `netlify_deploy`, `northflank_build`, `octopus`, `omada`, `ovirt`, `prtg`, `railway_deploy`, `render_deploy`, `scalingo_deploy`, `semaphore_pipeline`, `snds`, `synology`, `tailscale`, `triton`, `unifi`, `unraid`, `upsun_activity`, `vcenter`, `veeam`, `vercel_deployment`, `xenorchestra`<!-- /deneysel-liste -->

**Windows integrated authentication (NTLM):** in the HTTP(S) monitor's advanced settings set **Authentication** to **NTLM (Windows)** and enter the username as `DOMAIN\user` or `user@domain`. Bekci performs an NTLMv2 handshake for addresses such as IIS, Exchange (OWA/EWS) and SharePoint where basic auth is disabled; in this mode the request uses HTTP/1.1 over a single connection. Use a separate read-only account for monitoring. Kerberos (Negotiate) is not supported.

The **Push** monitor works the other way round: Bekci doesn't check anything, it waits for your cron job or script to report in at regular intervals. After you save the monitor you get a unique address; your job calls it every time it runs, and if the call doesn't arrive the monitor goes **down**:

```bash
curl -fsS "https://⟦bekci.example.com⟧/api/push/⟦TOKEN⟧?status=up&msg=ok&ping=120"
```

Send `status=down` to report a failure. If your job is sometimes late (e.g. a 30-minute backup that occasionally takes 40), use the **Grace period (sec)** field in the form to allow extra time on top of the expected interval; the monitor only goes down once interval + grace period have passed. If the address leaked, the **Regenerate URL** button in the monitor form creates a new one; the old address stops working immediately.

**Start / finish and exit code.** If your job calls `/api/push/⟦TOKEN⟧/start` when it begins, the run time is recorded as the response time (ms) on the finish signal and shows in the event history; the monitor page shows the average and last run time, and the push card has copyable example commands. You can send the script's exit code directly: `?exit=N` or `/api/push/⟦TOKEN⟧/N` (0 = up, 1-255 = down, "exit code N" is added to the message); `/fail` reports a failure. The paths are Healthchecks.io compatible. If **Maximum run time (sec)** (`max_runtime_sec`) is set in the monitor form and no finish signal arrives that long after `/start`, the monitor goes down with "job did not finish". The start time is kept in memory; if the panel restarts, that run's duration is not measured.

```bash
curl -fsS "https://⟦bekci.example.com⟧/api/push/⟦TOKEN⟧/start"
./backup.sh; curl -fsS "https://⟦bekci.example.com⟧/api/push/⟦TOKEN⟧/$?"
```

**Signal by name and auto-create.** In **Settings > General > Push key** an admin generates a single key for the panel (the plain key is shown only once; the panel stores only its hash). Any job can then signal by monitor name without knowing its token: `/api/push/k/⟦KEY⟧/⟦name⟧`. In the URL the name is lowercase with dashes ("Nightly Backup" -> `nightly-backup`). With `?create=1` a push monitor with that name is created if missing (interval 1 day, grace 1 hour, default notification channels; at most 1000 push monitors); change the schedule later in the form. The `/start`, `/fail` and `/N` exit code paths work here too. A wrong key returns 404, several monitors matching the same name return 409. Deleting the key turns signals by name off; token URLs keep working.

```bash
./backup.sh; curl -fsS -m 10 --retry 3 "https://⟦bekci.example.com⟧/api/push/k/⟦KEY⟧/nightly-backup/$??create=1"
```

**Send the job output.** If you send the signal with `POST`, the first 10 KB of the body is stored as the monitor's **last output** and shown in the **Last output** card on the monitor page; longer bodies are cut, invalid UTF-8 and control characters (except newline and tab) are removed. When the output arrives with a "down" signal (`/fail` or a non-zero exit code) it is also added to the incident record, so the incident page shows the output at the moment of failure. A request without a body or a `GET` keeps the previous output. Outputs in incident records are kept for the **Request/response capture (days)** period under **Settings → General**.

```bash
./backup.sh > /tmp/backup.log 2>&1; curl -fsS -m 10 --data-binary @/tmp/backup.log "https://⟦bekci.example.com⟧/api/push/⟦TOKEN⟧/$?"
```

**Keywords in the output.** If **Error keyword in body** (`body_keyword_down`) is set in the monitor form and the `POST` body of a success signal contains it, the signal counts as a failure (e.g. the script exited 0 but its output contains `ERROR`). If **Expected keyword in body** (`body_keyword_up`) is set, the body must contain it; if it does not, or the signal arrived without a body (`GET`), it counts as a failure. Matching is case-insensitive and looks at the first 10 KB of the body; a failure signal (`/fail`, non-zero exit code) is always a failure.

**Jobs that run at set times (cron).** For jobs such as a backup that runs every night at 02:00, choose **Cron (at set times)** under **Schedule** and enter a **Cron expression** (five fields: minute hour day-of-month month day-of-week; e.g. `0 2 * * *`). If **Time zone** is empty, `Europe/Istanbul` is used. The form shows the next expected times. After each signal, once the next cron time plus the grace period has passed, the monitor reports “no signal”; if a run is missed it stays down until the next scheduled time.

#### Signal by email {#email-signal}

Devices and software that can only send email (backup software, NAS, routers, UPS) mail an address when a job finishes. Bekci does not read incoming mail itself; an email routing service forwards the message to the push URL as a `POST`. If the subject or body contains a failure word, `?status=down` is added, and the body is stored as the **last output** (see above).

**Cloudflare Email Routing + Worker.** If your domain is on Cloudflare: enable **Email > Email Routing**, create the Worker below under **Email Workers**, give it the push URL as a secret (`wrangler secret put PUSH_URL`, value `https://⟦bekci.example.com⟧/api/push/⟦TOKEN⟧`), then under **Routing rules** route a hard-to-guess address (e.g. `backup-7f3k9@⟦example.com⟧`) to this Worker. Enter that address as the device's notification address.

```js
export default {
  async email(message, env) {
    // Optional: accept only a known sender
    // if (message.from !== "nas@example.com") return message.setReject("not allowed");
    const subject = message.headers.get("subject") || "";
    const body = (await new Response(message.raw).text()).slice(0, 10000);
    const failed = /fail|error|hata|başarısız|basarisiz/i.test(subject + "\n" + body);
    const url = new URL(env.PUSH_URL);
    url.searchParams.set("msg", subject.slice(0, 200));
    if (failed) url.searchParams.set("status", "down");
    await fetch(url, { method: "POST", body: subject + "\n\n" + body });
  },
};
```

Adjust the word list to the text your device sends (e.g. drop `body` from the regular expression to look at the subject only). If no success mail arrives, the monitor reports "no signal" once the push interval plus tolerance has passed; setting the schedule with **Cron** to match the device's send time works best.

**Mailgun Inbound (alternative).** If inbound mail is enabled for the domain in Mailgun, create two rules under **Receiving > Routes**: first, with priority 0, `match_header("subject", "(?i).*(fail|error).*")` with `forward("https://⟦bekci.example.com⟧/api/push/⟦TOKEN⟧?status=down")` and `stop()`; then, with priority 1, `match_recipient("backup-7f3k9@⟦example.com⟧")` with `forward("https://⟦bekci.example.com⟧/api/push/⟦TOKEN⟧")`. Mailgun posts the message as form data, so the last output card shows the raw form fields. SendGrid Inbound Parse works the same way but only sends to a single URL; if you need to tell failures apart, use the Cloudflare Worker.

**Security.** The sender address of an email is easy to forge. Keep the routing address as secret as a token and make it unguessable; a fake "success" mail could hide a real failure. If the push token leaks, regenerate it in the monitor form and update the Worker secret.

#### HTTP response headers and time limit {#http-headers}

In an HTTP(S) monitor, **Advanced settings → Response headers and time** lets you define up to 10 header conditions: header name, condition (**Exists**, **Equals**, **Contains**, **Regex**) and expected value. Every condition must hold; if a header is missing or does not match, the monitor is down. Example: **Regex** `max-age=\d{7,}` on `Strict-Transport-Security` makes sure your HSTS lifetime has not been shortened.

If **Response time limit (ms)** is set, a response slower than this marks the monitor **down** (0 = no limit). This is separate from the **Response-time threshold** (slow response), which only warns and keeps the status “Up”.

> [!NOTE]
> Both fields require up-to-date probe agents; an older agent ignores them.

#### Page content changed {#content-change}

On an HTTP(S) monitor, enabling **Notify when page content changes** under **Content check** makes Bekci store a digest (SHA-256) of every successful response body; when it differs from the previous check, the monitor's channels get one **Page content changed** notification with a short excerpt of the previous and the new content. The monitor status and uptime are not affected; channels can filter the event as **Page content changed**. The **Page content** card on the monitor detail page shows when the content last changed, with the previous and current excerpts.

If you fill in **Part to watch** with a regular expression, the first match (or its first group) is compared instead of the whole body; e.g. `<h1>(.*?)</h1>` watches only the heading. Without a match nothing is compared for that check. The first check and a changed expression take a new baseline without notifying; during maintenance the baseline is updated but no notification is sent.

> [!WARNING]
> On dynamic pages with clocks, session tokens, ads or random ids the whole body changes on every check and every check notifies. Select only the part you want to watch with an expression on such pages.

#### SSL certificate changed {#cert-change}

On an HTTP(S) monitor, **When the certificate changes** tracks the SHA-256 fingerprint of the certificate the server presents. With **Only on unexpected changes**, a notification is sent when the new certificate comes from a different issuer, or when the old certificate still had more than 30 days left; a routine renewal (same issuer, less than 30 days left) stays silent. **On every new certificate** also reports renewals. The notification shows the issuer, expiry date and the start of the fingerprint of the previous and new certificate; in channel filters it is selected together with **Page content changed**.

The first certificate seen becomes the baseline. The last 5 certificates are kept: if different CDN edges serve different certificates, one of them coming back does not notify. The change is only checked on the main server's own check (probes do not send fingerprints), and not during maintenance.

#### Prometheus metric threshold {#prometheus}

In an HTTP(S) monitor, choose **Prometheus** as the **Content check**: the URL must be a `/metrics` endpoint (Prometheus or OpenMetrics text format; node_exporter, your application's own endpoint, etc.). The **Metric selector** is a metric name with optional labels, e.g. `up{job="api"}`, `queue_depth`, `http_requests_total{code="500",path!="/health"}`; labels support only `=` and `!=`. Every series matching the selector must meet the condition (`==`, `!=`, `>`, `>=`, `<`, `<=` and a number); if none match or one fails, the monitor is down and the message says how many series failed (the value read is not shown). Counters (`_total`) only grow, so gauges suit threshold checks better. Only an admin can add a Prometheus check that targets an internal network address.

#### Bypass caches {#cache-bust}

When a site behind a CDN or cache goes down, the cache may keep serving the old page for a while and the monitor wrongly looks up. With **Bypass caches** enabled on an HTTP(S) monitor, every request gets a random `_bekci` query parameter (e.g. `?_bekci=3f9a...`) and sends `Cache-Control: no-cache` and `Pragma: no-cache` (headers you set yourself are kept). Leave it off for endpoints that reject unknown query parameters.

#### GraphQL {#graphql}

In an HTTP(S) monitor, choose **GraphQL** instead of the request body under **HTTP request**: the query and optional variables (a JSON object, e.g. `{"id": "api"}`) are sent as `POST` with a `{"query", "variables"}` JSON body, and the method is fixed to POST. GraphQL servers often return errors with HTTP 200, so even when the status code is accepted the monitor is down if `errors[]` is not empty (the first error is shown) or `data` is missing. You can also check the result with the **JSON** content check, e.g. `data.health.status` `==` `ok`. As with keyword and JSON checks, only an admin can add a GraphQL monitor that targets an internal network address.

#### HTTP (multi-step) {#http-steps}

Checks API flows that log in, get a token and then call a protected endpoint with it, as one monitor. Pick **HTTP (multi-step)** as **Monitor type** and add up to 10 steps. Steps run in order over the same connection and cookies and stop at the first failure. Each step has its own method, URL, headers, body and **Validation** section (accepted codes, text to find, JSON query, response header conditions, time limit).

**Extract variables** takes a value from a step response: **JSON path** (`data.token`), **Header** (`Location`) or **Regular expression** (first capture group). The step fails if no value is found. Later steps use it as `{{token}}` in the URL, headers and body; values are escaped in URLs, write `{{raw:token}}` for the raw value. Put passwords and API keys under **Secrets** and use them as `{{secret.name}}`. Example:

| Step | Request | Variable |
|---|---|---|
| login | `POST https://api.example.com/login`, body `{"user":"monitor","pass":"{{secret.password}}"}` | `token` = JSON path `data.token` |
| profile | `GET https://api.example.com/me`, header `Authorization: Bearer {{token}}` | |

On success the message shows the step count and total time; on failure, the failing step (e.g. `Step 2/2 'profile': 401 Unauthorized`). The **Steps** card in the incident detail shows each step's code and time. Before saving, **Try now** runs the flow once; the result is not stored and no notification is sent.

Secrets, extracted variables and step headers/bodies are hidden in records, messages and incident details. If you change the host in a step URL, the step names or their order on a saved monitor, you are asked to enter the secrets again (secrets are never moved to another server). The minimum check interval is 60 s; the timeout covers the whole flow. This type needs up-to-date check point agents; older agents get no jobs. Steps are edited only in the web panel, not in the mobile app.

#### IP version {#ip-version}

By default a **Ping** monitor goes down only when no reply arrives at all. Set **Loss limit (%)** to also mark it down when packet loss exceeds that percentage, and **Round-trip limit (ms)** when the average round-trip exceeds it (e.g. 5 packets with a 40% limit: down once 3 packets are lost). 0 turns a limit off.

HTTP(S), TCP Port, Ping and TLS certificate monitors have an **IP version** field: **Automatic**, **IPv4** or **IPv6**. With IPv4 or IPv6 the name is resolved only to that version and the connection uses it. To watch both paths of a dual-stack server separately, add two monitors for the same target, one IPv4 and one IPv6; you then also hear about it when only the IPv6 path breaks.

#### TLS health {#tls-health}

In a TLS certificate monitor, setting **Minimum TLS version** (under **Advanced**) to TLS 1.2 or TLS 1.3 makes Bekci also try a handshake with an older version on every check; if the server accepts it, the monitor goes down and the message names the accepted version (e.g. "Server accepts TLS 1.1"). When the certificate can't be verified because the server does not send its issuing (intermediate) certificate, the message says **Missing intermediate certificate** instead of a generic SSL error and shows the certificate's AIA address if present: some browsers fill this gap themselves, mail clients and most applications don't; configure the server with the full chain (fullchain).

With **Check revocation (OCSP)** on, Bekci checks whether the issuer has revoked the certificate: if the server staples an OCSP response in the handshake it uses that, otherwise it asks the OCSP responder named in the certificate. A revoked certificate makes the monitor go down ("Certificate revoked (OCSP, date)"). If the responder cannot be reached or the certificate has no OCSP address, the status stays the same and the message gets an "OCSP check failed" note. The local network restriction also applies to the responder. Some issuers (e.g. Let's Encrypt) have shut down their OCSP service, so a note on such certificates is expected.

#### RBL blacklist {#rbl}

Watches whether your mail server's IP address is listed on DNS blacklists (DNSBL). Enter an IP in **IP address or domain** to check that address, or a domain to check the IPv4 addresses of its A record and MX servers. If **Blacklists** is empty, 14 common lists are used (Spamhaus, SpamCop, Barracuda, UCEPROTECT 1, etc.); you can supply your own, one per line. If the address appears on any list, the monitor goes down and the message names the list.

Every list that reports nothing is also asked for the test address `127.0.0.2` (RFC 5782: every working blacklist lists it). A list that does not list the test address is shown in the message as “could not be queried” and is not counted as clean; if no list can be verified, the monitor is down. If you enter your own list, make sure it has the test entry.

> [!WARNING]
> Spamhaus does not answer queries from public resolvers such as 1.1.1.1 or 8.8.8.8; the result is then “could not be queried”, never a false clean. Leave **DNS resolver** empty (the server's own resolver) or enter your own. Because list operators block frequent queries, the check interval is at least 1 hour.

#### PostgreSQL replication {#pg-replication}

The PostgreSQL monitor has two replication checks under advanced settings (they cannot be combined, 0 = off):

- **Replica lag limit (s)**: the monitored server must be a replica. Lag is measured as `now() - pg_last_xact_replay_timestamp()`; when received and replayed WAL are equal (no writes on the primary) lag counts as 0. The monitor goes down when the limit is exceeded, when the server was promoted to primary, or when the replica has not replayed any transaction yet. The message shows the lag (`Query successful (1 row); replica lag 2 s`).
- **Minimum streaming replicas**: the monitored server must be a primary with at least this many replicas in `streaming` state in `pg_stat_replication`. That view only shows the state to privileged users; run `GRANT pg_monitor TO <user>;` for the monitoring user (the message tells you if it is missing).

#### PostgreSQL connections and long transactions {#pg-connections}

Thresholds under advanced settings, usable together with the replication checks (0 = off):

- **Connection percentage limit (%)**: the monitor goes down when client connections in `pg_stat_activity` exceed this percentage of `max_connections`. The message shows the count (`connections 42/100 (42%)`).
- **Longest open transaction limit (s)**: the monitor goes down when the oldest open transaction on any other connection (`idle in transaction` included) is older than this. Long open transactions block VACUUM and hold locks. To see other users' transactions, run `GRANT pg_monitor TO <user>;` for the monitoring user; the message tells you when connections are hidden.
- **XID age limit (%)**: the monitor goes down when the oldest database's `age(datfrozenxid)` exceeds this percentage of the transaction ID wraparound limit (2^31, about 2.1 billion). A PostgreSQL server close to the limit stops accepting writes; this warns you early when autovacuum falls behind. The message shows the percentage and the database name (`XID age 12.4% (app)`); no extra privileges are needed. 50 is a good starting point.

#### MongoDB replica set {#mongo-replica}

Under **Replica set** in the advanced settings of the MongoDB monitor:

- **Expected role**: Primary or Secondary. The monitor goes down when the role reported by `hello` differs (for example the primary changed after an election) or the server is not in a replica set. To watch a single member add `directConnection=true` to the URI (`mongodb://monitor:password@db2:27017/?directConnection=true`).
- **Member health check**: `replSetGetStatus` must show a primary; the monitor goes down when the number of members that are unreachable or in a state other than PRIMARY/SECONDARY/ARBITER (such as RECOVERING or STARTUP2) exceeds the **Unhealthy member limit**. The message names the affected members.
- **Replica lag limit (s)**: the monitor goes down when the `optimeDate` gap between the primary and the furthest secondary exceeds this limit; it also turns on the member health check. The message shows a summary (`Ping successful; primary; 3 members, 0 unhealthy, lag 0 s`).

Grant the monitoring user status access: `db.getSiblingDB("admin").grantRolesToUser("monitor", ["clusterMonitor"])`.

#### Redis role and memory {#redis-role}

Under **Replication and memory** in the advanced settings of the Redis monitor:

- **Expected role**: Master or Replica. When the `INFO replication` role differs (for example a replica was promoted after a failover) the monitor goes down. With Replica, `master_link_status` must be `up`; when the link is broken the message shows for how many seconds.
- **Memory threshold (%)**: the monitor goes down when `used_memory` exceeds this percentage of `maxmemory` (system memory when there is no limit). The message shows the usage (`PONG; master, 2 replicas; memory 41%`).

With an ACL user, grant `+info` for the `INFO` command.

**Queue length**: when a key and a **Length limit** are set under **Key check**, the monitor reads the key type (`TYPE`) and its item count: list `LLEN`, stream `XLEN`, sorted set `ZCARD`, set `SCARD`, hash `HLEN`. The monitor goes down when the count exceeds the limit (for example a Sidekiq, Celery or BullMQ queue is backing up). A missing key counts as 0; a plain string key cannot be measured and the monitor goes down. The expected value is not checked in this mode. For an ACL user, `+type +llen +xlen +zcard +scard +hlen` plus a key pattern (`~queue:*`) is enough.

**Cluster and Sentinel**: in the same advanced section, **Check cluster state** makes the monitor read `CLUSTER INFO`; it goes down when `cluster_state` is not `ok` or there are failed slots (`cluster_slots_fail`) (`PONG; küme ok, 6 düğüm, 16384 slot`). The database index must be 0 in cluster mode; if the server is not in cluster mode the message says so. When a **Sentinel master name** is set, the address must be a Sentinel (usually port 26379): the monitor asks `SENTINEL MASTER <name>` and goes down when the master is flagged `s_down` or `o_down`, the Sentinel cannot reach it, or the visible Sentinel count (`num-other-sentinels` + 1) is below the `quorum` (no failover possible). Key, role and memory checks are skipped in Sentinel mode. For an ACL user, `+cluster|info` (cluster) or `+sentinel|master` (Sentinel) is enough.

#### MySQL/MariaDB replication {#mysql-replication}

Under the advanced settings of the MySQL / MariaDB monitor:

- **Replica check**: the monitored server must be a replica. The monitor goes down when `SHOW REPLICA STATUS` (`SHOW SLAVE STATUS` on older versions) is empty, or when the IO or SQL thread of any channel is not `Yes`; `Last_IO_Error` / `Last_SQL_Error` is added to the message. Grant the monitoring user `GRANT REPLICATION CLIENT ON *.* TO '<user>'@'%';` (MariaDB 10.5+: `REPLICA MONITOR`).
- **Replica lag limit (s)**: when set, the replica check is turned on too; the monitor goes down when `Seconds_Behind_Source` exceeds the limit or is `NULL` (connection broken). The message shows the lag (`Query successful (1 row); replica lag 0 s`).
- **Galera cluster check** (MariaDB Galera, Percona XtraDB Cluster): via `SHOW GLOBAL STATUS LIKE 'wsrep\_%'` the node must be in the primary component (`wsrep_cluster_status = Primary`), ready (`wsrep_ready = ON`) and synced (`wsrep_local_state_comment = Synced`); a node donating SST (`Donor/Desynced`) or detached from the cluster counts as down. On a server without Galera the monitor is down with "not in a Galera cluster". No extra privileges needed.
- **Galera cluster size minimum**: when set, the Galera check is enabled too; if `wsrep_cluster_size` is smaller (a node dropped out) the monitor is down. The message shows the size (`Galera synced, cluster size 3`).

#### Email domain (SPF/DMARC/DKIM/MTA-STS/BIMI) {#mailauth}

Watches the authentication records of your sending domain; it sends no mail and only reads DNS. Enter `example.com` in **Domain**. Checked:

- **SPF**: there must be a single `v=spf1` record; the `include` and `redirect` chain is followed, and more than 10 DNS lookups (include, a, mx, ptr, exists, redirect) is a problem (receivers then treat SPF as an error). `+all` allows anyone and is a problem; loops and includes without an SPF record are caught too.
- **DMARC**: a single `v=DMARC1` record at `_dmarc.example.com` with a valid `p=` policy. With **Mark down when DMARC is p=none** on, monitoring mode counts as a problem too; when off it only appears in the message. If a subdomain has no record, the organizational domain's record applies (`example.com` for `mail.example.com`; its `sp=` policy if present) and the message shows `DMARC p=reject (example.com)`.
- **DKIM**: for each selector in **DKIM selectors**, a non-empty `p=` key at `<selector>._domainkey.example.com` (an empty `p=` is a revoked key). The selector is the `s=` value in the `DKIM-Signature` header of a received message (Google Workspace `google`, Microsoft 365 `selector1`/`selector2`).
- **MX**: at least one MX record; turn this off with **Sending only** for sending subdomains that do not receive mail.
- **MTA-STS** (optional, **Check MTA-STS**): a single `v=STSv1; id=...` record at `_mta-sts.example.com` and the policy file `https://mta-sts.example.com/.well-known/mta-sts.txt` (valid certificate, no redirect, `text/plain`). The policy needs `version: STSv1`, a `mode` (enforce, testing, none), `max_age` and at least one `mx` line; every MX record must match an `mx` pattern (`*.example.com` matches a single label only). With **Accept only mode=enforce** on, testing and none count as problems too.
- **TLS-RPT** (optional, **Check TLS-RPT**): a single `v=TLSRPTv1` record at `_smtp._tls.example.com` with `rua=` addresses starting with `mailto:` or `https:`.
- **BIMI** (optional, **Check BIMI**): a single `v=BIMI1` record at `default._bimi.example.com` (or the name given in **BIMI selector**). The `l=` logo must be served over https as `image/svg+xml`, at most 32 KB and SVG Tiny PS (`baseProfile="tiny-ps"`); when `a=` is set, the VMC/CMC certificate is fetched over https as PEM. With **Require VMC** on, a record without `a=` counts as down. BIMI requires DMARC `p=quarantine` or `p=reject`. The certificate chain and its match with the logo are not verified.

If anything is wrong the monitor goes down and the message lists every finding (`SPF exceeds the 10 DNS lookup limit (12); No DMARC record`). Records change rarely, so the check interval is at least 1 hour.

#### Certificate transparency {#ct}

Tells you when a new TLS certificate is issued for your domain. Every certificate is written to public certificate transparency (CT) logs before it is used; Bekci reads these logs through the crt.sh index. This way you notice certificates obtained outside your control (an old provider, a hijacked DNS account or another team). Enter `example.com` in **Domain**; with **Also watch subdomains** on, names such as `www.example.com` and `api.example.com` count too. Expired certificates are ignored.

- **Notify on a new certificate**: the first check only records a baseline; afterwards one notification is sent when the newest certificate changes (name, issuer and date of the old and new certificate). The monitor status does not change. With auto-renewed certificates expect one notification per renewal. The notification goes out if the channel's "Page content, DNS record or certificate changed" event is enabled.
- **Allowed issuers**: one name per line (`Let's Encrypt`, `DigiCert`); matching part of the issuer name is enough. When set, the monitor is down while a valid certificate from any other issuer exists, and the message lists those certificates.

crt.sh is free and needs no key but is often slow; when it cannot be reached the monitor stays up, the message says "check skipped" and no comparison is made. Bekci only sends the domain name out. The check interval is at least 1 hour; a certificate written to the CT logs usually appears on crt.sh within minutes to a few hours.

#### External status page {#external-status-page}

Watches the status page of a service you depend on (GitHub, Cloudflare, your payment provider), so you can tell at a glance whether an outage is on your side or theirs. The Atlassian Statuspage format `/api/v2/summary.json` is read; Bekci status pages serve this format too. Enter the page root (`https://www.githubstatus.com`) or the full `summary.json` address in **Status page address**. If **Component** is empty, the overall page indicator (none, minor, major, critical) is used; if set, only that component's status (name as on the page, case-insensitive). If the same name appears in several groups, the worst status is used; to watch just one, enter `Group / Component`. For a component, degraded performance counts as minor, partial outage as major, major outage as critical; maintenance counts as up. **Down from level** (default major) and above opens an outage; lesser issues and the names of open incidents on the page appear in the message. If the component is not found or the response is not in Statuspage format, the monitor is down. At most 1 MiB of the response is read and the check interval is at least 5 minutes.

#### Uptime Kuma status page {#kuma-status}

Watches the monitors on the public status page of an Uptime Kuma installation (for example another team's or a customer's Kuma). Each check reads the unauthenticated `GET /api/status-page/heartbeat/<slug>` and takes the latest heartbeat of every monitor; names come from `GET /api/status-page/<slug>`. Enter the root (`https://kuma.example.com`) in **Uptime Kuma address** and the **Status page slug**, or paste the full page address (`https://kuma.example.com/status/main`) and the slug is taken from it. When more monitors than **Allowed down** (default 0) are down in their latest heartbeat, the monitor is down and the first 5 are listed in the message with the Kuma message. Pending monitors are noted in the message and count as down when **Count pending as down** is on; monitors in maintenance are not counted. **Monitor name filter** (comma-separated, trailing `*` for prefix) counts only matching monitors; if none match, the monitor is down. An unknown slug (404), a page with no monitor that has a result, or a response that is not from Uptime Kuma is down too. Kuma does not report pausing on this endpoint: a paused monitor counts with its last state. Redirects are not followed.

#### Microsoft SNDS {#snds}

Watches whether Outlook.com/Hotmail blocks your mail servers, and your sending IP reputation, through Microsoft SNDS (Smart Network Data Services). First link your IP ranges to your SNDS account, then copy the key from the **Automated Data Access** page in SNDS into **Access key** (the key is stored as a secret). On every run Bekci looks at two things: the IP ranges Microsoft blocks and the last day's filter result (green, yellow, red). A blocked range or a red result puts the monitor down; yellow appears in the message, and also counts as down when **Treat yellow as down** is on. If you enter addresses or ranges (203.0.113.0/24) in **Only these IPs**, only those are evaluated. The message shows `[complaint rate / trap hits]` next to each IP. SNDS data refreshes once a day, so the check interval is at least 1 hour.

#### NTP time server {#ntp}

Sends an SNTP request to the NTP server (UDP 123) and measures the clock offset and stratum in the reply. **Clock offset limit (ms)** defaults to 500; above it the monitor is down. If **Stratum limit** is set (1-15), a higher stratum also marks it down; 0 does not check. A server that refuses the request (KoD) or whose own clock is not synchronised (alarm state, or stratum 0 with an empty, `INIT` or `STEP` code) is down as well.

> [!NOTE]
> The offset is measured against the clock of the machine running the monitor. If the Bekci server or probe clock has drifted, even a good NTP server will look out of range; check synchronisation on that machine with `timedatectl` first.

#### IMAP and POP3 {#imap-pop3}

**IMAP** and **POP3** connect to the mailbox server and read the greeting and capability list (IMAP `CAPABILITY`, POP3 `CAPA`). **Security** can be **TLS (implicit)** (IMAP 993, POP3 995), **STARTTLS** (IMAP 143; STLS for POP3, 110) or **None (plain connection)**; with TLS the certificate expiry is tracked too. If **Username** is set a login is tried (IMAP `LOGIN`, POP3 `USER`/`PASS`); no mail is read and no mailbox is selected. If empty, only the server response is checked. The password is masked when saved and never shown. We recommend a separate mail account used only for monitoring.

#### SFTP and FTP / FTPS {#sftp-ftp}

**SFTP** connects over SSH, signs in with a password or a **Private key** (OpenSSH or PKCS#8, with **Key passphrase** if needed) and opens the SFTP subsystem. If **Path to check** is set, that file or directory must exist; handy for making sure the nightly backup file was created. If **Host key (SHA256)** is set, the server key must match this fingerprint; leave it empty and the first check's message shows the fingerprint for you to copy. If the server has several keys (ed25519, ecdsa, rsa), the fingerprint of any of them works. The password also works on servers that only accept keyboard-interactive (PAM) login; accounts that ask for a one-time code cannot be used. If the key changes, the monitor goes down.

**FTP / FTPS** connects to the FTP server and signs in. **Security** can be **None (plain FTP)**, **Explicit TLS (AUTH TLS)** or **Implicit TLS (FTPS)**; implicit TLS usually runs on port 990. With an empty username, anonymous login is tried. If **Path to check** is set, it is checked on the control connection only (MLST, then SIZE, then CWD); no data connection is opened, so passive mode and extra firewall ports are not needed.

Passwords and private keys are kept hidden in the form after saving.

#### SSH host key {#ssh}

**SSH host key** works without logging in: it performs the SSH handshake, reads the host key and closes the connection before authentication. No username or password is needed and no failed login appears in the server log. When **Expected host key (SHA256)** is filled in, the key the server presents must be one of these fingerprints (during a key rotation you can list the old and new one separated by a comma); if a different key arrives the monitor goes down and the message shows the new fingerprint. When left empty, the check message shows the fingerprint and key type; copy it from there to pin it. To see the fingerprint on the server: `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`. If the server has several keys (ed25519, ecdsa, rsa), the fingerprint of any of them works; the monitor stays up as long as one of the listed keys is present on the server. Bekci asks for ed25519 first and, if that does not match, requests the other types over separate connections. Recent OpenSSH versions temporarily refuse an address that opens too many connections without logging in; the message says so, and you can add Bekci's address to `PerSourcePenaltyExemptList` if needed.

When **Advanced settings → Text in version line** is filled in, the server version line (e.g. `SSH-2.0-OpenSSH_9.6p1 Ubuntu-3ubuntu13`) must contain this text; it is case-sensitive. Use it to verify the version after an upgrade, or that an SSH server is still running behind the port.

#### UDP port {#udp}

Sends a single UDP packet to the target. UDP is connectionless, so a port is only confirmed by a reply. If **Payload** is empty an empty packet is sent; many services only answer a request in their own protocol, so enter that request if needed, and turn on **Payload is hex** for binary data (e.g. `0d 0a`). If **Expected text** is set, the reply must contain it.

With **Wait for a reply** on (the default), the monitor goes down if no reply arrives in time. For services that never reply, such as syslog, turn it off: silence then counts as up, and the monitor goes down only on a "port unreachable" or (when the location runs on Linux) a "host unreachable" notice. If a firewall filters ICMP, a closed port also looks up; in this mode read the result as "open or filtered".

#### SIP (OPTIONS) {#sip}

Sends a SIP `OPTIONS` request to a PBX or SIP provider. **Transport** can be UDP, TCP or TLS; if the port is empty, 5060 is used for UDP/TCP and 5061 for TLS. For a self-signed certificate turn on **Skip certificate verification**.

Any SIP response shows the server is up; 5xx and 6xx responses count as down. Most PBXs answer an unauthenticated `OPTIONS` with 401 or 403; since that still shows the server responds, it counts as up by default. With **Accept only 2xx responses** on, those responses count as down too. Over UDP an unanswered request is repeated until the timeout (after 0.5 s, 1 s, 2 s, then every 4 s), so a single lost packet is not an outage. The response code and time are written to the message.

#### RADIUS {#radius}

Sends an `Access-Request` over UDP to a RADIUS server (FreeRADIUS, Windows NPS, ISP AAA); an empty port means 1812. The **Shared secret** is required and must match the client (NAS) entry opened on the server for this location's IP address. The request carries `Message-Authenticator` (RFC 3579) and the response is verified with the secret; with a wrong secret most servers stay silent and the monitor goes down with "no response".

By default **Response that counts as up** is any verified response: an Access-Reject also shows the server is up, so an empty username is sent as `bekci-probe`. To monitor the whole authentication path (for example the LDAP/AD backend), enter a real test account and choose **Access-Accept only**; the password is hidden with PAP and masked in storage. A lost UDP packet is resent every 2 s.

#### LDAP / Active Directory {#ldap}

Connects to an LDAP server (Active Directory domain controller, OpenLDAP, FreeIPA) over TCP and performs an LDAPv3 **simple bind**. An empty port means 389, or 636 when LDAPS is selected; for the AD global catalog enter 3268/3269. **Security**: plain, StartTLS (upgrade to encryption on 389) or LDAPS (TLS from the start). The certificate is verified; if you use an internal CA you can choose "Skip certificate verification". With TLS the certificate expiry is monitored as well.

With an empty **Bind DN** the bind is anonymous (most AD servers accept an anonymous bind but refuse searches). Otherwise a password is required (some servers accept a DN bind without a password and never check the identity) and the DN and password are used; on AD the `user@example.com` form also works. When the bind is rejected the server result code is written to the message, e.g. `invalidCredentials (49)` or on AD `80090308: ... data 532` for an expired password. The password is masked in the record; use StartTLS or LDAPS so it is not sent in clear text, and create a separate unprivileged account for monitoring.

If a **Base DN to look up** is given, that entry is looked up after the bind (the entry itself only, no attributes are read). If it is not returned or the search fails (e.g. `noSuchObject (32)`) the monitor is down; this also proves the directory database really answers.

#### Mail round-trip {#mail-round-trip}

On every check a small test message is sent through the server in the **Sending (SMTP)** section from the **Sender address** to the **Recipient address** (subject `Bekci gidis-donus ...`, with an `Auto-Submitted: auto-generated` header). Bekci then logs in to the mailbox in the **Recipient mailbox (IMAP)** section, searches for the subject (frequently at first, then every 3 s) and deletes the message once found. If the message does not arrive within the monitor's timeout the monitor is down; the response time is the delivery time (e.g. `Message arrived in 4.2 s`). Sending, queueing, spam filtering and delivery are covered by one check.

- SMTP can use STARTTLS (587), TLS (465) or an unauthenticated plain connection (to the recipient's MX on 25); the SMTP password is never sent over an unencrypted connection. Login uses PLAIN, or LOGIN when the server offers only that (Exchange, Microsoft 365).
- The IMAP username and password are required; the IMAP login is tried before a message is sent, so a wrong password does not fill the mailbox. **Folder** defaults to `INBOX`.
- Each run sends a message, so the shortest interval is 5 minutes; set the timeout to 60 s or more. Use a dedicated monitoring mailbox. Old test messages that arrived late are deleted automatically after a day.
- Passwords are stored masked; if a server address, port, security mode or username changes, the passwords must be entered again.

#### Game server {#game-server}

With **Protocol** set to **Minecraft (Java)** the server gets Minecraft's own status query (Server List Ping, TCP, empty port means 25565); with **Steam / Source (A2S)** it gets Valve's `A2S_INFO` query (UDP, empty port means 27015). Steam based servers such as Counter-Strike 2, Rust, ARK, Valheim and Garry's Mod answer A2S; for Steam enter the **query port**, not the game port (the same in most games, separate in games like Rust and ARK). The A2S challenge is supported and a lost UDP packet is resent every 2 s.

The server address may include a port, as in `play.example.com:25570`; the port in the address wins. For Minecraft on port 25565 the `_minecraft._tcp` SRV record of the domain is looked up first and, like the game client, Bekci connects to the server in that record.

If the server replies, the monitor is up; the message shows the server name, the map (the version for Minecraft) and the player count (e.g. `My server (de_dust2): 7/24 players`). When **Minimum players** in the advanced settings is set, the monitor also goes down when the player count drops below it; this catches a server that is running but nobody can join (for example an auth server problem). Minecraft Bedrock and split A2S responses are not supported.

#### RabbitMQ {#rabbitmq}

Uses the HTTP API of the RabbitMQ management plugin; no AMQP connection is opened. **Management URL** is the plugin address (e.g. `http://mq.example.com:15672`, HTTPS works too). Each check first looks at the cluster's memory and disk alarms; if any alarm is active, the monitor goes down. The version and total message count are then written to the message.

If **Queue** is set, that queue is checked as well (**Virtual host (vhost)** defaults to `/`): the monitor goes down if the queue is missing or not running, if **Max messages** is exceeded, or if the consumer count drops below **Min consumers**. 0 disables either limit.

Do not use an administrator account; a read-only user is enough:

```bash
rabbitmqctl add_user bekci 'a-strong-password'
rabbitmqctl set_user_tags bekci monitoring
rabbitmqctl set_permissions -p / bekci '' '' ''
```

The `monitoring` tag opens the alarm and overview endpoints; empty permissions prevent publishing to or consuming from queues. A wrong username or password is reported separately in the message.

#### Elasticsearch / OpenSearch {#elasticsearch}

Reads the cluster `/_cluster/health` endpoint; works with Elasticsearch 7/8/9 and OpenSearch. **Cluster address** is the HTTP address of any node (e.g. `https://es.example.com:9200`; Elasticsearch 8 uses HTTPS with a self-signed certificate by default, so disable certificate verification under Advanced if needed). The message shows the cluster name, status, node count and unassigned shard count.

A **red** status (a primary shard is missing, data cannot be read) marks the monitor down. **Yellow** (replica shards not allocated) is also a problem by default; on single-node clusters replicas are never allocated, so **Accept yellow status** can be selected. If **Max unassigned shards** and **Minimum nodes** under Advanced are set, they are checked too (0 disables).

Authenticate with username + password or an encoded **API key** (not both). A role that can only read cluster health is enough:

```bash
curl -u elastic -X POST "https://es.example.com:9200/_security/api_key" \
  -H 'Content-Type: application/json' \
  -d '{"name":"bekci","role_descriptors":{"bekci":{"cluster":["monitor"]}}}'
```

Put the `encoded` value from the response into the **API key** field. On OpenSearch with the security plugin, a user with `cluster_monitor` is enough. Wrong credentials or a missing privilege are reported separately in the message.

#### Memcached {#memcached}

Connects to the server over TCP (default port 11211) and sends the plain text `stats` command; no answer or a response that does not match the memcached protocol marks the monitor down. The message shows the version, open connections and the hit ratio. Advanced settings have three optional thresholds (0 disables):

- **Minimum hit ratio (%)**: `get_hits / (get_hits + get_misses)` between two checks; with fewer than 100 requests the value since start is used, and below 100 requests in total it is not checked.
- **Max evictions per minute**: growth of items evicted because memory is full (`evictions`); not evaluated on the first check or on the first check after memcached restarts.
- **Max connection usage (%)**: `curr_connections / max_connections`.

Authentication (SASL, binary protocol) is not supported; keep memcached listening on an internal network only and reach it from Bekci or an agent on that network.

#### ZooKeeper {#zookeeper}

Connects to the server over TCP (default port 2181) and sends the four letter `mntr` command; when it is not allowed it falls back to `srvr` (since ZooKeeper 3.5 `4lw.commands.whitelist` contains only `srvr` by default). No answer, a response that does not match the protocol or "not currently serving requests" (no quorum in the ensemble) makes the monitor down. The message shows the version, role and outstanding requests, plus the follower count on the leader. Advanced settings (0 or empty means not checked):

- **Expected role**: `leader`, `follower` or `standalone`; down when the role differs (follower also accepts observer). Do not expect leadership to stay on one node; for an ensemble, a monitor per node with an empty role is more robust.
- **Max outstanding requests**: `zk_outstanding_requests` (`Outstanding` in srvr).
- **Min followers (on leader)**: `zk_synced_followers` when the server is the leader; if `mntr` is not allowed this threshold reports down. To allow it, add `4lw.commands.whitelist=srvr,mntr,ruok` to `zoo.cfg`.

#### ClamAV {#clamav}

Connects to the clamd TCP socket (default port 3310, `TCPSocket` in `clamd.conf`) and sends the `VERSION` command; the monitor is down when there is no answer or it does not match the protocol. The message shows the engine version and the signature database version. clamd has no authentication; expose the port only on an internal network (`TCPAddr`):

- **Signature age limit (hours)**: down when the signature database date is older than this many hours, meaning freshclam is not updating (default 48). clamd writes the date in the server's local time without a time zone, so it may be off by a few hours. 0 is not checked. With `EnableVersionCommand no` (clamd 1.5 and later) the age cannot be read: when a limit is set the monitor is down and the message says so; when it is 0 the service is checked with `PING`.
- **EICAR test scan**: the harmless EICAR test string is scanned with `INSTREAM` on every check; down when `FOUND` is not returned. Besides the service answering, this proves that signatures are loaded and scanning works. No file is written to disk.

#### OpenVPN {#openvpn}

Connects to the OpenVPN management interface over TCP (default port 7505; the server config needs a line such as `management 127.0.0.1 7505 /etc/openvpn/mgmt.pass`) and sends the `state` and `status 3` commands. The monitor is down when the tunnel is not `CONNECTED` (`RECONNECTING`, `WAIT`, `AUTH` on a client). The management interface accepts one connection at a time; Bekci leaves with `quit` right after the commands. If another tool keeps the interface open there is no answer and the message says so. Unix sockets are not supported. The password is sent unencrypted; expose the interface only on an internal network:

- **Password**: the first line of the password file in the `management` directive; leave empty when there is none. When the interface asks for a password and it is empty, or the password is wrong, the message says so.
- **Minimum / maximum connected clients**: in server mode the `CLIENT_LIST` lines are counted; the monitor is down when the count is outside the limits (0 is off).
- **Clients that must be connected**: comma separated Common Names (e.g. branch routers); the message names the one that is not connected.
- On an OpenVPN in client mode (no `CLIENT_LIST` in `status 3`) only the tunnel state is checked and the message shows the remote server address; client limits mark the monitor down.

#### Healthchecks.io {#healthchecks}

Each check reads `GET /api/v3/checks/` from the Healthchecks.io server and sends the **API key** in the `X-Api-Key` header (Project Settings > API Access; a read-only key is enough). The address is `https://healthchecks.io` for the cloud and the server address for a self-hosted setup. When the number of checks with status `down` exceeds **Maximum down checks** (default 0) the monitor counts as down; the names of the first five are noted in the message.

- **Checks**: optional, comma separated names or slugs (case insensitive); a trailing `*` means prefix, e.g. `backup-*`.
- **Tags**: optional, space separated; only checks carrying all of these tags are counted. The monitor also counts as down when no check matches the filter.
- Paused checks are not counted. Checks in their grace period are noted in the message; with **Count grace period as down** on they count as down.
- A wrong key (HTTP 401) is reported in the message; redirects are not followed.

#### Coder {#coder}

Each check reads `GET /api/v2/debug/health` from the Coder server (with `force=true`, because Coder caches the report for 10 minutes), sending the **Session token** in the `Coder-Session-Token` header; the health report is only available to the Owner role (token: `coder tokens create`). When one of the `access_url`, `database`, `pubsub`, `derp`, `websocket`, `workspace_proxy` and `provisioner_daemons` sections is at `error` severity or unhealthy, the monitor counts as down; the message names the section and its first error. `warning` sections are noted in the message, and count as down when **Count warnings as down** is on.

- **Ignored sections**: optional, comma separated section names (e.g. `workspace_proxy` if you do not use workspace proxies). Sections dismissed in the dashboard are not counted.
- A wrong token (HTTP 401) or a non-Owner user (HTTP 403) is reported in the message; redirects are not followed.

#### NetBird {#netbird}

Each check reads `GET /api/peers` from the NetBird management API and sends the **Access token** (personal access token, PAT) in the `Authorization: Token` header; the address is `https://api.netbird.io` for the cloud and the management server address for a self-hosted setup (a page address copied from the dashboard also works). When the number of peers with `connected` false exceeds **Maximum offline peers** (default 0) the monitor counts as down; the names of the first five offline peers are noted in the message.

- **Peers**: optional, comma separated peer names (case insensitive); a trailing `*` means prefix, e.g. `server-*`. Both the name and the hostname match.
- **Group**: optional; only peers in this NetBird group are counted. The monitor also counts as down when no peer matches the filter.
- Create a **service user** for the token; the `User` role is enough to see every peer. The personal token of a regular user sees only that user's peers, or none when the dashboard is restricted, and NetBird does not report this as an error: in the first case the hidden peers are not counted, in the second the monitor counts as down and the message says why.
- A peer that shuts down or disconnects shows as offline in NetBird within seconds. A machine that freezes or suddenly loses its network can stay connected in NetBird for minutes; also watch such a server with ping or the server agent.
- A wrong token (HTTP 401) is reported in the message; redirects are not followed.

#### dnsdist {#dnsdist}

Each check reads `GET /api/v1/servers/localhost` from the dnsdist web server (`setWebserverConfig`, e.g. 8083), sending the **API key** in the `X-API-Key` header. When the number of backend servers in state `down` (health check `DOWN` or manually `down`) exceeds **Max down servers** (default 0) the monitor is down and the message lists the first server names.

- **Pool**: when entered, only servers in that pool are counted; no servers in the pool (or in dnsdist at all when the pool is empty) also counts as down.
- A wrong key (HTTP 401) is reported in the message. Redirects are not followed; expose the web server only on the internal network (`acl`).

#### Rspamd {#rspamd}

Reads `/stat` from the Rspamd controller (`worker-controller`, default port 11334); the monitor is down when there is no answer or it does not look like Rspamd. The message shows the version, the number of scanned messages and the rejected percentage. The **password** is the `password` value from `local.d/worker-controller.inc` (the read-only password is enough, `enable_password` is not needed) and is sent in the `Password` header; it can be left empty when the panel address is in `secure_ip`. When access without a password is refused (HTTP 401/403) the message says so.

- **Reject rate limit** (50% in the form, 0 off): down when the `reject` action percentage of messages scanned between two checks exceeds this; catches a false positive wave or a broken rule. Rspamd keeps its totals across restarts, so on the first check (also after a panel restart) the rate is only shown, not compared with the limit. When the counters were reset, the messages since the reset are evaluated.
- **Minimum scanned messages** (20 in the form): the rate is not evaluated when fewer messages were scanned, so a single rejected message on a low traffic server does not open an incident.

#### Gearman {#gearman}

Connects to gearmand over TCP with the admin protocol (default port 4730) and sends the `version` and `status` commands; when there is no answer or it does not match the protocol the monitor is down. The message shows the version, function count, queued and running jobs and workers. Queued jobs are the total jobs in the `status` output minus running jobs. The admin protocol has no authentication; expose the port only to the internal network (0 disables a check):

- **Functions**: comma-separated function names; limits apply per function. A function the server does not know is down (a function exists only after a worker registers or a job arrives). Empty: all functions.
- **Minimum workers** (1 in the form): down when a function has fewer connected workers than this. Without function names only a function left with no workers and queued jobs is caught.
- **Queued job limit**: down when queued jobs reach this number; without function names it applies to the total of all functions.

#### Beanstalkd {#beanstalkd}

Connects to the server over TCP (default port 11300) and sends the `stats` command; the monitor is down when there is no answer or it does not match the protocol. A server in draining mode (`SIGUSR1`) does not accept new jobs and counts as down. The message shows the version and the ready, reserved and buried job counts. Beanstalkd has no authentication; expose the port only on an internal network (0 is not checked):

- **Tubes**: comma separated tube names; `stats-tube` is read for each tube and the limits apply per tube. A tube that does not exist on the server marks the monitor down (a tube exists only once a job is put or a worker watches it). When empty the server totals are used.
- **Ready job limit**: down when `current-jobs-ready` reaches this number, meaning workers cannot keep up with the queue.
- **Buried job limit**: down when `current-jobs-buried` reaches this number; it catches failed jobs set aside by a worker with `bury`. With 1 even a single buried job alerts.

#### HashiCorp Vault / OpenBao {#vault}

Reads the unauthenticated health endpoint of the node (`/v1/sys/health`); no token is needed. **Vault address** is only the scheme, host and port (e.g. `https://vault.example.com:8200`). Vault also reports its state with the HTTP code (429 standby, 503 sealed, 501 not initialized); Bekci decides from the response body:

- An uninitialized or sealed server is always down. The message shows the version and role.
- Standby, performance standby and DR secondary nodes are up by default.
- With **Must be the active node** on, the monitor is down when the answering node is not active. Turn it on for a load balancer address; leave it off when monitoring individual nodes.

#### etcd {#etcd}

Reads `/health`: when `health` is not `true` (no leader, an alarm such as NOSPACE) the monitor is down and the message shows the reason reported by etcd. **etcd address** is only the scheme, host and port (e.g. `https://etcd1.example.com:2379`); add a separate monitor for each member.

- **Also check metrics**: `/metrics` is read too; the monitor is down when `etcd_server_has_leader` is 0.
- **Leader change limit**: down when `etcd_server_leader_changes_seen_total` grows by more than this between two checks (0: not checked). The counter resets when the member restarts; that drop is not counted as an outage.
- **Database usage limit (%)**: down when `etcd_mvcc_db_total_size_in_bytes` exceeds this percentage of `etcd_server_quota_backend_bytes` (0: not checked). etcd stops accepting writes when the quota is full; this limit warns early so you can compact and defragment.
- **Client certificate**: for clusters with `--client-cert-auth`, enter the client certificate, private key and, if needed, the root certificate (CA) in the advanced settings. The private key is stored as a secret.

#### NATS {#nats}

Reads `/healthz` on the server monitoring port: when the answer is not `ok` (JetStream has no contact with the meta leader, the server is shutting down) the monitor is down and the message shows the reason reported by NATS. Older servers without `/healthz` (before 2.7) are checked through `/varz` only. **Monitoring address** is only the scheme, host and port (e.g. `http://nats.example.com:8222`); enter the monitoring port enabled with `nats-server -m 8222` or `http_port` in the configuration, not the client port 4222. Add a separate monitor for each server in a cluster.

- **Connection usage limit (%)**: down when `connections` in `/varz` reaches this percentage of `max_connections` (0: not checked).
- **Alert on new slow consumers**: down when the `slow_consumers` counter grows between two checks; a slow consumer means the server is dropping messages it cannot deliver. The first check only records the counter; the counter resets when the server restarts and that drop is not counted as an outage.

#### InfluxDB {#influxdb}

Each check reads `GET /health` from the InfluxDB HTTP address (v1.8+, v2, v3). When the `status` in the JSON reply is not `pass` the monitor counts as down and the InfluxDB message is written; the plain `OK` reply of v3 is accepted too. When `/health` does not exist (old v1) `GET /ping` is tried: a 204 reply with the `X-Influxdb-Version` header is expected. The version is added to the message.

- **Token**: optional, sent in the `Authorization: Token <token>` header. Needed on v3 because `/health` requires authentication. On v2, when a token is given `GET /api/v2/tasks` is read: when the number of active tasks whose last run (`lastRunStatus`) is `failed` exceeds **Maximum failed tasks** (default 0) the monitor counts as down and the first 5 names are written to the message. On versions without the tasks endpoint (v1, v3) this step is skipped. A read-only token is enough.
- **Organization**: optional v2 organization name; tasks are read from this organization only.
- **Tasks**: optional, comma separated task names; a trailing `*` means prefix. Counts as down when no active task matches the filter.
- Read only. Redirects are not followed; the token never appears in the message.

#### Kapacitor {#kapacitor}

Each check reads `GET /kapacitor/v1/ping` from the Kapacitor HTTP address (usually 9092): a 204 reply with the `X-Kapacitor-Version` header is expected and the version is added to the message. Then `GET /kapacitor/v1/tasks` is read: when the number of enabled (`status` `enabled`) tasks that are not executing (`executing` `false`) or have a non-empty `error` exceeds **Maximum tasks not running** (default 0) the monitor counts as down and the first 5 task IDs are written to the message. Tasks you disabled yourself are not counted, but a disabled task with a non-empty `error` counts as not running, because Kapacitor disables a task it could not start. Delete such a task when you no longer need it, or leave it out of the **Tasks** filter. When the InfluxDB query of a running task fails, Kapacitor does not report it in the task state; add a separate monitor for InfluxDB.

- **Username / Password**: optional; enter them when `[http] auth-enabled` is on in Kapacitor, sent as basic auth. The open source version only checks that credentials are present; it does not reject a wrong password.
- **Tasks**: optional, comma separated task IDs; a trailing `*` means prefix. Counts as down when no enabled task matches the filter.
- Read only. Redirects are not followed; the password never appears in the message.

#### ClickHouse {#clickhouse}

Reads the `/ping` endpoint on the HTTP interface; if it does not return `Ok.` the monitor is down. This step needs no credentials. The **HTTP address** is only scheme, host and port (e.g. `http://ch.example.com:8123`, usually 8443 with TLS); it is not the native client port 9000. Add a separate monitor for each server in a cluster.

- **Check replicas**: reads `system.replicas` in a single query (user name and password are sent as `X-ClickHouse-User` / `X-ClickHouse-Key` headers; the password is stored as a secret). A read-only replica or one whose ClickHouse Keeper / ZooKeeper session expired makes it down, and the message names the first affected table. A server with no replicated tables also counts as down. The user needs `GRANT SELECT ON system.replicas TO <user>`; without it the message says so.
- **Replica delay limit (s)**: down when the most lagging replica's `absolute_delay` exceeds this (0: not checked; setting it turns the replica check on).

#### PowerDNS {#powerdns}

Reads `/api/v1/servers/<server>/statistics` from the PowerDNS API (`X-API-Key` header); Authoritative (`udp-queries`, `servfail-packets`, `latency`) and Recursor (`questions`, `servfail-answers`, `qa-latency`) are detected automatically. **PowerDNS API address** is the address served by `webserver` (e.g. `http://ns1.example.com:8081`); the config needs `api=yes`, `api-key` and a `webserver-allow-from` that allows the panel address.

- **SERVFAIL rate limit (%)**: if the SERVFAIL share of queries between two checks exceeds this the monitor is down; on the first check and after a server restart totals since start are used (0: off).
- **Average answer limit (ms)**: if PowerDNS's own average answer time exceeds this the monitor is down (0: off).
- **Server ID**: `localhost` when empty; the API key is stored as a secret. When the Recursor has no web server password (`webservice.password`), its statistics endpoint answers without a key, so a wrong key goes unnoticed.

#### BIND {#bind}

Reads `/json/v1/server` from the BIND statistics channel. The query count is `Requestv4` + `Requestv6`, SERVFAIL is the `QrySERVFAIL` counter. **SERVFAIL rate limit** (5% in the form, 0 off): if the SERVFAIL share of queries between two checks exceeds it the monitor is down; the first check and a restarted server use totals since start. Open the statistics channel in `named.conf` and allow the panel address:

```
statistics-channels { inet 0.0.0.0 port 8053 allow { 10.0.0.5; }; };
```

JSON output needs BIND built with json-c (distribution packages usually are); otherwise the endpoint returns HTTP 404. The channel has no authentication, only the `allow` list: do not expose it to the internet.

#### Unbound {#unbound}

Connects to the Unbound remote-control port (default 8953) without TLS and reads the counters with `UBCT1 stats_noreset` without resetting them (same as `unbound-control stats_noreset`; tools such as Munin keep working). Remote-control with certificates (`control-use-cert: yes`) is not supported; when there is no response the message says so. Example `unbound.conf` (expose it only on an internal network):

```
server:
    extended-statistics: yes
remote-control:
    control-enable: yes
    control-interface: 10.0.0.53
    control-use-cert: no
```

- **SERVFAIL rate limit** (5% in the form, 0 is off): `num.answer.rcode.SERVFAIL` / `total.num.queries`; the difference between two checks is used, the total since startup on the first check and after a restart (`time.up` goes back). The counter needs `extended-statistics: yes`; without it the message says so.
- **Alert on dropped queries** (on in the form): down when `total.requestlist.exceeded` grows between two checks (the request list was full, `num-queries-per-thread` is too low).
- **Average recursion time limit** (advanced, 0 is off): `total.recursion.time.avg` is the average since startup.

#### Apache Solr {#solr}

Reads `/solr/admin/cores?action=STATUS` from the Solr admin endpoint. When `initFailures` lists a core (one that failed to load, e.g. a corrupt index or missing configuration) the monitor is down; the message shows the first five core names. **Solr address** is the address of a node (e.g. `http://solr.example.com:8983`); `/solr` is added when there is no path, a dashboard address copied from the browser (`/solr/#/`) also works, enter the root if it is served under another root behind a proxy. In SolrCloud each node shows its own cores: add a monitor per node.

- **Cores**: comma separated core names; when given only these are counted and a core that is not loaded is down. Empty: all cores; with no cores at all the monitor is down.
- **Ping cores**: sends `/admin/ping` to every core; the monitor is down unless the answer is `status: OK`.
- **Username / password**: required when the (Basic) authentication plugin is enabled; the password is stored as a secret.

#### Apache Airflow {#airflow}

Reads the health endpoint that needs no authentication: first Airflow 3 `/api/v2/monitor/health`, then Airflow 2 `/health` when that returns 404. The **Airflow address** is the root address of the webserver (the api-server in Airflow 3); include the path when it runs under a sub path.

- Components are `metadatabase`, `scheduler`, `triggerer`, `dag_processor`; the monitor is down when any of them is not `healthy`. A component with an empty status (not deployed) is skipped.
- **Components**: comma separated names; only these are checked, and a named component that is not deployed is down.
- **Heartbeat limit (s)**: the monitor is down when the last heartbeat is older than this; with 0 Airflow's own decision applies (`scheduler_health_check_threshold`, 30 s by default).

A UI address copied from the browser (such as `/dags/<name>/runs` or `/home`) is cut back to the root.

#### Apache Tomcat {#tomcat}

Reads the Manager application's `/manager/status?XML=true` endpoint; create a user in `tomcat-users.xml` with only the `manager-status` role (`manager-gui` is not needed). By default the Manager only allows local addresses: for remote checks add the IP of the checking server or probe to the `RemoteAddrValve` allow list in `webapps/manager/META-INF/context.xml`, otherwise HTTP 403 is returned.

- **Busy thread limit**: when `currentThreadsBusy / maxThreads` of a connector exceeds this percentage (default 90%) the monitor is down; the connector name and counts are shown in the message. A connector using a shared Executor reports `maxThreads` -1 and no ratio is calculated.
- **JVM heap limit**: used / max heap; 0 turns it off.
- **Connectors**: comma separated names (e.g. `http-nio-8080`); when empty all are checked, a listed connector that is not found makes the monitor down.

#### Sonatype Nexus {#nexus}

When **Username** is empty the unauthenticated `/service/rest/v1/status` endpoint is read: 200 means ready, 503 unavailable. When a username is given `/service/rest/v1/status/check` is read; create a role with the `nx-metrics-all` privilege and a user for it (admin is not needed), otherwise HTTP 403 is returned.

- The monitor is down when any system check (Blob Stores Ready, Read-Only Detector, File Descriptors, Available CPUs, Default Admin Credentials ...) is not `healthy`; the check name and the Nexus message are shown.
- **Ignored checks**: comma separated names; put checks that often warn on small installs, such as `Available CPUs`, here. A new install also reports `Baseline Telemetry` (telemetry acknowledgement) and `Default Secret Encryption Key` (default encryption key) as unhealthy; fix or ignore them.
- **Writability**: the monitor is down when `/service/rest/v1/status/writable` returns 503 (read-only mode, during a backup or when the disk is full).

#### GitLab {#gitlab}

Reads the unauthenticated `/-/readiness?all=1` endpoint. GitLab only opens these endpoints to IPs in the monitoring whitelist (`gitlab_rails['monitoring_whitelist']`, by default only 127.0.0.0/8); the IP of the checking server or probe must be in the list, otherwise HTTP 404 is returned. Add the path if GitLab is installed under a sub path (e.g. `/gitlab`); a page address copied from the browser (`/users/sign_in`, `/admin`) also works.

- **Check**: *Ready* asks for all sub-checks (database, Redis, Gitaly, queues); the monitor is down when any sub-check is not `ok`, and its name and Gitaly shard are shown in the message. A stopped Sidekiq is not visible on this endpoint: monitor background jobs separately. *Alive* only checks with `/-/liveness` that Puma responds.
- **Ignored checks**: comma separated sub-check names (e.g. `queues`, `gitaly`); their status is ignored.

#### Keycloak {#keycloak}

Reads the health endpoints that need no authentication; Keycloak needs `KC_HEALTH_ENABLED=true`; the database connection check is added to the readiness endpoint only with `KC_METRICS_ENABLED=true` (without it Keycloak looks healthy even when the database is down, and the message says so). The **Management address** is the management port from Keycloak 25 on (default 9000), the main address before that; add the path prefix (e.g. `/auth`) if there is one.

- **Check**: *Ready* asks `/health/ready` (includes the database connection pool); the monitor is down when the status is `DOWN` or HTTP 503, and the names of the `DOWN` checks are shown in the message. *Live* asks `/health/live`, *Started* asks `/health/started`. HTTP 404 means the health endpoints are off or the wrong port is used.

#### MinIO {#minio}

Reads the health endpoints that need no authentication. The **MinIO address** is the S3 API address (default port 9000); any node or the load balancer address of a cluster reports the state of the whole cluster.

- **Check**: *Write quorum* asks `/minio/health/cluster` and the monitor is down when there is no write quorum (HTTP 503); *Read quorum* asks `/minio/health/cluster/read`; *Process is alive only* asks `/minio/health/live`. The `X-Minio-Write-Quorum` value of the response is shown in the message.
- **Maintenance check**: when on, `?maintenance=true` is asked; the monitor is down when taking this node down would lose write quorum (HTTP 412). The address must point to a single node.

#### Jitsi Videobridge {#jitsi}

Reads the `/about/health` and `/colibri/stats` endpoints on the bridge private HTTP address. The **Jitsi Videobridge address** is the JVB private HTTP address (default 8080; port 8080 of the `jvb` container in a Docker setup); it is not the Jitsi Meet web address and should not be public. Down when the health check does not return 200. The stats endpoint needs the colibri REST API (`COLIBRI_REST_ENABLED=true` or `videobridge.apis.rest.enabled`); when it is off only the health result is reported, noted in the message. When the bridge loses its XMPP (Prosody) connection (`muc_clients_connected` < `muc_clients_configured`) or cannot join its XMPP room (`mucs_joined` < `mucs_configured`, e.g. a wrong `XMPP_INTERNAL_MUC_DOMAIN` or `JVB_BREWERY_MUC`) Jicofo cannot see the bridge and no new conferences arrive: this is always down. The endpoints have no authentication; when a proxy in front asks for Basic authentication, enter a username and password.

- **Maximum stress level**: down when `stress_level` exceeds this (0.8 in the form; 1 is a full bridge). In current JVB versions this value is the total CPU usage of the machine divided by 0.9, not the conference load: it also rises on an idle bridge because of other work, so choose the limit for the machine. 0: off.
- **Treat drain mode as down**: down when the bridge is in drain or shutdown mode; when off it only appears in the message.

#### SeaweedFS {#seaweedfs}

Reads the `/cluster/status` and `/dir/status` endpoints of the master. The **SeaweedFS master address** is the master HTTP address (`-port`, default 9333); it is not a volume server (8080) or filer (8888). In an HA cluster any master can be used: a follower reports the leader. Down when no leader is elected or no volume server is connected to the master. The read endpoints have no authentication; enter a username and password when a proxy in front of it asks for Basic authentication.

- **Minimum free volume slots**: down when the free volume slots in the cluster (`Free`, the sum of the volume servers' `-max` minus the used ones) drop below this (1 in the form). Once slots run out no new volumes can be created and writes to a new collection stop with `No writable volumes and no free volumes left`. 0: off.
- **Minimum volume servers**: down when the connected volume server count drops below this. 0: only checks that there is at least one.

#### Apache APISIX {#apisix}

Reads the `GET /v1/healthcheck` endpoint of the control API. The **APISIX control API address** is the address enabled with `apisix.enable_control` in `config.yaml` (default `127.0.0.1:9090`, no authentication); not the admin API (9180). Only upstreams with active health checks (`checks.active`) appear in the list.

- **Maximum unhealthy nodes**: down when the total of `unhealthy` or `mostly_unhealthy` nodes exceeds this (default 0: a single unhealthy node is enough). The message shows the first five unhealthy nodes.
- **Upstream filter**: comma separated upstream ids (`1`) or full names (`/apisix/upstreams/1`, `/apisix/routes/7`). A listed name without a record is down. Empty: all.
- With no health check records and an empty filter the monitor is up (noted in the message).

#### TeamCity {#teamcity}

`GET /app/rest/server` is read on every check: with `Authorization: Bearer` if an access token is entered (Profile > Access Tokens), otherwise with guest access (`/guestAuth`); the monitor is down while the server is starting or in maintenance (HTTP 503). The **TeamCity server address** is the server root address (default port 8111); a pasted page address is reduced to the root. If guest access is disabled, the message asks for a token.

- **Check agents**: counts authorized, enabled agents that are not connected (`/app/rest/agents`, `authorized:true,enabled:true,connected:false`); disabled agents are ignored. The first 5 agent names are in the message.
- **Maximum disconnected agents**: down when more agents than this are disconnected. 0: all must be connected.
- **Minimum connected agents**: down when connected agents drop below this. 0: off.
- **Maximum queued builds**: down when queued builds (`/app/rest/buildQueue`) exceed this. 0: off.
- The token owner (or the guest user) must be able to view agents and the queue; otherwise the monitor is down with HTTP 403.

#### Bitbucket Pipelines result {#bitbucket-pipeline}

The last 50 pipeline runs of the repository are read from the Bitbucket Cloud API (`GET /2.0/repositories/<workspace>/<repository>/pipelines`, newest first). If the last finished run is `FAILED` or `ERROR`, the monitor is down; the message gives the repository, the run number and how long ago it finished. Running, pending and expired (`EXPIRED`) runs are not waited for; pull request runs are not counted.

- **Repository**: `workspace/repository` (e.g. `team/web`); if you paste the repository or pipeline address from Bitbucket, the name is extracted.
- **Branch**: empty = all branches; otherwise only runs of that branch.
- **Atlassian email + API token**: a personal API token (Atlassian account > Security > API tokens, scope `read:pipeline:bitbucket`) is sent with the email as Basic credentials. Leave the email empty for a repository or workspace access token (Bearer). Both can be left empty for a public repository.
- **Maximum age (hours)**: down if the last finished run is older than this (26 for a nightly schedule). 0 = off.
- **Count stopped runs as failure**: when off, stopped (`STOPPED`) runs are skipped and the result before them is used.
- Pipelines exists only on Bitbucket Cloud (for Bitbucket Data Center use the Jenkins job result monitor). Read-only; the token is never written to the message.

#### Argo Workflows last run {#argo-workflows}

Workflows in the namespace are read from the Argo Server API (`GET /api/v1/workflows/<namespace>`, only the needed fields). Finished (`Succeeded`, `Failed`, `Error`) workflows are sorted by finish time; when the newest one is `Failed` or `Error` the monitor counts as down and the message gives the workflow name, the Argo error message and how long ago it finished. Running (`Pending`, `Running`) workflows are not waited for.

- **Argo Workflows address**: root address of the Argo Server (e.g. `https://argo.example.com`; include the sub-path if served under `--base-href` behind a reverse proxy; the proxy must strip the prefix, since Argo always serves the API at the root). Page paths pasted from the browser such as `/workflows/...` are dropped.
- **Namespace**: the Kubernetes namespace the workflows run in.
- **WorkflowTemplate** / **CronWorkflow**: only runs created from this template or scheduled workflow are considered (labels `workflows.argoproj.io/workflow-template` and `workflows.argoproj.io/cron-workflow`). When both are empty, all workflows in the namespace.
- **Label selector**: an extra Kubernetes label selector (e.g. `team=data,env!=test`); all filters must match together.
- **Access token**: output of `argo auth token` or a service account token with `list` permission on `workflows`; a leading `Bearer ` is dropped. Can be left empty when the server runs with `--auth-mode=server`.
- **Maximum age (hours)**: the monitor counts as down when the last finished workflow is older than this (26 for a nightly CronWorkflow). 0 disables it.
- Argo deletes finished workflows from the cluster per the TTL setting (`ttlStrategy`). With the workflow archive enabled, deleted ones are read from the archive and still count. With the archive off a deleted workflow is not visible: once all are deleted the monitor counts as down with "no finished workflows", so keep the TTL longer than the time between two runs.
- Argo marks a workflow stopped or terminated by hand (`argo stop`, `argo terminate`) as `Failed`; it counts as down.
- Read only; the token is never written to the message.

#### Concourse job result {#concourse-job}

The latest builds of the job are read from the Concourse API (`GET /api/v1/teams/<team>/pipelines/<pipeline>/jobs/<job>/builds`, newest first). If the first finished build is `failed` or `errored`, the monitor is down; the message gives the job, the build number and how long ago it finished. Running builds are not waited for. With the job name left empty, the last finished build of every job in the pipeline is checked; failing jobs (first 5) are listed in the message.

- **Concourse address**: root address of the server (e.g. `https://ci.example.com`); a `/teams/...` path pasted from the browser is dropped.
- **Team** (`main` if empty), **Pipeline**, optional **Job**.
- **Username + password** (local user; a token is fetched from `/sky/issuer/token` with the password grant), or only a **token** (Bearer; from `~/.flyrc` after `fly login`, it expires). Team membership is enough; both can be left empty if the pipeline is public.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly schedule). 0 = off.
- **Count aborted builds as failure**: when off, `aborted` builds are skipped and the result before them is used.
- Read-only; the password and token are never written to the message.

#### Spinnaker pipeline execution {#spinnaker-pipeline}

The finished executions of the application are read from the Spinnaker Gate API (`GET /applications/<application>/pipelines?limit=20&statuses=...`; running executions are not requested). With a pipeline name only its newest execution is checked, otherwise the newest execution of every pipeline in the application. `TERMINAL` (or `FAILED_CONTINUE`) means down; the message gives the pipeline, the failed stage, the first line of its error if any and how long ago it finished. If several pipelines failed, the first five names are listed.

- **Gate address**: address of the Spinnaker API gateway (e.g. `https://spinnaker.example.com/gate` or `http://gate:8084`). From a Deck address pasted with `#/applications/<application>` the application name is taken; if Gate is on a separate address, enter that.
- **Application**: Spinnaker application name. **Pipeline**: optional, the name exactly as it appears.
- **Username + password** (Gate basic authentication) or only an **access token** (Bearer). READ permission on the application is enough; leave both empty if Gate has no authentication. A redirect to a login page is reported as missing credentials.
- **Maximum age (hours)**: down if the newest finished execution is older than this. 0 = off.
- **Count canceled executions as failure**: when off, `CANCELED` and `STOPPED` executions are skipped and the result before them is used.
- Read-only; the password and token are never written to the message.

#### Harness pipeline execution {#harness-pipeline}

The last 20 executions of the project are read from the Harness API (`POST /pipeline/api/pipelines/execution/summary`, with the account, organization, project and optional pipeline ID). With a pipeline ID only its newest finished execution is checked, otherwise the newest finished execution of every pipeline in the project. `Failed`, `Errored`, `Expired` and `ApprovalRejected` mean down; the message gives the pipeline, the run number, the status, the first line of the error message and how long ago it finished. `Success` and `IgnoreFailed` count as success; running executions and those waiting for approval are skipped. If several pipelines failed, the first five names are listed.

- **Harness address**: if empty, `https://app.harness.io`. For a self-managed installation the address of the API gateway, e.g. `https://harness.example.com/gateway`. From an address pasted from the browser (`.../ng/account/<account>/.../orgs/<org>/projects/<project>/pipelines/<pipeline>/...`) the IDs are taken; for a self-managed installation `/gateway` is added automatically.
- **Account, organization, project ID**: identifiers, not display names. **Pipeline ID**: optional.
- **Branch**: optional; only CI executions on this branch are counted.
- **API key**: personal access token (`pat.`) or service account token (`sat.`), sent in the `x-api-key` header. View permission on pipelines in the project is enough.
- **Maximum age (hours)**: down if the newest finished execution is older than this. 0 = off.
- **Count aborted executions as failure**: when off, `Aborted` and `AbortedByFreeze` executions are skipped and the result before them is used.
- Read-only; the API key is never written to the message.

#### Vercel deployment result {#vercel-deployment}

The last 20 deployments of the project are read from the Vercel API (`GET /v6/deployments`). By default only production deployments count; if the newest finished deployment is `ERROR` the monitor is down and the message shows the first line of the deployment's commit message. Queued and building deployments are not waited for; the result before them is used.

- **Project**: project name or ID (`prj_...`). The team and project are taken from a pasted `https://vercel.com/<team>/<project>` address.
- **Team**: if the project belongs to a team, the team slug from the address or its ID (`team_...`); empty for a personal account.
- **Branch**: optional; only deployments built from a commit on this branch count (GitHub, GitLab, Bitbucket integration).
- **Access token**: a token created under Account settings > Tokens whose scope is the project's team.
- **Count preview deployments too**: when on, preview deployments are evaluated as well.
- **Maximum age (hours)**: the monitor is down if the newest finished deployment is older than this. 0 disables.
- **Treat canceled deployments as failures**: when off, `CANCELED` deployments are skipped.
- Read-only; the token is never written to the message. Keep the interval at a few minutes or more because of the Vercel API rate limit (HTTP 429).

#### Netlify deploy result {#netlify-deploy}

The last 20 deploys of the site are read from the Netlify API (`GET /api/v1/sites/{site}/deploys`). By default only production deploys count; if the newest finished deploy has state `error` the monitor is down and the message shows the Netlify error message and the first line of the commit title. Queued and building deploys are not waited for; the result before them is used.

- **Site**: site ID (Site configuration > Site ID), domain name (`name.netlify.app` or a custom domain), bare site name (becomes `name.netlify.app`) or a pasted `https://app.netlify.com/sites/<name>` address.
- **Branch**: optional; only deploys of this branch count.
- **Access token**: a token created under User settings > Applications > Personal access tokens.
- **Count deploy previews and branch deploys too**: when on, `deploy-preview` and `branch-deploy` deploys are evaluated as well.
- **Maximum age (hours)**: the monitor is down if the newest finished deploy is older than this. 0 disables.
- **Treat canceled deploys as failures**: when off, canceled deploys (state `error` with `Canceled build` in Netlify) are skipped.
- Read-only; the token is never written to the message. Keep the interval at a few minutes or more because of the Netlify API rate limit (HTTP 429).

#### Cloudflare Pages deployment result {#cfpages-deploy}

The last 20 deployments of the project are read from the Cloudflare API (`GET /client/v4/accounts/{account}/pages/projects/{project}/deployments`). By default only production deployments count; if the last stage of the newest finished deployment has status `failure` the monitor is down and the message shows the failed stage (e.g. `build`) and the first line of the commit message. Running deployments are not waited for; the result before them is used.

- **Account ID**: the Account ID in the Cloudflare dashboard (32 characters). Taken from the address when a dashboard address is pasted into the project field.
- **Project**: Pages project name or a pasted `https://dash.cloudflare.com/<account>/pages/view/<project>` address.
- **Branch**: optional; only deployments of this branch count.
- **API token**: a token created under My Profile > API Tokens with the `Account > Cloudflare Pages > Read` permission.
- **Count preview deployments too**: when on, `preview` deployments are evaluated as well.
- **Maximum age (hours)**: the monitor is down if the newest finished deployment is older than this. 0 disables.
- **Treat canceled deployments as failures**: when off, canceled deployments are skipped.
- Read-only; the token is never written to the message. Keep the interval at a few minutes or more because of the Cloudflare API rate limit (HTTP 429).

#### Render deployment result {#render-deploy}

The last 20 deploys of the service are read from the Render API (`GET /v1/services/{service}/deploys`). If the newest finished deploy has the status `build_failed`, `update_failed` or `pre_deploy_failed` the monitor is down; the message shows the failed step and the first line of the commit message. `live` deploys and `deactivated` ones (replaced by a newer deploy) are successful. Queued and building deploys are not waited for; the result before them is used. A Render service is bound to one branch, so there is no branch filter.

- **Service**: the service ID (`srv-...`, or `crn-...` for a cron job) or an `https://dashboard.render.com/web/srv-...` address pasted from the dashboard.
- **API key**: a key created under Account settings > API Keys. Render has no read-only keys and a key can access the whole account; Bekci only sends read requests and stores the key as a secret field.
- **Maximum age (hours)**: the monitor is down if the newest finished deploy is older than this. 0 disables.
- **Treat canceled deploys as failures**: when off, canceled deploys are skipped.
- The key is never written to messages. Keep the interval at a few minutes or more because of the Render API rate limit (HTTP 429).

#### DigitalOcean App Platform deployment result {#doapp-deploy}

The last 20 deployments of the app are read from the DigitalOcean API (`GET /v2/apps/{app}/deployments`). If the newest finished deployment is in the `ERROR` phase the monitor is down; the message shows the failed step (for example the component name) and its reason, or the event that triggered the deployment when there is no reason. `ACTIVE` deployments and `SUPERSEDED` ones (replaced by a newer deployment) are successful. Queued, building and deploying deployments are not waited for; the result before them is used.

- **App**: the app ID (UUID) or an `https://cloud.digitalocean.com/apps/<uuid>` address pasted from the control panel.
- **Access token**: a personal access token created under API > Tokens. A custom scope with only `app:read` is enough; the token is stored as a secret field.
- **Maximum age (hours)**: the monitor is down if the newest finished deployment is older than this. 0 disables.
- **Treat canceled deployments as failures**: when off, canceled deployments are skipped.
- The token is never written to messages. Keep the interval at a few minutes or more because of the DigitalOcean API rate limit (HTTP 429).

#### Fly.io machines {#flyio-machines}

The machines of the app are read from the Fly.io Machines API (`GET https://api.machines.dev/v1/apps/{app}/machines`). Destroyed machines are not counted; machines in a transition (`starting`, `stopping`, `replacing` and so on) are not problems. A `failed` machine, a started machine with a `critical` health check and (unless allowed) a `stopped`/`suspended` machine make the monitor down; the message lists the first 5 affected machines.

- **App**: the app name or an `https://fly.io/apps/<name>` address.
- **API token**: a read-only token is recommended: `fly tokens create readonly`. If the output looks like `FlyV1 fm2_...`, paste it as is.
- **Stopped machines are fine**: turn on for apps using `auto_stop_machines`.
- **Minimum running machines**: the monitor is down if fewer machines are `started`. 0 disables.
- **Process group**, **Region** (advanced): only machines of that group (`app`, `worker`) or region (`ams`).
- The token is never written to messages.

#### Railway deployment result {#railway-deploy}

The last 20 deployments of the service in the chosen environment are read from the Railway GraphQL API (`deployments(first: 20, input: {serviceId, environmentId})`). If the newest finished deployment has the status `FAILED` (build or deploy failed) or `CRASHED` (the running process crashed) the monitor is down; the message shows the first line of the commit message. `SUCCESS` and `SLEEPING` (serverless sleep) are successful; a running deployment (`QUEUED`, `BUILDING`, `DEPLOYING` etc.) is not waited for, `REMOVED` and `SKIPPED` are skipped.

- **Service**: the browser address with the service open (`https://railway.com/project/<p>/service/<s>?environmentId=<e>`) or the service ID.
- **Environment ID**: may be left empty if the address contains `environmentId`.
- **API token**: a project token bound to the environment, from the *Tokens* section of the project settings, is recommended (sent in the `Project-Access-Token` header). For an account or workspace token choose it under **Token type** (`Authorization: Bearer`). Bekci only sends read queries and stores the token as a secret field.
- **Maximum age (hours)**: the monitor is down if the newest finished deployment is older than this. 0 disables.

#### Koyeb deployment result {#koyeb-deploy}

The last 20 deployments of the service are read from the Koyeb API (`GET https://app.koyeb.com/v1/deployments?service_id=<id>&limit=20`). If the newest finished deployment has the status `ERROR` (build or deploy failed), `UNHEALTHY` (health checks failing), `DEGRADED` (some instances unhealthy) or `STOPPED` (service paused) the monitor is down; the message shows the last Koyeb message, otherwise the first line of the commit message. `HEALTHY` and `SLEEPING` (scaled to zero) are successful; a running deployment (`PENDING`, `PROVISIONING`, `STARTING` etc.) is not waited for, `STASHED` (replaced by a newer one) is skipped.

- **Service**: the browser address with the service open (`https://app.koyeb.com/services/<id>`) or the service ID.
- **API token**: created in the *API* section of the organization settings (`Authorization: Bearer`). Koyeb has no read-only tokens; Bekci only sends read requests and stores the token as a secret field.
- **Treat canceled deployments as failures**: when off, `CANCELED` deployments are skipped.
- **Maximum age (hours)**: the monitor is down if the newest finished deployment is older than this. 0 disables.

#### Dokploy deployment result {#dokploy-deploy}

The deployments of the application (`GET <panel>/api/deployment.all?applicationId=<id>`) or compose service (`GET <panel>/api/deployment.allByCompose?composeId=<id>`) are read from the API of your own Dokploy installation. If the newest finished deployment has the status `error` the monitor is down; the message shows the Dokploy error message if there is one, otherwise the first line of the deployment title (the commit message). `done` is successful; a running deployment (`running`) is not waited for and preview deployments are not counted. Dokploy writes `done` once the service has been created: a container that crashes afterwards does not show up here, so add an HTTP monitor for the application itself.

- **Service**: the browser address with the application or compose service open in the panel (`.../project/<project>?environmentId=<environment>&service=<id>`, in older versions `.../services/application/<id>`); the panel address is taken from it. With a bare ID, set the Dokploy address separately.
- **Service type**: application or compose. If the chosen type has no deployments, the other type is checked as well.
- **API key**: created in the *API/CLI* section of the profile settings (`x-api-key` header). If you set a rate limit on the key, it must be high enough for the check interval. An HTTP 401 answer means a wrong key, a user without access to the service, or a Dokploy database outage. Dokploy has no read-only keys; Bekci only sends read requests and stores the key as a secret field.
- **Treat canceled deployments as failures**: when off, canceled deployments are skipped.
- **Maximum age (hours)**: the monitor is down if the newest finished deployment is older than this. 0 disables.

#### Upsun (Platform.sh) environment activity {#upsun-activity}

The latest activities of the environment are read from the Upsun API (`GET https://api.upsun.com/projects/<project>/environments/<environment>/activities`). The API token is first exchanged for a short-lived access token with `POST https://auth.upsun.com/oauth2/token` (`grant_type=api_token`); that token is kept in memory and renewed when it expires. Backup (`environment.backup`) and, by default, cron (`environment.cron`) activities are not counted. If the newest remaining finished activity (`push`, `redeploy`, `merge`, a variable change and so on) ended with `failure` the monitor is down; the message gives the activity type, how long ago it finished and its description. A running activity (`pending`, `in_progress`, `staged`) is not waited for.

- **Project**: the browser address with the environment open in the console (`console.upsun.com/<organization>/<project>/<environment>`); the environment is taken from it. With a bare project ID, enter the environment separately (default `main`).
- **Vendor**: `Platform.sh` for legacy Platform.sh accounts (`auth.api.platform.sh`, `api.platform.sh`); chosen automatically when the address is on `platform.sh`.
- **API token**: created under *Account > API tokens*. Upsun has no read-only tokens; Bekci only sends read requests and stores the token as a secret field.
- **Treat failed crons as failures**: when on, cron activities are counted too.
- **Treat canceled activities as failures**: when off, `cancelled` activities are skipped.
- **Maximum age (hours)**: the monitor is down if the newest finished activity is older than this. 0 disables.

#### Scalingo deployment result {#scalingo-deploy}

The last 20 deployments of the app are read from the Scalingo API (`GET https://api.<region>.scalingo.com/v1/apps/<app>/deployments`). The API token is first exchanged for a short-lived (1 hour) token with `POST https://auth.scalingo.com/v1/tokens/exchange`; that token is kept in memory and renewed when it expires. If the newest finished deployment is `build-error`, `crashed-error`, `timeout-error` or `hook-error` the monitor is down; the message gives the error type, how long ago it finished and the first 7 characters of the commit. `success` is successful; a running deployment (`queued`, `building`, `pushing`, `starting`) is not waited for.

- **App**: the browser address with the app open in the dashboard (`dashboard.scalingo.com/apps/<region>/<app>`); the region is taken from it. With a bare name, choose the region separately (default `osc-fr1`).
- **API token**: created under *Profile > API tokens*. Scalingo has no read-only tokens; Bekci only sends read requests and stores the token as a secret field.
- **Treat canceled deployments as failures**: when off, `aborted` deployments are skipped.
- **Maximum age (hours)**: the monitor is down if the newest finished deployment is older than this. 0 disables.

#### Northflank build result {#northflank-build}

The last 20 builds of the service are read from the Northflank API (`GET https://api.northflank.com/v1/projects/<project>/services/<service>/build?per_page=20`, `Authorization: Bearer`). If the latest finished build has the status `FAILURE`, the monitor is down; the message shows the first line of the commit message, or the short commit. `SUCCESS` is a success; running builds (`PENDING`, `BUILDING` ...) are not waited for.

- **Service**: the browser address with the service open in the dashboard (`app.northflank.com/t/<team>/project/<project>/services/<service>`); the project is taken from it. If only the service ID is entered, the project ID is entered separately.
- **API token**: create it under *Team > API > Tokens* with an API role that can only read builds. The token is stored as a secret field.
- **Branch**: when set, only builds of that branch are counted.
- **Count canceled builds as failures**: when off, `ABORTED` builds are skipped.
- **Max age (hours)**: if the latest finished build is older than this, the monitor is down. 0 disables it.

#### Coolify deployment result {#coolify-deploy}

The deployment queue of the application is read from the API of your own Coolify v4 installation (`GET <panel>/api/v1/deployments/applications/<uuid>?skip=0&take=20`, `Authorization: Bearer`). If the latest finished deployment has the status `failed`, the monitor is down; the message shows the first line of the commit message, or the short commit. `finished` is a success; queued and running deployments (`queued`, `in_progress`) are not waited for, and pull request (preview) deployments are not counted. When the last 20 records hold no finished deployment, up to 200 records are searched. Whether the application is running is a separate type: [Coolify](#coolify).

- **Application**: the browser address with the application open in the panel (`.../application/<uuid>`); the panel address is taken from it. If only the UUID is entered, the Coolify address is entered separately.
- **API token**: create it under *Keys & Tokens > API tokens* with the `read` permission only; *Settings > Advanced > API Access* must be enabled. The token is stored as a secret field.
- **Count canceled deployments as failures**: when off, canceled deployments are skipped.
- **Max age (hours)**: if the latest finished deployment is older than this, the monitor is down. 0 disables it.

#### AWS Amplify job result {#amplify-job}

The last 20 jobs of the branch are read from the AWS Amplify API (`GET https://amplify.<region>.amazonaws.com/apps/<appId>/branches/<branch>/jobs`; the request is signed with AWS Signature Version 4). If the last finished job failed (`FAILED`), the monitor is down; the message gives the app/branch, the job number, how long ago it finished and the first line of the commit message. Running jobs (`CREATED`, `PENDING`, `PROVISIONING`, `RUNNING`, `CANCELLING`) are not waited for.

- **App**: the browser address with the branch open in the console (`https://eu-central-1.console.aws.amazon.com/amplify/apps/<appId>/branches/<branch>/...`) or the app ID (`d1a2b3c4d5e6f7`). The branch and region are taken from the address too; filled **Branch** and **Region** fields take precedence.
- **Access key ID** and **Secret access key**: an IAM user with only the `amplify:ListJobs` permission is enough. The **Session token** is only needed for temporary credentials (STS).
- **Count cancelled jobs as failures**: when off, `CANCELLED` jobs are skipped.
- **Maximum age (hours)**: down if the last finished job is older than this. 0 = off.
- **Endpoint**: empty = `https://amplify.<region>.amazonaws.com`; fill in for a VPC or FIPS endpoint.
- Read-only; the keys are never written to the message and redirects are not followed.

#### Heroku release result {#heroku-release}

The last 20 releases of the app are read from the Heroku Platform API (`GET /apps/{app}/releases`, newest first). If the newest finished release has the status `failed` (the release phase command failed; the release is not rolled out and the previous one keeps running) the monitor is down; the message shows the release number and its description (such as `Deploy 1a2b3c4`). `succeeded` is successful; a `pending` release is not waited for and the result before it is used. Config changes also create a release and count as successful.

- **App**: the app name or an `https://dashboard.heroku.com/apps/<name>` address pasted from the dashboard.
- **API token**: a read-only token is recommended: `heroku authorizations:create --scope read --description bekci`. Bekci only sends read requests and stores the token as a secret field.
- **Maximum age (hours)**: the monitor is down if the newest finished release is older than this. 0 disables.
- The token is never written to messages. Keep the interval at a few minutes or more because of the Heroku API rate limit (HTTP 429).

#### GoCD pipeline result {#gocd-pipeline}

The latest runs of the pipeline are read from the GoCD API (`GET /go/api/pipelines/<name>/history`, newest first). A run's result comes from the stages that ran: if any of them `Failed`, the monitor is down; the message gives the pipeline, the run counter, the failed stage and how long ago it ran. Running pipelines are not waited for, and stages that never ran (for example waiting for manual approval) are ignored.

- **GoCD address**: root address of the server (e.g. `https://gocd.example.com`); a trailing `/go` and a page path pasted from the browser are dropped.
- **Pipeline**: the pipeline name as it appears in GoCD.
- **Username + password**, or only a **personal access token** (Bearer, user menu > Personal Access Tokens). Permission to view the pipeline is enough; both can be left empty if guest access is enabled.
- **Maximum age (hours)**: down if the last finished run is older than this (26 for a nightly schedule). 0 = off.
- **Count cancelled runs as failure**: when off, cancelled runs are skipped and the result before them is used.
- Read-only; the password and token are never written to the message.

#### Drone build result {#drone-build}

The latest builds of the repository are read from the Drone API (`GET /api/repos/<owner>/<name>/builds`, 50 at a time, up to 200 until a finished build is found). If the last finished build is `failure` or `error`, the monitor is down; the message gives the repository, the build number, how long ago it finished and the first line of the commit message. Running, pending, blocked, declined and skipped builds are not waited for; pull request builds are not counted.

- **Drone server address**: the web address of the server (DRONE_SERVER_HOST); include the path if it runs under a sub-path. A pasted repository page address is reduced to the root address. Redirects are not followed.
- **Repository**: `owner/name` (e.g. `team/web`); if you paste the repository or build address from Drone, the name is extracted. The repository must be activated in Drone.
- **Branch**: empty = all branches; otherwise only builds targeting that branch.
- **Access token**: personal token from the Drone account page; a user who can view the repository is enough. Can be left empty for a public repository. Without a token Drone gives the same response (401) for a private and for a missing repository; on a public repository a wrong token goes unnoticed.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly cron). 0 = off.
- **Count killed pipelines as failure**: when off, `killed` builds are skipped and the result before them is used.
- Read-only; the token is never written to the message.

#### Travis CI build result {#travis-build}

The latest builds of the repository (50 per page, up to 4 pages) are read from the Travis CI API v3 (`GET /repo/<owner%2Fname>/builds`, `Travis-API-Version: 3`). If the last finished build is `failed` or `errored`, the monitor is down; the message gives the repository, the build number, how long ago it finished and the first line of the commit message. Running builds are not waited for; pull request builds are not counted (only push, API and cron).

- **Travis CI API address**: empty = travis-ci.com (`https://api.travis-ci.com`); if you enter the web address (app.travis-ci.com) it is changed to the API address. For Travis CI Enterprise use `https://travis.example.com/api`. Redirects are not followed.
- **Repository**: `owner/name` (e.g. `team/web`); if you paste the repository or build address from Travis CI, the name is extracted.
- **Branch**: empty = all branches; otherwise only builds of that branch.
- **API token**: the API token from the Travis CI account settings (`travis token`), sent in the `Authorization: token` header; a user who can view the repository is enough. Can be left empty for a public repository. Travis hides a private repository from requests without a token with 404.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly cron). 0 = off.
- **Count canceled builds as failure**: when off, `canceled` builds are skipped and the result before them is used.
- Read-only; the token is never written to the message.

#### AppVeyor build result {#appveyor-build}

The last 100 builds of the project are read from the AppVeyor API (`GET /api/projects/<account>/<project>/history`). If the last finished build is `failed`, the monitor is down; the message gives the project, the build version, how long ago it finished and the first line of the commit message. Running and queued builds are not waited for; pull request builds are not counted.

- **AppVeyor address**: empty = ci.appveyor.com; for AppVeyor Server use your own address. Redirects are not followed.
- **Project**: `account/project` (e.g. `team/web`); if you paste the project or build address from AppVeyor, the name is extracted.
- **Branch**: empty = all branches; otherwise only builds of that branch.
- **API token**: the API token from the AppVeyor account (My Profile > API Keys), sent in the `Authorization: Bearer` header; a user who can view the project is enough. Can be left empty for a public project.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly scheduled build). 0 = off.
- **Count cancelled builds as failure**: when off, `cancelled` builds are skipped and the result before them is used.
- Read-only; the token is never written to the message.

#### Semaphore CI pipeline result {#semaphore-pipeline}

The latest pipelines of the project are read from the Semaphore API (`GET /api/v1alpha/pipelines?project_id=`; if a project name is given, its ID is looked up first with `GET /api/v1alpha/projects/<name>`). If the last finished pipeline result is `failed`, the monitor is down; the message gives the project, the pipeline name, the result reason (e.g. `test`, `malformed`) and how long ago it finished. Running and queued pipelines are not waited for; auto-cancelled (`canceled`) and pull request pipelines are not counted.

- **Semaphore address**: `https://<organization>.semaphoreci.com`; the organization name alone also works. Redirects are not followed.
- **Project**: project name or project ID in Semaphore; if you paste the project address, the name is extracted.
- **Branch**: empty = all branches; otherwise only pipelines of that branch.
- **API token**: the API token from the Semaphore account (Profile settings > API token), sent in the `Authorization: Token` header; a user who can view the project is enough.
- **Maximum age (hours)**: down if the last finished pipeline is older than this (26 for a nightly scheduled run). 0 = off.
- **Count stopped pipelines as failure**: when off, `stopped` pipelines are skipped and the result before them is used.
- Read-only; the token is never written to the message.

#### Woodpecker pipeline result {#woodpecker-pipeline}

The repository name is resolved to an ID through the Woodpecker API (`GET /api/repos/lookup/<owner>/<name>`), then the latest pipelines of the repository are read (`GET /api/repos/<id>/pipelines`, 50 at a time, up to 200 until a finished one is found). If the last finished pipeline is `failure` or `error`, the monitor is down; the message gives the repository, the pipeline number, how long ago it finished and the first line of the commit message. Running, pending, blocked and skipped pipelines are not waited for; pull request pipelines are not counted because they are not the branch result.

- **Woodpecker server address**: the web address of the server (WOODPECKER_HOST); include the path if it runs under a sub-path. The pasted address of a Woodpecker page is reduced to the root address. Redirects are not followed.
- **Repository**: `owner/name` (e.g. `team/web`); if you paste the Gitea, GitHub or GitLab address of the repository, the name is extracted. The Woodpecker address `.../repos/<id>` is not accepted because it does not contain the repository name. The repository must be activated in Woodpecker.
- **Branch**: empty = all branches; otherwise only that branch's pipelines.
- **Access token**: personal access token from the user settings; a user who can view the repository is enough. Can be left empty for a public repository.
- **Maximum age (hours)**: down if the last finished pipeline is older than this (26 for a nightly cron). 0 = off.
- **Count killed pipelines as failure**: when off, `killed` pipelines are skipped and the result before them is used. A pipeline that Woodpecker itself cancelled because of a newer push is not counted even when on.
- Read-only; the token is never written to the message. The separate **Woodpecker CI** type covers the queue and worker count.

#### CircleCI pipeline result {#circleci-pipeline}

The latest pipelines of the project are read from the CircleCI API v2 (`GET /api/v2/project/<slug>/pipeline`), and the workflows of each (`GET /api/v2/pipeline/<id>/workflow`). The last finished pipeline is evaluated: if one of its workflows is `failed`, `error`, `failing` or `unauthorized`, or the pipeline itself has a configuration error (`errored`), the monitor is down; the message gives the project, the pipeline number, the failing workflows and how long ago. Running and on-hold pipelines are not waited for. When a workflow is rerun, only its latest run counts. With an empty branch, pull request pipelines (`pull/12`) are skipped; at most the last 20 pipelines are checked.

- **CircleCI address**: `https://circleci.com` for the cloud (an `app.circleci.com` address is corrected automatically); the address of your installation for CircleCI Server. Redirects are not followed.
- **Project slug**: `vcs/org/repo`, e.g. `gh/team/web` or `bb/team/web`; GitLab and GitHub App projects use `circleci/<org ID>/<project ID>` (Project Settings > Overview). A pasted `app.circleci.com/pipelines/...` address is accepted.
- **Branch**: empty = all branches except pull requests; otherwise only that branch's pipelines.
- **Workflow**: empty = all workflows of the pipeline; otherwise only the workflow with that name.
- **Personal API token**: created under User Settings > Personal API Tokens and sent in the `Circle-Token` header; project API tokens do not work with API v2. Can be left empty for a public project; if the rate limit is exceeded (HTTP 429), the message says so.
- **Maximum age (hours)**: down if the last finished pipeline is older than this (26 for a nightly schedule). 0 = off.
- **Count canceled workflows as failure**: when off, canceled pipelines are skipped and the result before them is used.
- Read-only; the token is never written to the message.

#### TeamCity build result {#teamcity-build}

The last 20 finished builds of the build configuration are read from the TeamCity REST API (`GET /app/rest/builds?locator=buildType:(id:<id>),state:finished,failedToStart:any,count:20`). Builds that failed to start (e.g. the repository could not be read) count too. If the last build is `FAILURE` or `ERROR`, the monitor is down; the message gives the configuration, the build number, how long ago it finished and TeamCity's status text (e.g. the number of failed tests). Running builds are not waited for.

- **TeamCity server address**: the root address; include the path if it runs under a sub-path. A pasted page address is reduced to the root. Redirects are not followed.
- **Build configuration ID**: e.g. `Web_Build` ("Build configuration ID" in the configuration settings). If you paste the browser address (`.../buildConfiguration/Web_Build`), the ID is extracted.
- **Branch**: empty = default branch; otherwise that branch's builds (the name shown in TeamCity, e.g. `main`; `refs/heads/main` usually does not match).
- **Access token**: Profile > Access Tokens; a user who can view the project is enough. Empty = guest access (`/guestAuth`) is tried; if it is disabled, the message asks for a token.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly build). 0 = off.
- **Count canceled builds as failure**: when off, canceled builds are not listed and the result before them is used.
- Read-only; the token is never written to the message.

#### Woodpecker CI {#woodpecker}

The server `/healthz` endpoint is read on every check (no authentication; 200 or 204 is healthy). The **Woodpecker server address** is the server web address (`WOODPECKER_HOST`, default port 8000); not the gRPC address agents connect to (9000).

- **Admin token**: a personal access token from user settings. When set, `GET /api/queue/info` is read; this endpoint requires an admin account (otherwise 401/403 and down). Empty: `/healthz` only.
- **Maximum pending jobs**: down when pending jobs in the queue (`pending_count`) exceed this. 0: off.
- **Minimum connected workers**: down when connected workers (`worker_count`, one per agent slot) drop below this. 0: off.
- **Paused queue is fine**: when off, the monitor is down while an admin has paused the queue.

#### SonarQube {#sonarqube}

The unauthenticated `GET /api/system/status` is read on every check: the monitor is down unless the status is `UP` (`STARTING`, `DB_MIGRATION_NEEDED`, `DOWN` and so on). The **SonarQube address** is the web address (default port 9000); include `sonar.web.context` when it is served on a sub path.

- **System passcode**: the `sonar.web.systemPasscode` (`SONAR_WEB_SYSTEMPASSCODE`) value, sent in the `X-Sonar-Passcode` header. When set, `GET /api/system/health` is read: `RED` is always down, with the causes (and unhealthy cluster nodes) in the message.
- **Admin token**: without a passcode, a user token of a system administrator (Administer System) account is used. A token without that permission gets 401/403 and the monitor is down. With both empty, only the status endpoint is read.
- **Treat YELLOW as down**: when off, `YELLOW` counts as up and the cause is shown in the message.

#### Prefect {#prefect}

`GET /health` is read on every check (anything other than `true` is down). The **Prefect API address** is the API root ending in `/api` (for example `http://host:4200/api`); for Prefect Cloud use the workspace address (`https://api.prefect.cloud/api/accounts/<account>/workspaces/<workspace>`).

- **API key**: a Prefect Cloud key, sent as `Authorization: Bearer`.
- **Auth string**: when the self-hosted server sets `PREFECT_SERVER_API_AUTH_STRING` (`user:password`), the same value; sent as Basic authentication.
- **Check work pools**: `POST /work_pools/filter` is read; the monitor is down when the number of unpaused pools in `NOT_READY` (no running worker) exceeds the **Not-ready pool limit** (default 0). With **Pools** empty all pools count; a listed name that does not exist is down.
- **Check late flow runs**: `POST /flow_runs/count` counts runs in the `Late` state; the monitor is down above the **Late flow run limit** (default 0).

#### n8n {#n8n}

The server `/healthz/readiness` endpoint is read on every check (no authentication; 503 and down while the database connection or migrations are not ready). Older versions without this endpoint use `/healthz`. The **n8n address** is the n8n web address (`N8N_HOST`, default port 5678).

- **API key**: a key created under Settings > n8n API (`X-N8N-API-KEY`). When set, `GET /api/v1/executions?status=error` is read; with the public API disabled (`N8N_PUBLIC_API_DISABLED`) the monitor is down. Empty: readiness check only.
- **Workflow filter**: comma separated workflow ids (`/workflow/<id>` in the workflow address, at most 20). An unknown id is down. Empty: all workflows.
- **Maximum failed executions**: down when executions that finished with an error in the window exceed this (default 0: a single failure is enough). At most 1000 records are counted per workflow.
- **Window (minutes)**: period in which failed executions are counted (default 60, 5-1440). The monitor recovers on its own once failures leave the window.

#### Garage {#garage}

Reads the Garage admin API. The **Garage admin address** is `[admin] api_bind_addr` (default 3903); not the S3 address (3900).

- With an **Admin token** (`admin_token`) it reads `GET /v2/GetClusterHealth` (`/v1/health` on older versions): down when the status is `unavailable` (some partitions have no quorum, reads and writes fail). The message shows connected node, storage node and quorum partition counts.
- **Treat a degraded cluster as up**: when off (the default) a cluster with some nodes disconnected but quorum still reached is also down.
- **Minimum connected nodes**: down when the number of connected nodes falls below this. 0: off.
- Without a token the unauthenticated `/health` endpoint is read: any response other than 200 is down; node counts are not shown.

#### Harbor {#harbor}

Reads the `/api/v2.0/health` endpoint that needs no authentication. The **Harbor address** is the root address of the portal; include the path when it runs under a sub path. A portal address copied from the browser (`/harbor/projects/...`, `/account/sign-in`) is reduced to the root address.

- The monitor is down when any component in the response (core, database, redis, registry, jobservice, trivy ...) is not `healthy`; the component's error text is shown in the message.
- **Components**: comma separated names; only these are checked, and a named component missing from the response is down.
- **Ignored components**: components whose status is ignored (e.g. `trivy` when scanning is off).
- While core cannot reach the database or Redis, the health endpoint holds the answer for up to 30 seconds; keep the timeout above 30 seconds, otherwise the message only says timeout.

#### Logstash {#logstash}

Reads the `/_node/stats/pipelines` endpoint of the monitoring API. The **Logstash address** is the API address (`api.http.host` and `api.http.port`, default 9600); enter a username and password when `api.auth.type: basic` is on.

- The monitor is down when the overall status is `red`; with **Treat yellow status as down too** also when it is `yellow`.
- **Pipelines**: comma separated names; only these are checked, and a named pipeline that is not running is down. When empty, every pipeline except internal ones starting with a dot is checked.
- **Queue fill limit (%)**: down when a persisted queue (`queue.type: persisted`) is over this percentage; the queue fills when an output (e.g. Elasticsearch) slows down. Memory queues are not measured.
- **Check failed reloads**: down when the last configuration reload failed; the error is shown in the message.

#### Apache Spark {#spark}

Reads the `/json/` endpoint of the Spark standalone master web UI. The **Spark address** is the master web UI address (`spark.master.ui.port`, default 8080; not the 7077 cluster port). Down when the master state is not `ALIVE`; in an HA setup the standby master reports `STANDBY`, so enable **Accept standby master** when monitoring it. Spark has no Basic authentication of its own; enter a username and password when a proxy in front of it asks for Basic authentication.

- **Minimum alive workers**: down when the `ALIVE` worker count drops below this.
- **Count dead workers**: when on, down when the `DEAD` worker count is over the **Dead worker limit**. A restarted worker registers with a new ID and its old entry stays `DEAD` for a while (`spark.dead.worker.persistence`), so this is off by default.
- **Applications**: comma separated application names or IDs; an application missing from the active applications or not `RUNNING` (for example `WAITING` for resources) is down.

#### Dgraph {#dgraph}

Each check reads `GET /health?all` from the alpha HTTP address (default 8080), which lists every alpha and zero instance in the cluster. It counts as down if:

- instances that are not `healthy` exceed **Max unhealthy instances** (default 0; the first 5 addresses are shown in the message),
- healthy alphas fall below **Min healthy alphas** (1 in the form),
- the alpha returns 503 (starting or in draining mode),
- a **Zero address** is set (default 6080): `GET /state` is read and a group has no leader, a member is dead (`amDead`) or there is no leader Zero.

Redirects are not followed. If Dgraph was started with `--security token=...`, the token is sent in the `X-Dgraph-AuthToken` header; the health endpoint does not verify it, so a wrong token does not show up here.

#### Qdrant {#qdrant}

Each check reads `GET /readyz` on the REST address (default 6333); a 503 counts as down. Then `GET /cluster` is read. In distributed mode it counts as down when there is no raft leader, the consensus thread is not `working` (the error is shown in the message) or the number of reachable peers is below **Minimum peers**. With distributed mode off (single node), a **Minimum peers** value of 2 or more counts as down.

Qdrant keeps a dead peer in its list; only the leader node reports that the peer is unreachable. When **Minimum peers** is 0, the number of unreachable peers appears only in the message. A monitor on a non-leader node cannot see another peer die, so create a separate monitor for each node.

When **Collections** lists comma-separated names, `GET /collections/{name}` is read for each: a collection that is `red`, reports an optimizer error or is missing counts as down; `yellow` and `grey` (optimization in progress) do not. The API key, if given, is sent in the `api-key` header (a read-only key is enough). Redirects are not followed.

#### Weaviate {#weaviate}

Each check reads `GET /v1/.well-known/ready` on the REST address (default 8080); a 503 counts as down. Then `GET /v1/nodes` is read: when the number of nodes that are not `HEALTHY` (`UNHEALTHY`, `UNAVAILABLE`, `TIMEOUT`; `INDEXING` is not counted) exceeds **Max unhealthy nodes** (default 0), or the node count is below **Minimum nodes**, it counts as down. A node that shuts down disappears from this list instead of showing as unhealthy: on a multi-node cluster set **Minimum nodes** to the number of nodes to catch the loss.

With **Check read-only shards** on, `/v1/nodes?output=verbose` is read and any shard in `READONLY` state (Weaviate stops writes when the disk usage threshold is crossed) counts as down. The API key, if given, is sent as `Authorization: Bearer`. Redirects are not followed.

#### Manticore Search {#manticore}

Each check runs `SHOW STATUS` via `POST /sql?mode=raw` on the HTTP address (default 9308); an unreadable response or an error counts as down, and the uptime is shown in the message. With a replication cluster (`cluster_<name>_node_state`) it counts as down when the node state is not `synced` or `donor`, the cluster status is not `primary`, or the cluster size is below **Min cluster size** (0 = off). When a **Cluster name** is given only that cluster is checked and it counts as down if missing. Redirects are not followed.

#### ksqlDB {#ksqldb}

Each check reads `GET /healthcheck` on the ksqlDB server (default 8088). When `isHealthy` is `false` or the response is HTTP 503 the monitor is down; unhealthy components (`metastore`, `kafka`, `commandRunner`) are named in the message.

- **Check queries**: runs `SHOW QUERIES;` with `POST /ksql`; when persistent queries in `ERROR` or `UNRESPONSIVE` state exceed **Max failed queries** (default 0) the monitor is down and the message lists the first query IDs.
- **Username / Password**: when Basic authentication is enabled in ksqlDB. If the user may not list queries the message says so.

#### Vespa {#vespa}

Each check reads `GET /state/v1/health` on the container node (default 8080); anything other than `status.code` `up` (`initializing`, `down`) counts as down and Vespa's message is shown. Then an empty search that reads no documents is run (`/search/?yql=select * from sources * where false&hits=0`): the health endpoint stays `up` even when content nodes (searchnode, distributor) are down, so a backend communication error or timeout in the search counts as down and the message names the content cluster that did not answer. If the application has no search endpoint (document API only) this step is skipped. If the address is the config server (19071) the message asks for the container address. A copied address (`/search/?...`, `/document/v1/...`, `/state/v1/health`) is reduced to the root.

- **Config server address**: when entered, the same endpoint is read on the config server (default 19071); if it is unhealthy the monitor counts as down too.
- **Access token**: Vespa requires no authentication on these endpoints; if the address is behind a reverse proxy that requires it, a Bearer token is sent. Redirects are not followed.

#### Quickwit {#quickwit}

Each check reads `GET /health/readyz` on the REST address (default 7280); anything other than 200 (503 while not ready) counts as down.

- **Check cluster**: reads `GET /api/v1/cluster`. It counts as down when ready nodes fall below **Min ready nodes** (0 = off) or dead nodes exceed **Max dead nodes** (default 0); dead node IDs are shown in the message. The old record of a node that restarted and is ready again is not counted as dead.
- **Access token**: Quickwit has no built-in authentication; if the address is behind a reverse proxy that requires it, a Bearer token is sent. Redirects are not followed.

#### Apache Pinot {#pinot}

Every check reads `GET /health` and `GET /cluster/info` on the controller (default port 9000); anything but 200 is down. If a broker or server address is entered, the message asks for the controller address. A copied UI address (`/#/tables`) is reduced to the root. When **Tables** lists comma-separated table names (at most 30), the segments each table should have (`GET /tables/<name>/idealstate`) are compared with those online (`GET /tables/<name>/externalview`): a segment with an `ERROR` replica or without any `ONLINE`/`CONSUMING` replica counts as bad, and the monitor is down when the total exceeds **Max bad segments** (default 0); the affected tables are shown in the message. When a server dies, Pinot drops its segments from the list after about 20-30 seconds. Segments that still have an online replica but miss another are only mentioned in the message. A missing table, or a table without a live broker (it cannot be queried), is down. When a username is given, Basic credentials are sent; `READ` on the monitored tables is enough, but without tables the user must be able to read the cluster information. Redirects are not followed.

#### Apache Doris {#doris}

Each check reads `GET /api/health` on the FE HTTP address (default 8030). It counts as down when offline BEs (`total_backend_num - online_backend_num`) exceed **Max offline BEs** (default 0), when online BEs fall below **Min online BEs** (1 in the form), or when the response `code` is not 0.

When a username is entered and **Check FE nodes** is on, `GET /rest/v2/manager/node/frontends` is read with Basic auth and it counts as down when FEs that are not `Alive` exceed **Max down FEs** (default 0); the down FE addresses are shown in the message. Redirects are not followed. Enter the FE HTTP port, not the MySQL protocol port (9030) or the BE port (8040); a copied UI address (`/System`, `/Playground`) is reduced to the root. Reading the FE list needs no privileges: a user created with `CREATE USER bekci IDENTIFIED BY '...'` and granted nothing is enough. `/api/health` does not check the password, so a wrong password only shows when the FE check is on. Doris reports a stopped BE as offline after about 20-30 seconds. With more than one FE, turn the FE check on: when the master FE stops, the other FEs keep answering `/api/health`. Tested with Doris 4.0.5 (two FEs, one BE).

#### Milvus {#milvus}

Each check requests `GET /healthz` on the metrics address (default 9091) with a `Content-Type: application/json` header (Milvus returns component detail only with this header). A component whose state is not `Healthy` or `StandBy` (`Initializing`, `Abnormal`, `Stopping`) counts as down; without component detail the response counts as down unless it is `OK`. When `/healthz` returns 404, `/api/v1/health` on the proxy address is tried (absent in 2.6; with port 19530 the message points to 9091). Milvus 2.6 merged the coordinators into a single `mixcoord` component: `rootcoord`, `datacoord`, `querycoord` and `indexcoord` in the component filter are checked as `mixcoord` when the response does not list them. A WebUI address copied from the browser (`:9091/webui/...`) is reduced to the root. Tested with Milvus 2.6.8 standalone.

When **Components** lists comma-separated names (e.g. `rootcoord, querynode`), only those components are checked; a component missing from the response counts as down. In a distributed deployment each component has its own metrics port; use one monitor per component, or a single monitor for a standalone deployment. Redirects are not followed.

#### ScyllaDB {#scylla}

Reads `/storage_service/operation_mode`, `/gossiper/endpoint/down/` and `/gossiper/endpoint/live/` from the node REST API. The **ScyllaDB REST API address** is `api_address:api_port` in `scylla.yaml` (default `127.0.0.1:10000`; to monitor remotely change `api_address` or run the agent on the node itself); it is not the 9042 CQL port. Down when the node mode is not `NORMAL` (`STARTING`, `JOINING`, `LEAVING`, `DRAINING`, `DRAINED`, `DECOMMISSIONED`). The REST API has no authentication of its own; enter a username and password when a proxy in front of it asks for Basic authentication.

- **Down node limit**: down when the number of nodes the node sees as down through gossip is over this (default 0); the first five addresses are listed in the message.
- **Minimum live nodes**: down when the live node count (including the node itself) drops below this. 0: off.

#### Trino / Presto {#trino}

Reads the unauthenticated `/v1/info` endpoint of the coordinator. The **Trino coordinator address** is the coordinator HTTP address (`http-server.http.port`, default 8080). Down while the coordinator is starting (`starting`) or its state is not `ACTIVE` (`SHUTTING_DOWN`, `DRAINING`); a worker address asks for the coordinator address. Presto (prestodb) serves the same endpoints.

- **Minimum active workers**: when set, `system.runtime.nodes` is queried over the client protocol (`/v1/statement`); down when the count of `active` non-coordinator nodes drops below this, and inactive nodes are listed in the message. Leave 0 on a single node install (the coordinator runs work too).
- **Username / password**: the query user is sent in the `X-Trino-User` header (`bekci` when empty); with a password Basic authentication is added. Trino accepts password login only over HTTPS. With access control on, the user needs read access to `system.runtime.nodes`.

#### Hadoop HDFS {#hdfs}

Reads the `NameNodeStatus`, `FSNamesystemState` and `FSNamesystem` MBeans from the `/jmx` endpoint of the NameNode web UI. The **HDFS NameNode address** is the web UI address (`dfs.namenode.http-address` in Hadoop 3, default 9870; 50070 in Hadoop 2). Down when the NameNode is in safe mode (`safeMode`, writes are off). In an HA setup the standby NameNode reports `standby`; enable **Accept standby NameNode** when monitoring it. A Kerberos (SPNEGO) protected UI is not supported; enter a username and password when a proxy in front of it asks for Basic authentication.

- **Dead DataNode limit**: down when the dead DataNode count is over this (default 0); decommissioned dead nodes are not counted.
- **Missing block limit**: down when `MissingBlocks` is over this (default 0); a missing block is data with no readable replica.
- **Minimum live DataNodes**: down when the live DataNode count drops below this. With no live DataNode at all it is down regardless of the limits.
- **DFS usage limit (%)**: down when DataNode disk usage (remaining space within `CapacityTotal`; non-HDFS data on the same disks counts too) is over this percentage. The message also shows the share of HDFS data alone as `DFS %`. 0: off.

A UI address copied from the browser (such as `/dfshealth.html#tab-overview`) is cut back to the root.

#### Hadoop YARN {#yarn}

Each check reads `GET /ws/v1/cluster/info` from the ResourceManager web address (default 8088); it counts as down if `state` is not `STARTED`. In an HA setup an RM whose `haState` is `STANDBY` counts as up only with **Consider a standby ResourceManager up** (node counts are not read for a standby RM). On the active RM `GET /ws/v1/cluster/metrics` is read; it counts as down if:

- unhealthy (UNHEALTHY) NodeManagers exceed **Max unhealthy nodes** (default 0),
- lost (LOST, no heartbeat) NodeManagers exceed **Max lost nodes** (default 0),
- active NodeManagers fall below **Min active nodes** (1 in the form). With no active NodeManager at all it is down regardless of the limits.

A UI address copied from the browser (such as `/cluster/apps` or `/ui2/#/...`) is cut back to the root. Redirects are not followed: an address pointing at a non-active RM is reported in the message. Optional basic auth can be entered for a reverse proxy; Kerberos (SPNEGO) is not supported.

#### Apache NiFi {#nifi}

Each check reads `GET /nifi-api/flow/cluster/summary` and `GET /nifi-api/flow/status` from the NiFi REST API (2.x defaults to `https://server:8443`). It counts as down if:

- a clustered node is not connected to the cluster, or disconnected nodes exceed **Max disconnected nodes** (default 0; not checked on a single-node install),
- invalid components exceed **Max invalid components** (default 0),
- **Max stopped components** or **Max queued FlowFiles** is set (0 = off) and exceeded.

Authentication: when a **Username** and password are entered, a token is requested from `POST /nifi-api/access/token` on each check (single-user or LDAP login). The static token in the advanced settings expires (12 hours by default). The monitoring user needs only the "view the user interface" and "access the controller" (read) NiFi policies. Turn off TLS verification for a self-signed certificate.

An address copied from the browser (`/nifi/#/process-groups/...`) is reduced to the root. On a fresh NiFi 2.x install the single-user username and password are printed in the container log (`Generated Username`).

#### Fluentd {#fluentd}

Each check reads `GET /api/plugins.json` from the HTTP endpoint of the Fluentd `monitor_agent` input (default 24220; `<source> @type monitor_agent` in the configuration). Only output plugins are evaluated; it counts as down if:

- a plugin is currently retrying and its consecutive failed flushes exceed **Max failed flushes** (5 in the form; 0 = any retry),
- `buffer_queue_length` exceeds **Max queued chunks** (0 = do not check),
- the free buffer ratio (`buffer_available_buffer_space_ratios`) drops below **Min free buffer (%)** (10 in the form),
- a `forward` output has no healthy target left (`healthy_nodes_count` is 0).

Fluentd reports an ongoing retry only when the `monitor_agent` input has `include_retry true` (off by default); add that line. Without it the message says so, and only an output that has never delivered anything is caught: every flush rolled back, chunks queued and the count above the limit.

When **Plugins** lists comma-separated `@id` or `@type` values, only those are checked; a plugin that is not found counts as down. Optional basic auth can be entered for a reverse proxy.

#### Apache Storm {#storm}

Each check reads `GET /api/v1/cluster/summary` and `GET /api/v1/nimbus/summary` from the Storm UI address (default 8080); it counts as down if:

- no Nimbus is in the Leader state,
- connected supervisors fall below **Min supervisors** (1 in the form),
- **Min free slots** is set (0 = off) and free worker slots fall below it,
- **Topologies** is filled: `GET /api/v1/topology/summary` is read and a named topology (name or ID) is missing or its status is not `ACTIVE` (the transient `REBALANCING` is accepted).

Redirects are not followed. If the UI or a reverse proxy requires basic auth, a username and password can be entered; Kerberos is not supported.

#### Celery {#celery}

Reads `/api/workers?status=true` from the Flower HTTP API; whether a worker is online comes from the heartbeat in the Flower event stream (workers must send events: `celery worker -E` or `worker_send_task_events`). The **Flower address** is the Flower root address (default 5555; include the prefix when `--url_prefix` is used). Flower 2 keeps the API closed without authentication: when it runs with `--basic-auth` enter the username and password, otherwise set `FLOWER_UNAUTHENTICATED_API=true` in Flower. OAuth login redirects the API; in that case also define `--basic-auth`.

- **Workers**: comma separated worker names (`celery@web1`) or host names after the `@`; when given only these are checked and a name Flower does not see is down. When empty every worker Flower sees is counted; no workers at all is down.
- **Offline worker limit**: down when the offline worker count is over this (default 0). Flower shows a stopped worker as offline until Flower itself is restarted; for workers removed for good use the Workers filter or this limit.
- **Minimum online workers**: down when the online worker count drops below this. 0: off.
- **Queue limit**: when set `/api/queues/length` is read; down when a queue has more pending messages than this. With a RabbitMQ broker Flower needs its `--broker_api` setting. With **Queues** only the named queues are checked; only queues the workers consume are visible.

#### Apache Flink {#flink}

Reads `/overview` (TaskManager and slot counts) and `/jobs/overview` (jobs) from the JobManager REST API. The **Flink address** is the web UI address (`rest.port`, default 8081). Flink has no authentication of its own; enter a username and password when a proxy in front of it asks for Basic authentication.

- **Failed job limit**: down when the number of jobs in `FAILED`, `FAILING` or `RESTARTING` state is over this (default 0). For jobs resubmitted under the same name only the latest one counts, so a job that was fixed and resubmitted does not alarm on its old failed entry.
- **Jobs**: comma separated job names or job IDs; only these are checked, and a job that is not `RUNNING` (including one not found) is down.
- **Minimum TaskManagers**: down when the registered TaskManager count drops below this.

#### Jenkins {#jenkins}

Reads all nodes (including the built-in node) from `/computer/api/json` on the Jenkins API. The **Jenkins address** must be the root address; when Jenkins runs under a sub path, include the path (e.g. `https://ci.example.com/jenkins`).

- **Nodes**: comma separated node names; only these are counted, and a missing node is down. Empty checks all nodes.
- **Offline node limit**: the monitor is down when more nodes than this are offline (0 = even a single node); the message shows the first line of the offline reason. Nodes marked temporarily offline by hand are not counted unless **Count temporarily offline** is on.
- **Queue limit / Wait limit (min)**: when set, `/queue/api/json` is read too; the monitor is down when the number of waiting items or the wait of the oldest item exceeds the limit (0 = off).
- **Username / API token**: required when anonymous read access is disabled (Basic authentication); the token is created on the user's Security > API Token page and stored as a secret. Overall/Read permission is enough.

#### Jenkins job result {#jenkins-job}

The last 20 builds of the job are read from the Jenkins API (`GET /job/<folder>/job/<job>/api/json?tree=builds[...]`). If the last finished build is `FAILURE`, the monitor is down; the message gives the job path, build number, result and how long ago it finished. Running builds are not waited for.

- **Jenkins address**: the root address; include the path if Jenkins runs under one (e.g. `https://ci.example.com/jenkins`). Redirects are not followed (a redirect to the sign-in page shows in the message).
- **Job**: the job name; for folders or multibranch jobs, the path (`team/web`, `project/main`). The `job/team/job/web` form from the browser address is accepted too.
- **Username + API token**: needed when anonymous read is off; a user with Job/Read on the job is enough.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly job). 0 = off.
- **Count UNSTABLE as failure**: when off, a build with failing tests (`UNSTABLE`) counts as up; the result is shown in the message.
- **Count aborted builds as failure**: when off, `ABORTED` and `NOT_BUILT` builds are skipped and the result before them is used.
- Read-only; the token never appears in messages.

#### Portainer {#portainer}

Each check reads `GET /api/system/status` without authentication (`/api/status` before 2.18); the monitor is down when there is no answer. The **Portainer address** is the root address (default https 9443, http 9000), not the Edge agent port (8000).

- **API key**: when set, environments are read from `/api/endpoints` too. Create it under Access tokens in the user settings; it is stored as a secret (`X-API-Key`). The key owner only sees the environments it has access to.
- **Max down environments**: the monitor is down when more environments than this are down (Status 2) or, for Edge environments, have no heartbeat (0: all must be connected). The first 5 environment names are in the message.
- **Environments**: comma-separated names or ids; when set only these are evaluated and a missing environment counts as down.

#### Rundeck {#rundeck}

Each check reads `GET /api/41/system/info` with an API token (`X-Rundeck-Auth-Token`); the monitor is down when there is no answer or the execution mode is `passive`. The **Rundeck address** is the root address (default 4440). Create the token under User API Tokens in the user profile; it is stored as a secret and needs `read` on the `system` resource (ACL) to read system info.

- When the token's role cannot read system info, Rundeck does not return the mode; this also counts as down and the message says why.
- **Accept passive mode**: tick it for a maintenance or standby (HA) server so that `passive` mode does not count as down.
- **Window (min)**: when set, executions that ended `failed` in the last N minutes are counted per project (0: off); the monitor is down when the total exceeds **Max failed executions**. The message lists the count per project and the first job names.
- **Projects**: comma-separated project names; empty means all projects the token can see (at most 50). With a window set, a token that can see no project counts as down. A missing project counts as down.
- **API version**: default 41 (Rundeck 4.0+); lower it for older releases.

#### Ollama {#ollama}

Each check reads `GET /api/version` (default 11434); no answer counts as down and the message includes the Ollama version. Authentication is optional: a Bearer token if Ollama is behind a reverse proxy that requires it. A copied API address (OpenAI compatible `/v1`, `/api/tags`) is reduced to the root address.

- **Models**: comma-separated model names (e.g. `llama3.2, qwen2.5-coder:7b`; a name without a tag means `:latest`). `GET /api/tags` checks that each is pulled; a missing model counts as down. A name without a tag only matches `:latest`: with `smollm2:135m` pulled, `smollm2` counts as missing and the message names the pulled tag.
- **Loaded in memory**: `GET /api/ps` checks that the models are loaded. Without models, at least one model must be loaded. Ollama unloads idle models after the `keep_alive` period, so turn this on only if the model is kept loaded (`OLLAMA_KEEP_ALIVE=-1`).

#### NVIDIA Triton {#triton}

Each check reads `GET /v2/health/ready` on the Triton HTTP endpoint (default 8000); anything other than 200 (Triton returns 400 when not ready) counts as down. Redirects are not followed. When up, the message shows the server version read from `GET /v2`. Servers speaking the same KServe V2 protocol (Seldon MLServer, KServe) can be monitored too; the message then also names the server. A pasted `/v2/...` address is reduced to the root.

- **Model**: when entered, `GET /v2/models/<name>/ready` is checked; a model that is not loaded or not ready counts as down.
- **Model version**: when entered, `GET /v2/models/<name>/versions/<version>/ready` is checked; when empty Triton decides by its own version policy.
- **Access token**: sent as a Bearer token when Triton sits behind an authenticating proxy.

#### LiteLLM {#litellm}

Each check reads the unauthenticated `GET /health/readiness` on the LiteLLM proxy (default 4000); anything other than 200 with `status` connected counts as down (LiteLLM returns 503 when its database is lost). Redirects are not followed. When up, the message shows the LiteLLM version.

- **Database must be connected**: when on, a `db` field other than connected counts as down.
- **Check model health**: when on, `GET /health` is read; more unhealthy models than the **Unhealthy model limit** counts as down. This endpoint sends a real request to every model; keep the interval long because provider charges may apply.
- **Master key**: the master key or a virtual key, sent as a Bearer token; required for model health. With model health off, the key is tried with `GET /v1/models` and a rejection (HTTP 401/403) counts as down.

#### Tyk Gateway {#tyk}

Each check reads the unauthenticated `GET /hello` on the Tyk Gateway (default 8080). When the `status` is fail or a component under `details` (redis, dashboard, rpc) fails, the monitor counts as down and the message names the component and its error. warn counts as up by default, with the warning component shown in the message. Redirects are not followed. When up, the message shows the Tyk version.

- **Health path**: the new path if `health_check_endpoint_name` was changed in the gateway config; defaults to `/hello`.
- **Treat warning as down**: when on, a warn status also counts as down.

#### OpenFGA {#openfga}

Each check reads the unauthenticated `GET /healthz` on the OpenFGA HTTP port (default 8080; not the gRPC port 8081); anything other than 200, or a status other than `SERVING`, counts as down. Redirects are not followed.

- **Store ID**: optional. When set, `GET /stores/{id}` is read; it counts as down when the store is missing, deleted or the key is rejected. When up, the message shows the store name. When left empty and a key is given, the key is tested with `GET /stores`; a rejected key counts as down.
- **Pre-shared key**: needed for the store check when OpenFGA runs with `--authn-method=preshared`; sent as a Bearer key. OIDC authentication is not supported.

#### Hasura {#hasura}

Each check reads the unauthenticated `GET /healthz` on the Hasura GraphQL Engine (default 8080); anything other than 200, or a response other than `OK`, counts as down (Hasura returns 500 `ERROR` when it cannot reach its database). When metadata is inconsistent Hasura returns 200 `WARN`: the check counts as up and the message says so. Then `GET /v1/version` is read and the version is shown in the message. Redirects are not followed.

- **Strict check**: when on, `?strict=true` is sent; inconsistent metadata (missing table, broken remote schema) counts as down.

#### Directus {#directus}

Each check reads `GET /server/health` on the Directus server (default 8055); a status of `error` (HTTP 503) or a response other than 200 counts as down. `warn` (e.g. slow database) counts as up and is noted in the message. Redirects are not followed.

- Directus 12 and later close the health endpoint to unauthenticated requests (403). Without a token `GET /server/info` is read instead: the monitor is down when the server or its database stops, but `warn` and `error` details are not visible.
- **Admin token**: optional, recommended for Directus 12; the static token of a user with the admin role is sent as Bearer. With the token of a non-admin user only the overall status is read. With an admin token, the version and the names of failing checks (e.g. `database:responseTime`) are shown in the message; a rejected token counts as down.
- **Treat warnings as down**: when on, the `warn` status also counts as down; Directus 12 needs a token for this.

#### Paperless-ngx {#paperless}

Each check reads `GET /api/status/` on the Paperless-ngx server (default 8000), sending the API token of an admin (superuser) user as `Authorization: Token`. When the database, Redis, Celery, search index, classifier, sanity check or (on 3.x, when enabled) AI index reports `ERROR`, the monitor counts as down and the component is named in the message. `WARNING` (e.g. classifier not trained yet) and unapplied migrations count as up and are noted in the message. A rejected token (401) or missing admin permission (403) counts as down. Redirects are not followed.

- **Treat warnings as down**: when on, `WARNING` status and unapplied migrations also count as down.

#### Listmonk {#listmonk}

Each check reads the unauthenticated `GET /health` on the Listmonk server (default 9000), or `/api/health` when it is missing; anything other than 200 with `data` set to `true` counts as down. Because this endpoint returns 200 even when the database is down, `GET /api/public/lists` is read next; a 400 or 5xx answer means the database cannot be read and counts as down. With an API user and token (an API user created under Settings > Users), `GET /api/config` is read with the `Authorization: token <user>:<token>` header: the version is added to the message and a pending restart for settings changes (`needs_restart`) is noted; 401/403 counts as down with rejected credentials. Redirects are not followed.

#### Supabase {#supabase}

Each check reads three components through the gateway of a self-hosted Supabase (Envoy or Kong, default 8000) with the key (`apikey` and `Authorization: Bearer` headers):

- **Auth:** `GET /auth/v1/health`; its version is added to the message.
- **REST (PostgREST):** a table that does not exist is requested; PostgREST's own "no such table" response (HTTP 404, `PGRST205`) shows that it is up. The root address `/rest/v1/` is not used because current versions close it to the anon key (HTTP 403).
- **Storage:** `GET /storage/v1/bucket`; this request reaches the database.

Components that do not answer are listed in the message with their HTTP code. `ANON_KEY` or `SUPABASE_PUBLISHABLE_KEY` from the `.env` file is enough; a rejected key is reported as such. A Studio address copied from the browser is reduced to the root address.

When the database stops, the Auth health endpoint and REST keep answering from their cache; the outage shows only as `storage (HTTP 500)`. If you leave Storage out of the components, add a separate PostgreSQL monitor for the database. Realtime, Edge Functions and Studio are not checked.

- **Components**: optional, comma separated `auth`, `rest`, `storage`; when empty all three are checked (e.g. `auth,rest` if you do not use Storage).

#### OpenProject {#openproject}

Each check reads OpenProject's `GET /health_checks/all.json` (okcomputer: `default`, `database`, `worker`, `mail`, `puma` and similar checks report `success`; OpenProject answers 500 when one fails). A check with `success` false counts as down and its name and message are noted. When the background worker is not running, `worker` fails and the monitor counts as down; if `worker` stays failed after a PostgreSQL restart, the worker has stopped picking up jobs, so restart the OpenProject worker too. `worker_backed_up` (job queue backlog) and `puma` (request backlog) are warnings: the monitor stays up and the warning is noted; with **Count queue backlog as an outage** on it counts as down. If `OPENPROJECT_HEALTH__CHECKS__AUTHENTICATION__PASSWORD` is set, enter that password; the username is fixed in OpenProject (`health_checks`) and can be left empty. A copied page address (`/projects/demo/work_packages`, `/login`) is reduced to the root. Include any sub-path in the address; redirects are not followed.

#### Plausible CE {#plausible}

Each check reads the unauthenticated `GET /api/health` on the self-hosted Plausible Community Edition server; it reports the `postgres`, `clickhouse`, `sites_cache` and (from 3.x) `sessions` components as `"ok"` or an error value (Plausible answers 500 when any of them fails). A component that is not `ok`, a response that is not 200, or a body that is not the Plausible health JSON counts as down; failing components are named in the message with their value (`sites_cache`, which cannot be checked while PostgreSQL is down, is not listed separately). If Plausible is served under a sub-path, include that path in the address. A dashboard address copied from the browser (`/sites`, `/<site>?period=day`, `/share/<site>?auth=...`) is reduced to the root. Redirects are not followed. Tested with Plausible CE 3.1.0.

#### Redash {#redash}

Each check reads `GET /status.json` on the Redash server, sending an admin user's API key in the `Authorization: Key` header (a non-admin key gets 403, a request without a key is redirected to the login page). When Redash cannot reach its database or Redis the endpoint answers 500; a response that is not 200, or one without the `version` and `redis_used_memory` fields, counts as down. With **Check workers** on, `GET /api/admin/queries/rq_status` (Redash 10 and later) is read and fewer non-suspended workers than **Minimum workers** counts as down. When **Queue limit** is above 0, a total of queued jobs above the limit counts as down; on older (Celery) versions queue sizes come from `manager.queues` in `status.json`. Redis memory use and the outdated query count are added to the message. Redirects are not followed.

#### Argo CD {#argocd}

Each check reads `GET /api/v1/applications` on the Argo CD server, sending an API token in the `Authorization: Bearer` header (create it with `argocd account generate-token` for a local account with the `apiKey` capability; read access `applications, get` is enough, applications hidden by RBAC are not counted). When more applications than **Maximum unhealthy applications** have health `Degraded` or `Missing` the monitor counts as down; the first five application names are added to the message. `OutOfSync` applications are noted in the message and count as unhealthy when "Count out of sync as unhealthy" is on; `Progressing` is only noted. The **Projects** (exact name) and **Applications** (trailing `*` prefix) filters count only the selected ones; no matching application counts as down. If served under a sub-path with `--rootpath`, include that path in the address. Redirects are not followed.

#### Gitea / Forgejo {#gitea}

Each check reads the unauthenticated `GET /api/healthz`; Gitea and Forgejo report an overall `status` plus the `database:ping` and `cache:ping` checks as `pass`, `warn` or `fail` (500 with `fail` when the database is down). An overall status or check of `fail`, a response that is not 200, or a body that is not the health JSON counts as down; failing checks are named in the message with their output. `warn` is noted in the message and counts as down when "Count warnings as down" is on. When healthy, the version from `GET /api/v1/version` is added (skipped when sign-in is required to view). If served under a sub-path, include that path in the address. Redirects are not followed.

#### Graylog {#graylog}

Each check first reads the unauthenticated `GET /api/system/lbstatus`: a `DEAD` node (removed from the load balancer, HTTP 503) counts as down, `THROTTLED` is noted in the message. Then `GET /api/system/indexer/cluster/health` reads the health of the index cluster (OpenSearch/Elasticsearch); the request uses an API token (Basic `<token>:token`) or a username and password, and the `indexercluster:read` permission is enough. `red` counts as down; `yellow` is noted in the message with the unassigned shard count and counts as down when "Count yellow as down" is on. When healthy, the version from `GET /api/system` is added, and paused message processing is noted. Enter the address without `/api`; include the sub-path if served under one. Redirects are not followed.

#### Netdata {#netdata}

Each check reads `GET /api/v1/alarms` on the Netdata agent; the response lists only raised alarms (`WARNING`, `CRITICAL`). A `CRITICAL` alarm counts as down, and alarms are named in the message with chart, name and value (first 5). `WARNING` is noted in the message and counts as down when "Count warnings (WARNING) as down" is on. Silenced alarms are ignored. The alarm filter takes comma-separated alarm names, charts or `chart.name`; a trailing `*` matches a prefix (e.g. `disk_*`). When bearer protection is on in the agent, the token is sent as `Authorization: Bearer`. When healthy, the version from `GET /api/v1/info` is added. Enter the address without `/api/v1`. Redirects are not followed.

#### Scrutiny {#scrutiny}

Each check reads `GET /api/summary` on the Scrutiny web UI without credentials. A disk has failed when `device_status` is not zero (1 S.M.A.R.T., 2 Scrutiny threshold, 3 both); when failed disks exceed "Allowed failed disks" (default 0) it counts as down and the disks are named in the message with device name and model (first 5). With a "Temperature limit" (0 = off), a disk whose last measured temperature is above it also counts as down. Archived disks are ignored. The disk filter takes comma-separated device names (`sda`), serial numbers or WWNs; a trailing `*` matches a prefix, and it counts as down when no disk matches. If Scrutiny runs on a sub-path with `basepath`, include it in the address; a `/web/...` address copied from the browser is accepted too. Disks are updated by the Scrutiny collector: if the collector stops, the last known state keeps showing, so watch it with a separate Push monitor. 404 and redirects count as down with their own message; redirects are not followed.

#### Coolify {#coolify}

Each check reads `GET /api/v1/applications` on the Coolify panel with the API token in the `Authorization: Bearer` header. Create the token under Keys & Tokens > API tokens with `read` permission; Settings > Advanced > API Access must be enabled. Application status has the form `state:health` (`running:healthy`, `running:unknown`, `exited:unhealthy`, `degraded:unhealthy`); when the number of exited, degraded or `unhealthy` applications exceeds **Maximum unhealthy applications** (default 0) it counts as down and the first five application names go into the message with their status. `running:unknown` (no health check defined) counts as running; `starting`/`restarting` are only noted.

The application status alone does not show two problems; the monitor counts both as unhealthy and names the reason:

- **Server unreachable**: when Coolify cannot connect to the application's server `server_status` turns `false` (after 50-75 seconds when measured on 4.7.13). The status first stays `running`; a few minutes later all applications are set to `exited` even if their containers run, so they count as unhealthy even with "Ignore stopped applications" on.
- **Crash loop**: the status alternates between `running` and `restarting`. The application is unhealthy when it crashed and restarted at least 3 times and the last crash is less than 5 minutes old. If Coolify hit its restart limit and stopped the application, it counts as unhealthy even with "Ignore stopped applications" on.

- **Applications**: optional, comma separated application names; a trailing `*` means prefix. Counts as down when no application matches the filter.
- **Ignore stopped applications**: deliberately stopped applications do not count as unhealthy; their number is noted in the message.
- While healthy the version from `GET /api/v1/version` is added to the message. Services and databases are not counted by this type. Redirects are not followed.
- When the API is disabled, the token lacks the `read` permission or the panel is not on the allowed IP list, the message names the reason. A token only sees the applications of its own team.

#### AWX / Ansible Automation Platform {#awx}

Each check first reads `GET /api/v2/ping/` (`/api/controller/v2/ping/` on the Ansible Automation Platform 2.5 gateway, tried automatically on 404). Credentials are a **Token** (OAuth2 or personal access token, Bearer; read scope is enough) or a user name and password (Basic).

- When an instance has zero capacity the monitor counts as down and the names are noted in the message; `hop` nodes are not counted. An instance disabled by an administrator is not a problem and is only counted in the message (when the user can view instances); if all are disabled or none is registered, the monitor counts as down.
- An instance that sent no heartbeat for more than 5 minutes counts as down too: when the task service dies suddenly the web interface keeps working and the capacity may keep its old value.
- AWX returns an empty list, not an error, for jobs the user may not view. So the monitor counts as down for a user who is neither a system auditor nor an administrator and sees no job at all. The easiest way is to make the user a **System Auditor**; a user who sees only some templates has only their jobs counted.
- Jobs that finished as `failed` or `error` within the last **Job window** minutes (default 60) are counted with `GET /jobs/?status__in=failed,error&finished__gt=...`. When the count exceeds **Max failed jobs** (default 0) the monitor counts as down and the first 5 job names with their numbers are noted in the message.
- Only playbook jobs are counted; project (SCM) and inventory updates, workflows and canceled jobs are not.
- The **Jobs to watch** filter (comma separated, a trailing `*` means prefix, case-insensitive) counts only matching job names. An address copied from the browser (`/#/jobs/...`) is reduced to the root automatically. If Basic credentials are turned off in the AWX settings, use a token. While healthy the version is added to the message. Redirects are not followed.

#### Rancher {#rancher}

Each check reads the downstream clusters with `GET /v3/clusters` on the Rancher server, sending the API key as `Authorization: Bearer token-xxxxx:secret`. Create the key under Account & API Keys with **No scope**; a key scoped to one cluster gets 401. The key owner must be a member of the clusters to watch; a read-only role is enough. A dashboard address copied from the browser (`/dashboard/c/local/explorer`) is reduced to the root automatically.

- Rancher caps key lifetime at 90 days by default (the `auth-token-max-ttl-minutes` setting); a key requested without expiry also expires after 90 days. An expired key gets the same 401 as a wrong key, so renew it in time.
- Rancher returns an empty list, not an error, to a key that may not view any cluster; so when no cluster is returned the monitor counts as down.
- A cluster whose `state` is not `active` (e.g. `unavailable`, `pending`, `waiting`, `provisioning`, `error`) or whose `Ready` condition is `False` counts as unhealthy; a cluster that is `updating` while still Ready is only counted in the message. When the number of unhealthy clusters exceeds **Max unhealthy clusters** (default 0) the monitor counts as down and the first 5 cluster names with their state are noted in the message.
- The **Clusters to watch** filter (comma separated, a trailing `*` means prefix) counts only matching clusters; if none match, the monitor counts as down.
- While healthy the version from `GET /v3/settings/server-version` is added to the message. Redirects are not followed.

#### Veeam Backup & Replication {#veeam}

Each check gets a token from the backup server's REST API (Veeam 12 and later, default port 9419) with `POST /api/oauth2/token` using the username and password, then reads `GET /api/v1/jobs/states`; every request sends the `x-api-version` header (default `1.1-rev0`) and the session is closed with `POST /api/oauth2/logout` at the end. A user with at least the **Backup Viewer** role in the Veeam console is enough.

- When the number of jobs whose last result (`lastResult`) is `Failed` exceeds **Max failed jobs** (default 0) the monitor counts as down and the first 5 job names are noted in the message. Jobs that finished with `Warning` are counted in the message; with **Count jobs that finished with warnings as down** on they count as down too. Disabled jobs are not counted.
- The **Jobs to watch** filter (comma separated, a trailing `*` means prefix) counts only matching jobs; if none match, the monitor counts as down.
- While healthy the version from `GET /api/v1/serverInfo` is added to the message. Redirects are not followed. For a self-signed certificate you can turn off TLS verification.

#### OPNsense {#opnsense}

Each check reads `GET /api/routes/gateway/status` on OPNsense, sending the API key and secret as Basic credentials. Create the key under System > Access > Users for a user that only has the **System: Gateways** privilege (plus **System: Firmware** for the update check).

- A gateway whose state is not Online (Offline, Packetloss, Latency, Offline (forced)) counts as unhealthy. When the number of unhealthy gateways exceeds **Max unhealthy gateways** (default 0) the monitor counts as down and the first 5 gateway names with their state are noted in the message.
- The **Gateways to watch** filter (comma separated, a trailing `*` means prefix) counts only matching gateways; if none match, the monitor counts as down.
- **Turn on gateway monitoring in OPNsense.** On a new installation monitoring of the WAN gateways is off; OPNsense shows a gateway it does not monitor as Online even when the line is cut, so Bekci cannot see the failure. Edit the gateway under System > Gateways > Configuration, clear **Disable Gateway Monitoring** and enter a **Monitor IP** if needed. The number of unmonitored gateways is noted in the message.
- An empty gateway list counts as down: when the OPNsense background service (configd) stops, OPNsense first delays the response (timeout) and then returns an empty list.
- The address can also be a page address copied from the browser (`https://fw.example.com/ui/core/dashboard`); it is reduced to the root.
- A pending update and the version from `GET /api/core/firmware/status` are added to the message; with **Count a pending update as down** on, the monitor counts as down while an update is pending. Bekci does not start the check itself: when OPNsense has not checked for updates since it booted, or could not reach the server, the message says so; schedule the **Firmware update check** command under System > Settings > Cron. Redirects are not followed. For a self-signed certificate you can turn off TLS verification.

#### UniFi Network {#unifi}

Each check reads the local Integration API of the UniFi Network application (Network 9.0 and later), sending the key in the `X-API-KEY` header. Create the key in the Network application under Settings > Control Plane > Integrations. The address can be a UniFi OS console (e.g. `https://192.168.1.1`, requests go to `/proxy/network/integration/v1`) or a self-hosted Network application (`/integration/v1` is tried when `/proxy/network` is missing).

- An adopted device whose state is not ONLINE (or UPDATING) in a site's device list counts as offline; devices pending adoption (PENDING_ADOPTION) are not counted. When the number of offline devices exceeds **Max offline devices** (default 0) the monitor counts as down and the first 5 device names with their state are noted in the message (as `site/device` with several sites).
- The **Sites to watch** (site name or internal name, e.g. `default`) and **Devices to watch** filters are comma separated, a trailing `*` means prefix; if nothing matches, the monitor counts as down.
- The Network application version is added to the message. Redirects are not followed. For a self-signed certificate you can turn off TLS verification.

#### PRTG {#prtg}

Each check reads `GET /api/table.json?content=sensors` on PRTG Network Monitor, sending the API token as the `apitoken` query parameter. Create a **read-only** token under Setup > Account Settings > API Keys (PRTG 22.2 and later); since the token travels in the address, write it with `https://`.

- A sensor whose `status_raw` is 5 (Down), 13 (Down, acknowledged) or 14 (Down, partial) counts as a problem; with **Count Warning sensors as problems too** 4 (Warning) does as well. When the count exceeds **Max down sensors** (default 0) the monitor counts as down and the first 5 sensors are noted as `device / sensor (state)`.
- Warning (4) and Unusual (10) sensors are counted in the message; paused sensors (7-12) are ignored.
- The **Devices to watch** and **Groups to watch** filters (comma separated, a trailing `*` means prefix) count only matching sensors; if none match, the monitor counts as down.
- While healthy the version from `GET /api/status.json` is added to the message. Redirects are not followed; error messages never contain the address (or the token).

#### Nagios XI {#nagiosxi}

Each check reads `GET /nagiosxi/api/v1/objects/hoststatus` and `servicestatus` from the Nagios XI REST API, sending the API key as the `apikey` query parameter. The key is shown under the user's My Account > API Key; the user needs API access, a read-only user is enough. Since the key travels in the address, write it with `https://`; when only the host is given `/nagiosxi` is added.

- A host whose `current_state` is 1 (DOWN) or 2 (UNREACHABLE) and a service in state 2 (CRITICAL) count as problems; with **Count WARNING services as problems too** a service in state 1 (WARNING) does as well. When the count exceeds **Max problems** (default 0) the monitor counts as down and the first 5 names are noted as `host (DOWN)` or `host / service (CRITICAL)`.
- Acknowledged problems and problems in scheduled downtime are ignored while **Count acknowledged and downtime problems too** is off and counted separately in the message; WARNING and UNKNOWN services are counted in the message too.
- The **Hosts to watch** filter (comma separated, a trailing `*` means prefix) filters hosts and their services; if none match, the monitor counts as down.
- When `GET /nagiosxi/api/v1/system/status` reports the Nagios core is not running (states are stale) the monitor counts as down; otherwise the Nagios Core version is added to the message. Redirects are not followed; error messages never contain the address (or the key).

#### Zabbix {#zabbix}

Each check sends an unauthenticated `apiinfo.version` and then `problem.get` to the Zabbix JSON-RPC API (`<address>/api_jsonrpc.php`). Create the API token under Users > API tokens (Zabbix 5.4 or later); on 6.4 and later it is sent in the `Authorization: Bearer` header, on older versions in the request's `auth` field. The token's user must be able to read the host groups to watch; a read-only user is enough. API access must be enabled in the user's role (Users > User roles; in Zabbix 8.0's default roles only Super admin has it).

- Open problems at or above the **Minimum severity** (0 Not classified - 5 Disaster, default 3 Average) are counted. When the count exceeds **Max problems** (default 0) the monitor counts as down and the first 5 problem names are noted as `name (High)`.
- Acknowledged problems and problems suppressed by maintenance are ignored while **Count acknowledged and maintenance problems too** is off and counted separately in the message.
- **Host groups to watch** (comma separated, a trailing `*` means prefix) are turned into IDs with `hostgroup.get`; if none match, the monitor counts as down.
- If the token's user cannot see any hosts (a user group without permissions), 0 problems is not treated as healthy; the monitor counts as down.
- On Zabbix 6.0 and later, when the token belongs to a Super admin user, the server process is checked with `hanode.get` too: with no active node, or an active node last seen more than 5 minutes ago, the monitor counts as down (the web interface keeps serving old problems when the server process stops). For other users this step is skipped.
- While healthy the Zabbix version is added to the message. Redirects are not followed; error messages never contain the token.

#### Icinga 2 {#icinga2}

Each check reads the Icinga 2 REST API (default port 5665): first `GET /v1/status/IcingaApplication`, then `GET /v1/objects/hosts` and, for problem services only, `GET /v1/objects/services?filter=service.state!=0`; credentials are sent with Basic auth. Create a separate `ApiUser` in `api-users.conf`; `permissions = [ "status/query", "objects/query/Host", "objects/query/Service" ]` is enough. When only the host is given `:5665` is added. The certificate is usually signed by Icinga's own CA; turn off TLS verification if that CA is not trusted.

- A host whose `state` is 1 counts as DOWN (UNREACHABLE when `last_reachable` is false) and a service in state 2 as CRITICAL; with **Count WARNING services as problems too** a service in state 1 (WARNING) does as well. When the count exceeds **Max problems** (default 0) the monitor counts as down and the first 5 names are noted as `host (DOWN)` or `host / service (CRITICAL)`.
- Acknowledged (`acknowledgement`) problems and problems in scheduled downtime (`downtime_depth`) are ignored while **Count acknowledged and downtime problems too** is off and counted separately in the message; WARNING and UNKNOWN services are counted in the message too.
- The **Hosts to watch** filter (comma separated, a trailing `*` means prefix) filters hosts and their services; if none match, the monitor counts as down.
- While running, the Icinga version is added to the message. Redirects are not followed; error messages never contain the password.

#### Checkmk {#checkmk}

Each check reads the Checkmk REST API (`<site address>/check_mk/api/1.0`): first `GET /version`, then `GET /domain-types/host/collections/all` and, for problem services only, `GET /domain-types/service/collections/all` with a `query` filter (`state != 0`); credentials are sent as `Authorization: Bearer <user> <secret>`. Include the site name in the address (e.g. `https://checkmk.example.com/mysite`). Create a separate automation user (automation secret) for monitoring; it only needs to see hosts and services, no write permission.

- A host in `state` 1 counts as DOWN and 2 as UNREACHABLE; a service in state 2 counts as CRIT; with **Count WARN services as problems too** a service in state 1 (WARN) does as well. When the count exceeds **Max problems** (default 0) the monitor counts as down and the first 5 names are noted as `host (DOWN)` or `host / service (CRIT)`.
- Acknowledged (`acknowledged`) problems and problems in scheduled downtime (`scheduled_downtime_depth`) are ignored while **Count acknowledged and downtime problems too** is off and counted separately in the message; WARN and UNKNOWN services are counted in the message too.
- The **Hosts to watch** filter (comma separated, a trailing `*` means prefix) filters hosts and their services; if none match, the monitor counts as down.
- While running, the Checkmk version and edition (e.g. `2.3.0p20 cre`) are added to the message. Redirects are not followed; error messages never contain the secret.

#### Home Assistant {#homeassistant}

Each check reads the Home Assistant REST API: first `GET /api/` (the reply must be `API running.`), then `GET /api/config` (version) and `GET /api/states`; credentials are sent as `Authorization: Bearer <token>`. Create the long-lived access token on the **Security** tab of the Home Assistant profile page; since only reads are made, creating it for a separate non-admin user is recommended.

- Entities in state `unavailable` count as unavailable; with **Count entities in unknown state too** those in `unknown` do as well. When the count exceeds **Max unavailable entities** (default 0) the monitor counts as down and the first 5 entity ids are written to the message.
- Most installations have a few permanently unavailable entities, so use the **Entities to watch** filter (comma separated, a trailing `*` means prefix; e.g. `sensor.*, light.living_room`) or a limit; if no entity matches the filter the monitor counts as down.
- Home Assistant in recovery mode (`recovery_mode`: entered when the configuration cannot be read; the API answers but integrations are not loaded) counts as down.
- No service is called. While running, the Home Assistant version is added to the message. Redirects are not followed; error messages never contain the token.

#### Tailscale {#tailscale}

Each check reads `GET /api/v2/tailnet/{tailnet}/devices` on the Tailscale admin API with the token in the `Authorization: Bearer` header. Create an API access token in the admin console under **Settings > Keys** (`tskey-api-...`, valid for at most 90 days) or use an access token of an OAuth client with the `devices:core:read` scope. An empty tailnet means `-` (the token's own tailnet).

- Devices that are not connected to the control server (`connectedToControl` false) and were last seen longer ago than **Offline grace period** (default 10 min) are offline. When their number exceeds **Maximum offline devices** (default 0) it counts as down and the first five device names go into the message.
- Unauthorized devices and devices shared in from another tailnet (`isExternal`) are not counted. **Devices**: optional, comma separated names, a trailing `*` means prefix. **Tags**: optional ACL tags (the `tag:` prefix is added automatically). Counts as down when no device matches the filter.
- Devices whose key expires in fewer days than **Key expiry warning** (default 7, 0 off) are listed in the message; with **Count expiring keys as an outage** they count as down. Devices with key expiry disabled are skipped.
- Read only. Redirects are not followed; the token never appears in the message.

#### Headscale {#headscale}

Each check reads `GET /api/v1/node` on the Headscale server with the API key in the `Authorization: Bearer` header. Create the key on the server with `headscale apikeys create --expiration 365d`; an expired key is rejected and the monitor goes down. When the number of nodes whose `online` value is false exceeds **Maximum offline nodes** (default 0) it counts as down and the first five node names go into the message.

- **Nodes**: optional, comma separated node names (`givenName` or machine name); a trailing `*` means prefix. **Users**: optional, comma separated Headscale user names. Counts as down when no node matches the filter.
- Nodes whose key has expired (`expiry` in the past) are not counted as offline; their number is noted in the message. With **Count expired nodes as down** they count too.
- Read only, nodes are never changed. Redirects are not followed; the key never appears in the message.

#### Wazuh {#wazuh}

Each check logs in to the Wazuh server API (default port 55000) with `POST /security/user/authenticate` using the username and password to obtain a short-lived token, then reads `GET /manager/status`, `GET /agents` and `GET /`. Create a separate API user bound to the `readonly` role for monitoring (`agent:read`, `manager:read`).

- When one of the core manager processes (`wazuh-analysisd`, `wazuh-remoted`, `wazuh-db`, `wazuh-modulesd`, `wazuh-execd`, `wazuh-monitord`, `wazuh-logcollector`, `wazuh-syscheckd`) is not `running` it counts as down; processes that depend on configuration (agentlessd, integratord, maild, clusterd) are ignored.
- When the number of agents other than the manager (000) that are `disconnected` or `never_connected` exceeds **Maximum disconnected agents** (default 0) it counts as down and the first five names are noted. With **Ignore never connected agents** the `never_connected` ones are only counted in the message.
- **Agents**: optional, comma separated agent names; a trailing `*` means prefix. Counts as down when no agent matches the filter.
- Read only. While up, the API version is added to the message. Wazuh returns an empty agent list instead of an error to a user without `agent:read`; this counts as down. Use the server API address, not the web dashboard (443). Redirects are not followed; the password and token never appear in the message.

#### Nginx Proxy Manager {#npm}

Each check logs in to the Nginx Proxy Manager API (admin port, default 81) with `POST /api/tokens` using the email address and password to obtain a short-lived token, then reads `GET /api/nginx/proxy-hosts` and `GET /api/nginx/certificates`. Create a separate user for monitoring that can only view proxy hosts and certificates and has two-factor authentication off. In the user's permissions, item visibility must be "All Items": with a user that sees only its own items and has no proxy host, the monitor counts as down.

- When the number of enabled proxy hosts whose `meta.nginx_online` is false (nginx could not load their configuration) exceeds **Maximum offline proxy hosts** (default 0) it counts as down; the first five domain names and the nginx error go into the message. Disabled proxy hosts are not counted.
- When a certificate used by the counted proxy hosts expires in fewer than **Minimum certificate days left** days (default 7, 0 turns it off) or has already expired, it counts as down; the nearest expiry is noted in the message.
- **Domains**: optional, comma separated domain names; a trailing `*` means prefix. Counts as down when no proxy host matches the filter.
- Read only. While up, the version (`GET /api/`) is added to the message. Redirects are not followed; the password and token never appear in the message.

#### authentik {#authentik}

Each check reads authentik's unauthenticated `GET /-/health/live/` and `GET /-/health/ready/` endpoints; anything other than 200 or 204 counts as down (ready returns 503 when the database or cache is unreachable).

- **API token**: optional. Create a token with intent API under Directory > Tokens, owned by a user who can view outposts and system info. When set, outposts are read from `GET /api/v3/outposts/instances/` and the last seen time of each from `.../{id}/health/`; an outpost never seen or not seen within the **Last seen limit** (default 5 min) counts as not connected. When more outposts than **Max not connected outposts** (default 0) are not connected the monitor is down and the first 5 names go into the message. When `GET /api/v3/admin/workers/` reports no running worker the monitor is down; the version and available update from `GET /api/v3/admin/version/` go into the message.
- **Outposts**: optional, comma separated outpost names; a trailing `*` means prefix (e.g. `ldap*`). When no outpost matches the filter the monitor is down.
- Read only. Redirects are not followed; the token is never written to the message.

#### Jellyfin {#jellyfin}

Each check reads Jellyfin's unauthenticated `GET /health` endpoint; it counts as down when the reply is not 200 with `Healthy`. Without a key the version from `GET /System/Info/Public` goes into the message. The dashboard address copied from the browser (`/web/#/home`) works too.

- **API key**: optional. In Jellyfin create a key under Dashboard > API Keys. When set, `GET /System/Info` gives the version and pending restart, and `GET /ScheduledTasks` the scheduled tasks (library scan, metadata refresh...); when the number of tasks whose last run is `Failed` or `Aborted` exceeds **Maximum failed tasks** (default 0) it counts as down and the first five task names go into the message.
- **Tasks**: optional, comma separated task names or keys (e.g. `RefreshLibrary`); a trailing `*` means prefix. Counts as down when no task matches the filter.
- **Count a pending restart as down**: when on, a server waiting for a restart after an update or plugin install counts as down; when off it is only noted in the message.
- Read only. Redirects are not followed; the key never appears in the message.

#### Emby {#emby}

Each check reads Emby's unauthenticated `GET /emby/System/Info/Public` endpoint; it counts as down when the reply is not 200 with JSON carrying a version, and the version goes into the message. A trailing `/emby` or `/web` in the address is trimmed.

- **API key**: optional. In Emby create a key under Settings > Advanced > API Keys (sent in the `X-Emby-Token` header). When set, `GET /emby/System/Info` gives a pending restart and `GET /emby/ScheduledTasks` the scheduled tasks; when the number of tasks whose last run is `Failed` or `Aborted` exceeds **Maximum failed tasks** (default 0) it counts as down and the first five task names go into the message.
- **Tasks**: optional, comma separated task names or keys (e.g. `RefreshLibrary`); a trailing `*` is a prefix. When empty, hidden tasks are not counted; a hidden task (e.g. server backup) counts when named. When no task matches the filter it counts as down.
- **Count a pending restart as down**: when on, a server waiting for a restart counts as down; when off it is only noted in the message.
- Read only. Redirects are not followed; the key never appears in the message.

#### Plex {#plex}

Each check reads Plex Media Server's unauthenticated `GET /identity` endpoint (JSON); it counts as down when the reply is not 200 with a `MediaContainer` carrying a version, and the version goes into the message. A page address copied from the browser (`/web/index.html#!/...`) is reduced to the root; the default port is 32400.

- **Token (X-Plex-Token)**: optional, the server owner's token (sent in the `X-Plex-Token` header). When set, `GET /status/sessions` gives the active stream and transcode counts and `GET /updater/status` a pending update, both written to the message; an unreadable update endpoint is ignored.
- While Plex updates its database on start after an upgrade (HTTP 503) it counts as down; the message gives the progress percentage.
- **Maximum streams**: 0 is off. Counts as down when the number of active streams exceeds this; needs a token.
- Read only. Redirects are not followed; the token never appears in the message.

#### Kopia {#kopia}

Each check reads `GET /api/v1/control/sources` from the `kopia server` control API (when it returns 404 the UI endpoint `/api/v1/sources` is tried). The last snapshot of every source is examined: a source is stale when it has none or it started longer ago than **Maximum age** (default 26 hours), and has errors when the snapshot reports file errors (`errorCount` or `numFailed`). When the number of stale and failing sources exceeds **Maximum problem sources** (default 0) it counts as down and the first 5 sources are noted as `user@host:path`. It also counts as down when there are no sources at all or the server is not connected to a repository. Sources of other machines in the same repository are listed too.

- **Control user / password**: the `--server-control-username` (`server-control` when empty) and `--server-control-password` values given when starting the server; sent as basic auth.
- **Sources**: optional, comma separated paths or `user@host:path`; a trailing `*` means prefix. Counts as down when no source matches the filter.
- Turn on **Skip certificate verification** when the Kopia server uses a self-signed certificate.
- Read only. Redirects are not followed; the password never appears in the message.

#### UrBackup {#urbackup}

Each check uses the JSON endpoint of the UrBackup web interface (`<address>/x?a=...`): an unauthenticated login is tried first; when anonymous access is off, a session is opened with the username and password using the same salted hash as the web interface, then the client status list (`a=status`) is read. A client is stale when it has no file backup or the last one is older than **Maximum age** (default 26 hours), and has errors when the last backup failed (`file_ok` false). When the number of stale and failed clients exceeds **Maximum problem clients** (default 0) the monitor counts as down and the first 5 clients are noted in the message. Clients pending deletion are ignored; having no clients at all also counts as down.

- **Username / password**: an UrBackup user (Settings > Users) allowed to view status; may be left empty when anonymous access is enabled.
- **Clients**: optional, comma separated client names; a trailing `*` means prefix. Counts as down when no client matches the filter.
- **Also check image backups**: when on, the image backup age and result (`image_ok`) are counted too; leave off if some clients take no image backups.
- Read only. Redirects are not followed; the password never appears in the message.

#### Duplicati {#duplicati}

The REST API of Duplicati 2.1 and later is used: when a password is given an access token is obtained with `POST /api/v1/auth/login`, then `GET /api/v1/backups` is read. A backup job is stale when its last backup (`LastBackupFinished`, otherwise `LastBackupDate`) is missing or older than **Maximum age** (default 26 hours), and failed when its last error time (`LastErrorDate`) is newer than the last backup. When the number of stale and failed jobs exceeds **Maximum problem jobs** (default 0) it counts as down and the first 5 job names are noted. It also counts as down when there are no jobs at all.

- **Web UI password**: the Duplicati web UI password. Can be left empty when the UI has no password.
- **Backup jobs**: optional, comma separated job names or IDs; a trailing `*` means prefix. Counts as down when no job matches the filter.
- The old Duplicati 2.0.x API is not supported (HTTP 404 message).
- Read only. Redirects are not followed; the password and token never appear in the message.

#### Speedtest Tracker {#speedtest}

The latest result is read from the Speedtest Tracker 1.x API with `GET /api/v1/results/latest` (Bearer API token). Counts as down when the latest test failed (`status` failed) or is older than **Maximum age** (default 24 hours); this also reveals stopped scheduled tests. Download and upload are compared in Mbps (`download_bits`, otherwise `download` x 8) and ping in ms against the limits; a limit of 0 turns that check off. When the latest record is not finished yet (queued or running), the last finished test is evaluated, so a stopped queue worker shows up as an old result. With no finished test at all it counts as up.

- **API token**: a token with `results:read` from Speedtest Tracker > API Tokens (required).
- **Minimum download / upload (Mbps)**, **Maximum ping (ms)**: optional limits.
- The old API of versions before 1.0 is not supported (HTTP 404 message).
- Read only. Redirects are not followed; the token never appears in the message.

#### Traccar {#traccar}

Devices are read from the REST API of the Traccar GPS tracking server with `GET /api/devices` (Bearer when an API token is given, otherwise Basic with email and password). Counts as down when the number of enabled devices whose status is not `online` (`offline`, `unknown`) exceeds **Maximum offline devices** (default 0); the first 5 device names are written to the message. The version from the unauthenticated `GET /api/server` endpoint is added to the message.

- **API token** or **User (email)** + **Password**: a Traccar user that can see the devices. For an administrator only the devices linked to that user are listed.
- **Devices**: comma separated names or unique ids (IMEI); a trailing `*` matches a prefix. Empty means all enabled devices.
- **Group**: only devices in the group with this name (`/api/groups`); a missing group counts as down.
- Read only. Redirects are not followed; the password and token never appear in the message.

#### qBittorrent {#qbittorrent}

Torrent states are read from the qBittorrent WebUI API v2 with `GET /api/v2/torrents/info`. Counts as down when the number of torrents in state `error` or `missingFiles` exceeds **Maximum torrents in error** (default 0); the first 5 names are written to the message. When **Maximum stalled downloads** is above 0, the number of torrents in `stalledDL` exceeding it also counts as down. The version from `GET /api/v2/app/version` is added to the message.

- **User name** + **Password**: WebUI user; a session is opened with `POST /api/v2/auth/login`. Can be left empty when qBittorrent bypasses authentication for the panel's address (Options > Web UI > Bypass authentication).
- **Category**: only torrents in this category. Counts as down when the category does not exist in qBittorrent.
- Read only. Redirects are not followed; the password never appears in the message. Many failed logins get the IP banned by qBittorrent: update the monitor when you change the password.

#### Transmission {#transmission}

Torrent error states are read from the Transmission RPC (`POST /transmission/rpc`) with `torrent-get` (fields `id,name,error,errorString`). Counts as down when the number of torrents with a non-zero `error` (tracker warning, tracker error or local error) exceeds **Maximum torrents in error** (default 0); the first 5 names are written to the message. The version from `session-get` is shown in the message. The CSRF handshake is handled automatically: the first request receives HTTP 409 with `X-Transmission-Session-Id` and is repeated with that header.

- **Address**: e.g. `http://10.0.0.5:9091`; `/transmission/rpc` is added when only the server address (or the `/transmission/web` page) is given. A custom `rpc-url` path is kept as entered.
- **User name** + **Password**: Basic authentication when `rpc-authentication-required` is on. When `rpc-whitelist-enabled` is on, the panel's address must be on the whitelist (otherwise HTTP 403).
- Read only. Redirects are not followed; the password never appears in the message.

#### NZBGet {#nzbget}

`version`, `status` and `history` are read from the NZBGet JSON-RPC (`POST /jsonrpc`). Counts as down when the number of downloads ending with a `FAILURE/*` status within the **Time window** (default 24 hours) exceeds **Maximum failed downloads** (default 0); the first 5 names appear in the message. With **Minimum free disk** (MB, 0 = off) it also counts as down when free space in the download folder drops below it, and with **Treat paused downloading as down** when NZBGet has paused downloading. Queue size and free disk appear in the message.

- **Address**: e.g. `http://10.0.0.5:6789`; `/jsonrpc` is added automatically.
- **User name** + **Password**: `ControlUsername`/`ControlPassword` or the read-only `RestrictedUsername`/`RestrictedPassword` (Basic authentication).
- Read only. Redirects are not followed; the password never appears in the message.

#### Bazarr {#bazarr}

`GET /api/system/health` (health issues) and `GET /api/system/status` (version) are read from the Bazarr API; the key is sent in the `X-API-KEY` header. Counts as down when the number of issues outside **Ignored objects** exceeds **Maximum health issues** (default 0); the first 5 issues appear in the message.

- **Address**: e.g. `http://10.0.0.5:6767`; include the URL Base if one is set (e.g. `http://server/bazarr`).
- **API key**: the key under Settings > General > Security.
- **Ignored objects**: comma-separated parts of object names, e.g. `OpenSubtitles` (case insensitive).
- Read only. Redirects are not followed; the key never appears in the message.

#### Matrix Synapse {#synapse}

Counts as down when the unauthenticated `GET /health` does not answer `OK`; the version is read from `GET /_matrix/federation/v1/version` (skipped when federation is off). With an **Admin token**, `GET /_synapse/admin/v1/federation/destinations` is read page by page; federation servers whose last send failed (`failure_ts` set) are counted and the first 5 appear in the message. With **Maximum failing servers** 0 (default) this is informational only; above 0, the monitor is down when the count exceeds it.

- **Address**: the client listener, e.g. `https://matrix.example.com` or `http://10.0.0.5:8008`.
- **Admin token**: the access token of a server admin account (Element > Settings > Help & About). If the reverse proxy blocks `/_synapse/admin`, use the internal address.
- Read only. Redirects are not followed; the token never appears in the message.

#### Deluge {#deluge}

Signs in to the Deluge web UI JSON-RPC (`POST /json`) with the password and reads `web.connected`, `core.get_torrents_status` and `core.get_free_space`. Counts as down when the web UI is not connected to the daemon or when the number of torrents in `Error` state exceeds **Maximum torrents in error** (default 0); the first 5 names appear in the message. With **Minimum free disk** (MB, 0 = off) it also counts as down when free space in the download folder drops below it. Version (`daemon.info`), torrent count and free disk appear in the message.

- **Address**: e.g. `http://10.0.0.5:8112`; `/json` is added automatically.
- **Web UI password**: the password used to sign in to the Deluge web UI.
- Read only. Redirects are not followed; the password never appears in the message.

#### aria2 {#aria2}

Reads `aria2.getVersion`, `aria2.getGlobalStat` and `aria2.tellStopped` from the aria2 JSON-RPC endpoint (`POST /jsonrpc`; with a secret, the first parameter is `token:<secret>`). Counts as down when the number of downloads that ended with an error (`status: error`) among the most recently stopped **Downloads to inspect** (default 100) exceeds **Maximum failed downloads** (default 0); the first 5 names and the aria2 error code appear in the message. When finished downloads are purged from the aria2 session (`aria2.removeDownloadResult`, `--max-download-result`) the count drops too.

- **Address**: e.g. `http://10.0.0.5:6800`; `/jsonrpc` is added automatically.
- **Secret token**: the value of `--rpc-secret`; leave empty if it is not set.
- Read only. Redirects are not followed; the token never appears in the message.

#### WordPress {#wordpress}

The site name is read from the REST root (`GET /wp-json/`, or `?rest_route=/` when pretty permalinks are off); no answer or a non-WordPress answer counts as down. With a **Username** and **Application password** the Site Health tests (`/wp-json/wp-site-health/v1/tests/...`: background updates, loopback request, HTTPS status, WordPress.org connection, authorization header, page cache) are read. A test with a **critical** result counts as down; **recommended** results appear in the message. Tests missing in the installed version are skipped (WordPress 5.6 and later).

- **Site address**: e.g. `https://example.com`; `/wp-json` is added automatically. Redirects are not followed, enter the final site address.
- **Application password**: Users > Profile > Application Passwords; an administrator account is required. The account password is not used.
- Read only; the password is never written to the message.

#### cPanel / WHM {#cpanel}

Reads the service status endpoint of the WHM API (`GET /json-api/servicestatus?api.version=1`, header `Authorization: whm <user>:<token>`). Counts as down when a service that is installed, enabled and monitored by WHM (chkservd) is not running; the first five stopped services are named in the message.

- **WHM address**: usually `https://<server>:2087`; a trailing `/json-api` is removed. Redirects are not followed. For a self-signed certificate choose **Skip certificate verification**.
- **API token**: WHM > Development > Manage API Tokens. **WHM user** defaults to `root`; the token must belong to this user.
- **Services**: comma-separated names (e.g. `httpd, exim, mysql`). When set, only these are checked; a service that is not installed or not found also counts as down.
- Read only; the token is never written to the message.

#### Plesk {#plesk}

Sends `<server><get><services_state/></get></server>` to the Plesk XML API (`POST /enterprise/control/agent.php`, header `KEY: <API key>`). Counts as down when a service is in the `stopped` state; the first five stopped services are named in the message. Services that are not installed (`none`) or in the `unknown` state are not counted when no filter is set.

Plesk keeps the PHP-FPM service of a PHP version that no site uses stopped. A stopped PHP-FPM service (e.g. `plesk-php83-fpm`) is therefore not a failure when no filter is set and is only mentioned in the message; add it to the filter to watch it.

- **Plesk address**: usually `https://<server>:8443`; a panel address copied from the browser (e.g. `/login_up.php`, `/smb/...`, `/admin/...`) is reduced to the root. The API does not work over `http://` (8880). Redirects are not followed. For a self-signed certificate choose **Skip certificate verification**.
- **API key**: created on the server with `plesk bin secret_key -c -ip-address <Bekci IP>`. The key carries administrator rights and is only valid from that IP.
- **Services**: comma-separated service ids or names (e.g. `web, smtp, dns`). When set, only these are checked; any state other than `running`, or a service that is not found, counts as down.
- If you stopped a service on purpose (e.g. the nginx reverse proxy), list the services to watch in the filter; otherwise the monitor stays down.
- Plesk needs a few seconds to build the service list (3-7 s in our test); set the timeout to at least 20 seconds.
- While Plesk is starting or updating it is in maintenance mode; the monitor is down during that time and says why in the message.
- Read only; the key is never written to the message.

#### HestiaCP {#hestia}

Asks the HestiaCP API for the service list (`POST /api/`, form fields `hash=<access>:<secret>`, `cmd=v-list-sys-services`, `arg1=json`). Counts as down when a service's `STATE` is not `running`; the first five stopped services are named in the message.

- **HestiaCP address**: usually `https://<server>:8083`; a copied panel address (`/list/server/`, `/login/`) and `/api` are reduced to the root. Redirects are not followed. For a self-signed certificate choose **Skip certificate verification**.
- **Access / secret key**: the key must belong to the admin user. HestiaCP's built-in permission sets do not include the service list command; as root on the server, first create a set with only this command, then the key, and add Bekci's IP to the allow list (`<admin>`: the admin username chosen at install). Logging in with the admin password is not supported.

  ```bash
  printf "ROLE='admin'\nCOMMANDS='v-list-sys-services'\n" > /usr/local/hestia/data/api/bekci
  /usr/local/hestia/bin/v-add-access-key <admin> bekci bekci json
  /usr/local/hestia/bin/v-add-sys-api-ip <Bekci IP>
  ```

- **Services**: comma-separated service names (e.g. `nginx, exim4, mariadb`). When set, only these are checked; a service that is not found also counts as down. When the HestiaCP firewall is off, `iptables` shows as stopped; exclude it with the filter if that is intentional.
- Read only; the secret key is never written to the message.

#### DirectAdmin {#directadmin}

Asks the DirectAdmin API for the service list (`GET /CMD_API_SHOW_SERVICES?json=yes`, Basic auth). The response may be JSON or `name=STATUS&...`; both are read. Counts as down when a service's status is not `ON`/`running`; the first five stopped services are named in the message.

- **DirectAdmin address**: usually `https://<server>:2222`; a trailing `/CMD_...` is removed. Redirects are not followed. For a self-signed certificate choose **Skip certificate verification**.
- **Admin username / login key**: an admin-level user is required. Creating a key on the **Login Keys** page that only allows `CMD_API_SHOW_SERVICES` is recommended; the password also works.
- **Services**: comma-separated service names (e.g. `httpd, exim, named`). When set, only these are checked; a service that is not found also counts as down. Exclude services you have deliberately turned off in DirectAdmin with the filter.
- Read only; the login key is never written to the message.

#### Azure DevOps agent pool {#azure-agents}

Reads the agents of a pool from the Azure DevOps API (`GET <organization>/_apis/distributedtask/pools/<id>/agents`; when a pool name is given, the ID is looked up first with `pools?poolName=`). Counts as down when an enabled agent is offline; the first five are named in the message. Disabled agents are not counted. When up, the message gives the online and busy (running a job) counts.

- **Organization address**: `https://dev.azure.com/<organization>` for Azure DevOps Services, `https://<server>/tfs/<collection>` for Azure DevOps Server.
- **Agent pool**: pool name (e.g. `Default`) or numeric ID.
- **Personal access token (PAT)**: the **Agent Pools (Read)** scope is enough. With an invalid token Azure redirects to its sign-in page; the message reports this as a rejected token.
- **Agents**: comma-separated names. When set, each must exist, be enabled and be online.
- **Minimum online**: with 0 every enabled agent must be online. For autoscaled pools (VMSS) enter the minimum number that must be online.
- Read only; the token is never written to the message and redirects are not followed.

#### Azure Pipelines build result {#azure-pipeline}

Reads the last 20 finished builds from the Azure DevOps API (`GET <organization>/<project>/_apis/build/builds?definitions=<id>&statusFilter=completed`; when a pipeline name is given, the ID is looked up first with `build/definitions?name=`). If the last finished build is `failed`, the monitor is down; the message gives the pipeline, build number, result and how long ago it finished. Running builds are not waited for.

- **Organization address**: `https://dev.azure.com/<organization>` for Azure DevOps Services, `https://<server>/tfs/<collection>` for Azure DevOps Server. A pasted project or pipeline page address is reduced to the organization.
- **Project**: the Azure DevOps project name.
- **Pipeline**: the name or numeric ID (`definitionId` in the address); for a pipeline in a folder, `folder\name`. The address of the pipeline page can be pasted too.
- **Branch**: empty means all branches, pull request builds are not counted; `main` or the full `refs/heads/main` both work.
- **Personal access token (PAT)**: optional for public projects; for private projects the **Build (Read)** scope is enough.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly pipeline). 0 = off.
- **Count partially succeeded as failure**: when off, `partiallySucceeded` counts as up; the result is shown in the message.
- **Count cancelled runs as failures**: when off, `canceled` builds are skipped and the result before them is used.
- Read-only; the token never appears in messages and redirects are not followed.

#### Buildkite agents {#buildkite-agents}

The organization's agents are read from the Buildkite REST API (`GET /v2/organizations/<org>/agents`, page by page). Buildkite only returns connected agents in this list; an agent that loses its connection drops out. So a named agent missing from the list counts as disconnected. An agent that is `stopping` does not count as connected either. When up, the message shows the number of connected and busy (running a job) agents.

- **Organization slug**: the name in `buildkite.com/<org>`.
- **API access token**: Personal Settings > API Access Tokens; the `read_agents` scope is enough.
- **Meta filter**: comma-separated `key=value` pairs (e.g. `queue=deploy`). If set, only agents carrying all of them are evaluated; with no matching connected agent the monitor is down.
- **Agents**: comma-separated names. If set, each must be connected.
- **Minimum connected**: if 0, at least one agent must be connected and none may be stopping. For autoscaled queues, enter how many agents you need at minimum.
- Read-only; the token is never written to the message, redirects are not followed.

#### Buildkite build result {#buildkite-build}

The latest builds of the pipeline are read from the Buildkite REST API (`GET /v2/organizations/<org>/pipelines/<pipeline>/builds`). If the last finished build is `failed`, the monitor is down; the message gives the pipeline, the build number, how long ago it finished and the first line of the commit message. Running (`running`, `failing`), blocked and skipped builds are not waited for; pull request builds are not counted.

- **Organization slug**: the name in `buildkite.com/<org>`.
- **Pipeline**: the pipeline slug; if you paste a pipeline or build address, the slug is extracted.
- **Branch**: empty = all branches; otherwise only builds of that branch.
- **API access token**: Personal Settings > API Access Tokens; the `read_builds` scope is enough.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly scheduled build). 0 = off.
- **Count canceled builds as failure**: when off, `canceled` builds are skipped and the result before them is used.
- Read-only; the token is never written to the message and redirects are not followed.

#### Bitrise build result {#bitrise-build}

The latest builds of the app are read from the Bitrise API (`GET /v0.1/apps/<app>/builds`). If the last finished build failed (`status` 2), the monitor is down; the message gives the app, the build number, how long ago it finished and the first line of the commit message. Running builds are not waited for; pull request builds are not counted.

- **App slug**: the name in `app.bitrise.io/app/<slug>`; if you paste an app address, the slug is extracted.
- **Workflow**: empty = all workflows; otherwise only builds of the workflow with this name (e.g. `primary`).
- **Branch**: empty = all branches; otherwise only builds of that branch.
- **Personal access token**: Profile settings > Personal access tokens; sent in the `Authorization` header.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly scheduled build). 0 = off.
- **Count aborted builds as failure**: when off, aborted builds (`status` 3 and 4) are skipped and the result before them is used; when on, the abort reason is shown in the message.
- Read-only; the token is never written to the message and redirects are not followed.

#### Bamboo build result {#bamboo-build}

The latest results of the plan are read from the Bamboo Data Center / Server REST API (`GET /rest/api/latest/result/<PROJECT-PLAN>`, or `.../branch/<branch>` when a branch is set). If the last finished build failed (`Failed`), the monitor is down; the message gives the plan, the build number, how long ago it finished and the test summary (e.g. `2 of 30 failed`). Running builds are not waited for; stopped builds or builds with an `Unknown` result are skipped.

- **Bamboo address**: root address of the server, including a context path (e.g. `https://ci.example.com/bamboo`).
- **Plan key**: in `PROJECT-PLAN` form; if you paste a plan or build address (`/browse/PROJ-PLAN-12`), the key is extracted.
- **Branch**: empty = the main plan; otherwise only builds of that plan branch.
- **Username** and **Access token / password**: with an empty username the token is sent as a personal access token in the `Authorization: Bearer` header (Bamboo 6.10+; Profile > Personal access tokens, read-only is enough). With a username, Basic sign-in with username and password is used. The user needs view permission on the plan.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly scheduled build). 0 = off.
- Read-only; the token is never written to the message and redirects are not followed.

#### Buddy.Works pipeline result {#buddy-pipeline}

The latest runs of the pipeline are read from the Buddy.Works REST API (`GET /workspaces/<workspace>/projects/<project>/pipelines/<id>/executions`). If the last finished run failed (`FAILED`), the monitor is down; the message gives the project, the pipeline, the run ID, how long ago it finished and the first line of the commit message. Running executions are not waited for; runs that were not executed (`NOT_EXECUTED`, `SKIPPED`) are skipped.

- **Workspace**, **Project** and **Pipeline ID**: if you paste the pipeline address from the browser (`https://app.buddy.works/<workspace>/<project>/pipelines/pipeline/123`) into the ID field, all three are extracted.
- **Branch**: empty = all branches; otherwise only runs of that branch (for wildcard branch pipelines).
- **Access token**: a personal access token from Profile > API Tokens, the `EXECUTION_INFO` scope is enough; sent in the `Authorization: Bearer` header.
- **Count terminated runs as failures**: when off, terminated (`TERMINATED`) runs are skipped.
- **Maximum age (hours)**: down if the last finished run is older than this (26 for a nightly scheduled pipeline). 0 = off.
- **API address**: empty = `https://api.buddy.works`; EU region `https://api.eu.buddy.works`, self-hosted `https://<server>/api`.
- Read-only; the token is never written to the message and redirects are not followed.

#### AWS CodePipeline result {#aws-codepipeline}

The latest executions of the pipeline are read from the AWS CodePipeline API (`ListPipelineExecutions`; the request is signed with AWS Signature Version 4). If the last finished execution failed (`Failed`), the monitor is down; the message gives the pipeline, the first 8 characters of the execution ID, how long ago it finished and the first line of the source commit message. Running (`InProgress`, `Stopping`), superseded (`Superseded`) and cancelled (`Cancelled`) executions are not waited for.

- **Pipeline name** and **Region**: if you paste the pipeline address from the console (`.../codepipeline/pipelines/<name>/view?region=eu-central-1`) into the name field, both are extracted.
- **Access key ID** and **Secret access key**: an IAM user with only the `codepipeline:ListPipelineExecutions` permission is enough. The **Session token** is only needed for temporary credentials (STS).
- **Count stopped executions as failures**: when off, stopped (`Stopped`) executions are skipped; when on, the message also gives the stop reason.
- **Maximum age (hours)**: down if the last finished execution is older than this (26 for a nightly scheduled pipeline). 0 = off.
- **Endpoint**: empty = `https://codepipeline.<region>.amazonaws.com` (`.amazonaws.com.cn` in the China regions); fill in for a VPC or FIPS endpoint.
- Read-only; the keys are never written to the message and redirects are not followed.

#### AWS CodeBuild result {#aws-codebuild}

The latest builds of the project are read from the AWS CodeBuild API (`ListBuildsForProject` newest first, then `BatchGetBuilds` for the first 20 builds; the requests are signed with AWS Signature Version 4). If the last finished build failed (`FAILED`, `FAULT`) or timed out (`TIMED_OUT`), the monitor is down; the message gives the project, the build number, how long ago it finished and the failed phase with its reason (e.g. `BUILD: COMMAND_EXECUTION_ERROR: ...`). Running builds (`IN_PROGRESS`) are not waited for.

- **Project name** and **Region**: if you paste the project address from the console (`.../codebuild/<account>/projects/<name>/history?region=eu-central-1`) into the name field, both are extracted.
- **Access key ID** and **Secret access key**: an IAM user with only the `codebuild:ListBuildsForProject` and `codebuild:BatchGetBuilds` permissions is enough. The **Session token** is only needed for temporary credentials (STS).
- **Count stopped builds as failures**: when off, stopped (`STOPPED`) builds are skipped.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly scheduled build). 0 = off.
- **Endpoint**: empty = `https://codebuild.<region>.amazonaws.com` (`.amazonaws.com.cn` in the China regions); fill in for a VPC or FIPS endpoint.
- Read-only; the keys are never written to the message and redirects are not followed.

#### AWS CodeDeploy result {#aws-codedeploy}

The latest deployments of the deployment group are read from the AWS CodeDeploy API (`ListDeployments` with finished statuses only, then `BatchGetDeployments` for the first 25 deployments, newest first by creation time; requests are signed with AWS Signature Version 4). If the latest finished deployment failed (`Failed`), the monitor is down; the message gives the application, the group, the deployment ID, how long ago it finished and the CodeDeploy error code with its message (e.g. `HEALTH_CONSTRAINTS: ...`). A stopped deployment (`Stopped`, e.g. automatic rollback or a manual stop) is down by default. Running deployments (`InProgress`, `Baking`, `Ready`) are not waited for.

- **Application**, **Deployment group** and **Region**: if you paste the deployment group address from the console (`.../codedeploy/applications/<application>/deployment-groups/<group>?region=eu-central-1`) into the application field, all three are extracted.
- **Access key ID** and **Secret access key**: an IAM user with only the `codedeploy:ListDeployments` and `codedeploy:BatchGetDeployments` permissions is enough. The **Session token** is only needed for temporary credentials (STS).
- **Do not count stopped deployments as failures**: when on, stopped deployments are skipped and the result before them is used.
- **Maximum age (hours)**: the monitor is down if the latest finished deployment is older than this. 0 = off.
- **Endpoint**: empty = `https://codedeploy.<region>.amazonaws.com` (`.amazonaws.com.cn` in the China regions); fill in for a VPC or FIPS endpoint.
- Read only; keys are never written to the message and redirects are not followed.

#### AWS Elastic Beanstalk environment health {#aws-beanstalk}

The status and health colour of the environment are read from the AWS Elastic Beanstalk API (`DescribeEnvironments`; the request is signed with AWS Signature Version 4). If the health is red (`Red`) or the environment was terminated (`Terminated`, `Terminating`), the monitor is down; the message shows the detailed health status (`Severe`, `Degraded`), the environment status and the application version. Grey (`Grey`, e.g. while an update runs) is waited out.

- **Environment**: the name (e.g. `web-prod`) or the `e-…` ID; if you paste the environment address from the console (`...#/environment/dashboard?environmentId=e-...`), the ID and region are extracted. The **Application name** is optional.
- **Access key ID** and **Secret access key**: an IAM user with only the `elasticbeanstalk:DescribeEnvironments` permission is enough. The **Session token** is only needed for temporary credentials (STS).
- **Count yellow health as a failure**: when off, yellow (`Yellow`) counts as up and is shown as a warning in the message.
- **Endpoint**: empty = `https://elasticbeanstalk.<region>.amazonaws.com` (`.amazonaws.com.cn` in the China regions); fill in for a VPC endpoint.
- Read-only; keys are never written to the message, redirects are not followed.

#### AWS Lambda function state {#aws-lambda}

The function configuration is read from the AWS Lambda API (`GetFunctionConfiguration`; the request is signed with AWS Signature Version 4). If the function is in a failed state (`State` `Failed`, e.g. its subnet or role was deleted) or its last code or configuration update failed (`LastUpdateStatus` `Failed`, e.g. the ECR image cannot be accessed), the monitor is down; the AWS reason code and description are written to the message. A function being prepared (`Pending`) or updated (`InProgress`) is waited for.

- **Function** and **Region**: if you paste the function ARN (`arn:aws:lambda:<region>:<account>:function:<name>[:<alias>]`) or the function address from the console (`.../lambda/home?region=eu-central-1#/functions/<name>`) into the function field, the name, region and alias (if any) are extracted.
- **Version or alias**: empty = `$LATEST`; if production uses an alias or a published version, enter it.
- **Access key ID** and **Secret access key**: an IAM user with only the `lambda:GetFunctionConfiguration` permission is enough. The **Session token** is only needed for temporary credentials (STS).
- **Inactive function is fine**: AWS marks a function that has not been invoked for a long time as `Inactive` and reactivates it on the first invocation. By default this state is down; if selected, it only appears in the message.
- **Endpoint**: empty = `https://lambda.<region>.amazonaws.com` (`.amazonaws.com.cn` in the China regions); fill in for a VPC or FIPS endpoint.
- Read-only; the function is not invoked, the keys are never written to the message and redirects are not followed.

#### AWS ECS service deployment {#aws-ecs}

The service is read from the AWS ECS API (`DescribeServices`; the request is signed with AWS Signature Version 4). If the primary deployment failed (`rolloutState` `FAILED`, e.g. the circuit breaker tripped), the monitor is down and the AWS reason is written to the message. If the deployment has finished but fewer tasks run than desired, it is down; the message gives the running/desired task count and the latest service event (e.g. `unable to place a task ...`). A deleted (`INACTIVE`) or shutting down (`DRAINING`) service is also down. A running deployment (`IN_PROGRESS`) is waited for.

- **Service**, **Cluster** and **Region**: if you paste the service address from the console (`.../ecs/v2/clusters/<cluster>/services/<service>/health?region=eu-central-1`) or the service ARN (`arn:aws:ecs:<region>:<account>:service/<cluster>/<service>`) into the service field, all three are extracted. Empty cluster = `default`.
- **Access key ID** and **Secret access key**: an IAM user with only the `ecs:DescribeServices` permission is enough. The **Session token** is only needed for temporary credentials (STS).
- **Maximum deployment duration (min)**: down if a running deployment takes longer than this (for stuck deployments without the circuit breaker). 0 = off.
- **Endpoint**: empty = `https://ecs.<region>.amazonaws.com` (`.amazonaws.com.cn` in the China regions); fill in for a VPC or FIPS endpoint.
- Read-only; the keys are never written to the message and redirects are not followed.

#### AWS CloudFormation stack status {#aws-cloudformation}

The stack status is read from the AWS CloudFormation API (`DescribeStacks`; requests are signed with AWS Signature Version 4). Failed states (`*_FAILED` such as `CREATE_FAILED`, `UPDATE_ROLLBACK_FAILED`), a rollback after creation (`ROLLBACK_COMPLETE`) and a deleted stack count as down; the message gives the reason reported by AWS. Operations in progress (`*_IN_PROGRESS`) are waited for.

- **Stack**: name (e.g. `web-prod`) or ARN; paste the stack address from the console (`...#/stacks/stackinfo?stackId=arn...`) to extract the ARN and region.
- **Access key ID** and **Secret access key**: an IAM user with only the `cloudformation:DescribeStacks` permission is enough. **Session token** is needed only for temporary (STS) credentials.
- **Count a rolled back update as down**: when off, `UPDATE_ROLLBACK_COMPLETE` (last update failed, the stack returned to its previous state) counts as up and is noted as a warning in the message.
- **Count template drift as down**: goes down when drift detection has run and resources were changed by hand (`DRIFTED`); Bekci does not start drift detection itself.
- **Endpoint**: empty uses `https://cloudformation.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; keys are never written to the message and redirects are not followed.

#### AWS CloudWatch alarm state {#aws-cloudwatch}

Alarm states are read from the AWS CloudWatch API (`DescribeAlarms`; requests are signed with AWS Signature Version 4). Metric and composite alarms are read together. Every alarm in `ALARM` state takes the monitor down; the message lists the first three alarm names with the reason reported by AWS (`StateReason`). A named alarm that cannot be found also counts as down.

- **Alarm names**: one name per line (commas also work), up to 100; paste the alarm address from the console (`...#alarmsV2:alarm/<name>`) to extract the name and region.
- **Alarm prefix**: instead of names; watches every alarm starting with this prefix (up to 500). Goes down when no alarm matches.
- **Access key ID** and **Secret access key**: an IAM user with only the `cloudwatch:DescribeAlarms` permission is enough. **Session token** is needed only for temporary (STS) credentials.
- **Count insufficient data as down**: when off, alarms in `INSUFFICIENT_DATA` state count as up and are noted in the message.
- **Endpoint**: empty uses `https://monitoring.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; keys are never written to the message and redirects are not followed.

#### AWS RDS DB instance state {#aws-rds}

DB instance states are read from the AWS RDS API (`DescribeDBInstances`; requests are signed with AWS Signature Version 4). `available` counts as up. `failed`, `storage-full`, `incompatible-*`, `inaccessible-encryption-credentials`, `restore-error`, `insufficient-capacity` and `deleting` take the monitor down; the message lists the first three instances with their state. Transitional states such as backing up, modifying, maintenance and rebooting are waited out and noted in the message. A named instance that cannot be found also counts as down.

- **DB instances**: one instance identifier per line (commas also work), up to 100; paste an ARN (`arn:aws:rds:<region>:<account>:db:<id>`) or the console address (`...#database:id=<id>`) to extract the identifier and region. Empty watches every instance in the region (up to 500).
- **Access key ID** and **Secret access key**: an IAM user with only the `rds:DescribeDBInstances` permission is enough. **Session token** is needed only for temporary (STS) credentials.
- **Do not count stopped instances as down**: when off, `stopped` and `stopping` instances take the monitor down; when on they count as up and are noted in the message.
- **Endpoint**: empty uses `https://rds.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; keys are never written to the message and redirects are not followed. For Aurora, DocumentDB and Neptune cluster state use the [AWS RDS DB cluster](#aws-rds-cluster) monitor.

#### AWS RDS DB cluster state (Aurora, DocumentDB, Neptune) {#aws-rds-cluster}

The state of Aurora, Multi-AZ DB cluster, DocumentDB and Neptune clusters is read from the AWS RDS API (`DescribeDBClusters`; requests are signed with AWS Signature Version 4). A cluster that is `available` and has a writer instance counts as up. `failed`, `migration-failed`, `incompatible-*`, `inaccessible-encryption-credentials` and `deleting` take the monitor down; an `available` cluster without a writer instance also does (`no-writer` in the message; Aurora Serverless v1 clusters are exempt). The message lists the first three clusters with their state. Transitional states such as backing up, modifying, maintenance and upgrading are waited out and noted in the message. A named cluster that cannot be found also counts as down.

- **DB clusters**: one cluster identifier per line (commas also work), up to 100; paste an ARN (`arn:aws:rds:<region>:<account>:cluster:<id>`) or the console address (`...#database:id=<id>;is-cluster=true`) to extract the identifier and region. Empty watches every cluster in the region (up to 500).
- **Access key ID** and **Secret access key**: an IAM user with only the `rds:DescribeDBClusters` permission is enough. **Session token** is needed only for temporary (STS) credentials.
- **Do not count stopped clusters as down**: when off, `stopped` and `stopping` clusters take the monitor down; when on they count as up and are noted in the message.
- **Endpoint**: empty uses `https://rds.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; keys are never written to the message and redirects are not followed. Watch the cluster's individual instances with the [AWS RDS DB instance](#aws-rds) monitor.

#### AWS Config rule compliance {#aws-config}

The compliance of AWS Config rules is read from the AWS Config API (`DescribeComplianceByConfigRule`; requests are signed with AWS Signature Version 4). When the number of `NON_COMPLIANT` rules exceeds the allowed limit the monitor goes down; the message lists the first five non-compliant rules and their non-compliant resource counts (`100+` = the AWS cap was exceeded). `INSUFFICIENT_DATA` is only noted in the message by default, `NOT_APPLICABLE` is not counted. A named rule that is not found and a region without rules also take the monitor down.

- **Rules**: one rule name per line (commas also work), up to 100; a line ending in `*` is a prefix filter (for example `securityhub-*`). Paste the console address (`...#/rules/details?configRuleName=<name>`) to extract the name and region. Empty watches every rule in the region.
- **Access key ID** and **Secret access key**: an IAM user with only the `config:DescribeComplianceByConfigRule` permission is enough. **Session token** is needed only for temporary (STS) credentials.
- **Allowed non-compliant rules**: default 0, a single non-compliant rule takes the monitor down.
- **Count rules with insufficient data as non-compliant**: when on, `INSUFFICIENT_DATA` rules count as non-compliant.
- **Endpoint**: empty uses `https://config.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; keys are never written to the message and redirects are not followed.

#### AWS Secrets Manager secret rotation {#aws-secrets}

The rotation settings and dates of AWS Secrets Manager secrets are read from the AWS Secrets Manager API (`DescribeSecret`; the request is signed with AWS Signature Version 4). The secret value is never requested. When rotation is on and the next rotation time (`NextRotationDate`) is more than an hour in the past, rotation counts as failed and the monitor goes down (AWS does not advance this date after a failed rotation). A secret scheduled for deletion or not found also counts as down; a leftover `AWSPENDING` version is noted in the message.

- **Secrets**: one secret name or ARN per line (commas also work), up to 20. Paste the console address (`.../secretsmanager/secret?name=<name>&region=<region>`) to extract the name and region; the region is taken from an ARN.
- **Access key ID** and **Secret access key**: an IAM user with only the `secretsmanager:DescribeSecret` permission is enough (`GetSecretValue` is not needed). **Session token** is only needed for temporary credentials (STS).
- **Count secrets with rotation off as down**: when on, secrets without automatic rotation take the monitor down.
- **Maximum secret age (days)**: goes down when more days than this have passed since the last rotation (or creation if never rotated); 0 is off.
- **Endpoint**: empty uses `https://secretsmanager.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read-only; keys are never written to the message and redirects are not followed.

#### AWS KMS key state {#aws-kms}

The state of AWS KMS keys is read from the AWS KMS API (`DescribeKey`; the request is signed with AWS Signature Version 4). No cryptographic operation is done with the key. `Enabled` is healthy; `Disabled`, `PendingDeletion` (with its deletion date), `PendingReplicaDeletion`, `PendingImport` (no key material) and `Unavailable` (custom key store disconnected) count as down; `Creating` and `Updating` are waited for. A key that is not found also counts as down.

- **Keys**: one key ID (UUID or multi-Region `mrk-…`), ARN, `alias/<name>` or alias ARN per line (commas also work), up to 20. Paste the console address (`.../kms/home?region=<region>#/kms/keys/<id>`) to extract the ID and region; the region is taken from an ARN.
- **Access key ID** and **Secret access key**: an IAM user with only the `kms:DescribeKey` permission is enough; the key policy must also allow this user. **Session token** is only needed for temporary credentials (STS).
- **Treat disabled keys as normal**: when on, keys turned off on purpose do not take the monitor down; they are counted in the message.
- **Key material expiry warning (days)**: goes down this many days before imported (BYOK) key material expires (`ValidTo`); 0 is off.
- **Endpoint**: empty uses `https://kms.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read-only; keys are never written to the message and redirects are not followed.

#### AWS Storage Gateway state {#aws-storage-gateway}

The state of AWS Storage Gateway gateways (file, volume, tape) is read from the AWS Storage Gateway API (`DescribeGatewayInformation`; the request is signed with AWS Signature Version 4). `RUNNING` is healthy; `SHUTDOWN`, a gateway not connected to AWS (offline, `GatewayNotConnected`) and a gateway that is not found count as down. For a single gateway a pending software update is noted in the message.

- **Gateways**: one gateway ARN or `sgw-…` ID per line (commas also work), up to 20. Paste the console address (`.../storagegateway/home?region=<region>#/gateways/sgw-…`) to extract the ID and region; the region is taken from an ARN. For an ID the ARN is looked up with `ListGateways`.
- **Access key ID** and **Secret access key**: an IAM user with the `storagegateway:DescribeGatewayInformation` permission is enough; `storagegateway:ListGateways` is also needed when IDs are given. **Session token** is only needed for temporary credentials (STS).
- **Treat shut down gateways as normal**: when on, gateways shut down on purpose do not take the monitor down; they are counted in the message. An offline gateway still does.
- **Support end warning (days)**: goes down this many days before the software updates end date (`SoftwareUpdatesEndDate`) or the deprecation date (`DeprecationDate`); 0 is off.
- **Endpoint**: empty uses `https://storagegateway.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read-only; keys are never written to the message and redirects are not followed.

#### AWS ElastiCache replication group state {#aws-elasticache}

Redis OSS and Valkey replication group states are read from the AWS ElastiCache API (`DescribeReplicationGroups`; requests are signed with AWS Signature Version 4). A group that is `available` with all its shards (node groups) `available` counts as up. `create-failed` and `deleting` take the monitor down; the message lists the first three groups with their state. Modifications (`modifying`), snapshots (`snapshotting`), creation and shard operations are waited out and noted in the message. A named group that cannot be found also counts as down.

- **Replication groups**: one group ID per line (commas also work), up to 20; paste an ARN (`arn:aws:elasticache:<region>:<account>:replicationgroup:<id>`) or the console address (`...#/redis/<id>`, `#/valkey/<id>`) to extract the ID and region. Empty watches every group in the region (up to 500).
- **Access key ID** and **Secret access key**: an IAM user with only the `elasticache:DescribeReplicationGroups` permission is enough. **Session token** is needed only for temporary (STS) credentials.
- **Endpoint**: empty uses `https://elasticache.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; keys are never written to the message and redirects are not followed. Memcached clusters and serverless caches are not covered by this type; you can also check the cache endpoint with the [Redis](#redis-role) or [Memcached](#memcached) monitor.

#### AWS EC2 instance status checks {#aws-ec2-status}

EC2 instance states and status checks are read from the AWS EC2 API (`DescribeInstanceStatus`, `IncludeAllInstances`; requests are signed with AWS Signature Version 4). A `running` instance whose system, instance and attached EBS checks are `ok` counts as up. An `impaired` check and a `stopped`, `stopping`, `shutting-down` or `terminated` instance take the monitor down; the message lists the first three instances with the reason. Starting (`pending`) instances and `initializing` or `insufficient-data` checks are waited out. Scheduled events (for example `system-reboot`, `instance-retirement`) are added to the message with their start time; completed and canceled events are left out. A named instance that is not found also takes the monitor down.

- **EC2 instances**: one instance ID per line (`i-...`, commas also work), up to 100; paste an ARN (`arn:aws:ec2:<region>:<account>:instance/i-...`) or the console address (`...#InstanceDetails:instanceId=i-...`) to extract the ID and region. Empty watches every instance in the region (up to 500).
- **Access key ID** and **Secret access key**: an IAM user with only the `ec2:DescribeInstanceStatus` permission is enough. **Session token** is needed only for temporary (STS) credentials.
- **Do not count stopped instances as down**: when off, `stopped` and `stopping` instances take the monitor down; when on they count as up and are noted in the message.
- **Endpoint**: empty uses `https://ec2.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; keys are never written to the message and redirects are not followed.

#### AWS SQS queue backlog {#aws-sqs}

Message counts are read from the AWS SQS API (`GetQueueAttributes`; requests are signed with AWS Signature Version 4): waiting (`ApproximateNumberOfMessages`), in flight (`ApproximateNumberOfMessagesNotVisible`) and delayed (`ApproximateNumberOfMessagesDelayed`). When the waiting or in-flight limit is exceeded the monitor goes down; the message gives the counts and the limit. A missing queue also takes it down.

- **Queue**: the queue URL (`https://sqs.<region>.amazonaws.com/<account>/<name>`), an ARN (`arn:aws:sqs:<region>:<account>:<name>`) or the address of the queue page in the console; the region is taken from it. `account/name` also works (then fill in **Region**). FIFO queues end in `.fifo`.
- **Access key ID** and **Secret access key**: an IAM user with only the `sqs:GetQueueAttributes` permission is enough. **Session token** is needed only for temporary (STS) credentials.
- **Waiting message limit** and **In-flight message limit**: empty or 0 turns them off.
- **Dead-letter queue**: when on, the monitor goes down as soon as one message is waiting; turn it on for a dead-letter queue to notice failed messages right away.
- **Endpoint**: empty uses `https://sqs.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; messages are not received, keys are never written to the message and redirects are not followed. The age of the oldest message is not in the SQS API (only a CloudWatch metric); watch it with a CloudWatch alarm and the [AWS CloudWatch](#aws-cloudwatch) monitor.

#### AWS ELB target group health {#aws-elb-targets}

The health state of the targets in an ALB, NLB or GWLB target group is read from the AWS Elastic Load Balancing API (`DescribeTargetHealth`; requests are signed with AWS Signature Version 4). When the number of healthy targets falls below **Minimum healthy targets**, or a target is `unhealthy`, the monitor goes down; the message gives the first three problem targets (id:port), the AWS reason code (`Target.ResponseCodeMismatch`, `Target.Timeout` ...) and its description. Registering (`initial`) and draining (`draining`) targets are not counted; while only registering targets exist the monitor waits. Targets with health checks disabled (`unavailable`, usual for Lambda targets) count as healthy; unused targets (`unused`: zone not enabled, stopped instance) are written in the message. A target group with no targets, or one that is not found, is down.

- **Target group**: the ARN (`arn:aws:elasticloadbalancing:<region>:<account>:targetgroup/<name>/<id>`) or the address of the target group page in the EC2 console (`...#TargetGroup:targetGroupArn=...`); the region is taken from it.
- **Access key ID** and **Secret access key**: an IAM user with only the `elasticloadbalancing:DescribeTargetHealth` permission is enough. **Session token** is needed only for temporary (STS) credentials.
- **Minimum healthy targets**: empty or 0 means 1.
- **Single unhealthy targets do not count as down**: when on, only the minimum healthy count is checked; the number of unhealthy targets is written in the message. Turn it on for large groups that tolerate one target failing.
- **Endpoint**: empty uses `https://elasticloadbalancing.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; keys are never written to the message and redirects are not followed. Classic Load Balancers (CLB) are not supported.

#### AWS Route 53 health check {#aws-route53-health}

The latest observations of the checkers (in different regions of the world) running a Route 53 health check are read from the AWS Route 53 API (`GetHealthCheckStatus`; requests are signed with AWS Signature Version 4 for `us-east-1`). Each observation starts with `Success: ...` or `Failure: ...`; when the share of failing checkers rises above **Failing checker limit**, the monitor goes down. The message gives the number of failing checkers, the first failing region and the Route 53 reason (`Connection timed out`, `HTTP Status Code 503` ...); failures below the limit are also written in the message. With no observations yet, or when the health check is not found, the monitor is down.

- **Health check**: the ID (`abcdef12-3456-7890-abcd-ef1234567890`) or the address of the health check page in the Route 53 console (`...#/details/<id>`).
- **Access key ID** and **Secret access key**: an IAM user with only the `route53:GetHealthCheckStatus` permission is enough. **Session token** is needed only for temporary (STS) credentials.
- **Failing checker limit (%)**: empty or 0 means 50%. Route 53 itself considers a check healthy when more than 18% of checkers succeed; lower the limit for an earlier warning.
- **Display name**: written in the message instead of the ID.
- **Endpoint**: empty uses `https://route53.amazonaws.com`.
- Calculated and CloudWatch alarm health checks cannot be read with this API; monitor their child checks or use the [AWS CloudWatch alarm](#aws-cloudwatch) monitor. Read only; keys are never written to the message and redirects are not followed.

#### AWS Certificate Manager certificate {#aws-acm}

The status of an ACM certificate is read from the AWS Certificate Manager API (`DescribeCertificate`; requests are signed with AWS Signature Version 4 for the certificate's region). When the certificate is not issued (`ISSUED`), that is `PENDING_VALIDATION`, `EXPIRED`, `REVOKED`, `FAILED`, `VALIDATION_TIMED_OUT` or `INACTIVE`, the monitor goes down; the message gives the ACM reason. When managed renewal is `FAILED` or `PENDING_VALIDATION` (usually the DNS validation record was removed) it goes down. When fewer than **Days left limit** days are left until expiry it goes down; imported (`IMPORTED`) certificates are not renewed automatically, so this is the main warning for them. A certificate not used by any resource is only noted in the message.

- **Certificate**: the ARN (`arn:aws:acm:eu-central-1:123456789012:certificate/<id>`) or the address of the certificate page in the ACM console; the console address has no account ID, so enter **Account ID** (12 digits) as well in that case. The region is taken from the ARN; CloudFront certificates are in `us-east-1`.
- **Access key ID** and **Secret access key**: an IAM user with only the `acm:DescribeCertificate` permission is enough. **Session token** is needed only for temporary (STS) credentials.
- **Days left limit**: empty or 0 means 14 days. ACM starts renewing the certificates it issues 60 days before expiry.
- **Endpoint**: empty uses `https://acm.<region>.amazonaws.com`.
- Read only; keys are never written to the message and redirects are not followed.

#### AWS SES sending status {#aws-ses}

The sending status of the SES account in a region is read from the AWS SES v2 API (`GetAccount`; requests are signed with AWS Signature Version 4). When sending is paused (`SendingEnabled` off) or the account is shut down (`SHUTDOWN`), the monitor goes down. An account on probation (`PROBATION`; high bounce or complaint rate) goes down by default. When the messages sent in the last 24 hours reach **Quota limit** percent of the daily quota it goes down; the message gives the sent and allowed counts. An account in the sandbox is only noted in the message.

- **Region**: the region of the SES account (such as `eu-central-1`); sending status and quota are per region.
- **Access key ID** and **Secret access key**: an IAM user with only the `ses:GetAccount` permission is enough. **Session token** is needed only for temporary credentials (STS).
- **Quota limit (%)**: empty or 0 means 90%.
- **Probation (PROBATION) does not count as down**: when on, an account on probation is only noted in the message.
- **Endpoint**: empty means `https://email.<region>.amazonaws.com`.
- Read-only; keys are not written to messages and redirects are not followed.

#### AWS MSK cluster state {#aws-msk}

The state of an MSK (Managed Streaming for Apache Kafka) cluster is read from the AWS MSK API (`DescribeClusterV2`; requests are signed with AWS Signature Version 4). Works with provisioned and serverless clusters. `ACTIVE` is healthy; when the cluster is `FAILED` or `DELETING` or cannot be found the monitor goes down, and the message gives the AWS state code and description. Creating, updating, maintenance, healing (`HEALING`) and broker reboots are transitional, waited out and noted in the message.

- **Cluster ARN**: `arn:aws:kafka:<region>:<account>:cluster/<name>/<id>` or the address of its console page; the region is taken from the ARN.
- **Access key ID** and **Secret access key**: an IAM user with only the `kafka:DescribeClusterV2` permission is enough. **Session token** is needed only for temporary credentials (STS).
- **Transitional state limit (min)**: goes down when the cluster stays in a transitional state longer than this; empty or 0 only notes it in the message. The time is kept in the panel's memory and starts over when the panel restarts.
- **Endpoint**: empty means `https://kafka.<region>.amazonaws.com`.
- Read-only; keys are not written to messages and redirects are not followed.

#### Amazon SageMaker endpoint state {#aws-sagemaker}

The state of an Amazon SageMaker inference endpoint is read from the AWS SageMaker API (`DescribeEndpoint`; requests are signed with AWS Signature Version 4). `InService` is healthy. When the endpoint is `Failed`, `OutOfService`, `UpdateRollbackFailed` or `Deleting` or cannot be found the monitor goes down, and the message gives the failure reason AWS reports (`FailureReason`). `Creating`, `Updating`, `SystemUpdating` and `RollingBack` are waited out. While in service, a production variant that wants more than zero instances but has none running also takes the monitor down; missing instances are only written in the message (serverless variants are not counted).

- **Endpoint**: name, ARN (`arn:aws:sagemaker:<region>:<account>:endpoint/<name>`) or the address of its console page.
- **Region**: taken from the ARN or console address; required when only the name is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `sagemaker:DescribeEndpoint` permission is enough. **Session token** is needed only for temporary credentials (STS).
- **Transitional state limit (min)**: goes down when the endpoint stays in a transitional state longer than this; empty or 0 only notes it in the message. The time is kept in the panel's memory.
- **API endpoint**: empty means `https://api.sagemaker.<region>.amazonaws.com`.
- Read-only; keys are not written to messages and redirects are not followed.

#### Amazon EMR cluster state {#aws-emr}

The state of an Amazon EMR cluster is read from the AWS EMR API (`DescribeCluster`; requests are signed with AWS Signature Version 4). `RUNNING` and `WAITING` are healthy. When the cluster is `TERMINATED_WITH_ERRORS` or cannot be found the monitor goes down, and the message gives the state change reason AWS reports (`StateChangeReason` code and message, e.g. `BOOTSTRAP_FAILURE`). `TERMINATING` and `TERMINATED` go down by default. `STARTING` and `BOOTSTRAPPING` are waited out.

- **Cluster**: ID (`j-…`), ARN (`arn:aws:elasticmapreduce:<region>:<account>:cluster/j-…`) or the address of its console page.
- **Region**: taken from the ARN or console address; required when only the ID is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `elasticmapreduce:DescribeCluster` permission is enough. **Session token** is needed only for temporary credentials (STS).
- **Do not count a normal shutdown as down**: when on, a cluster terminated by user request (`USER_REQUEST`) or after its steps finished (`ALL_STEPS_COMPLETED`) counts as up; termination for any other reason still goes down. For transient clusters that shut down when their work is done.
- **Startup limit (min)**: goes down when the cluster stays starting or bootstrapping longer than this; empty or 0 only notes it in the message. The time is kept in the panel's memory.
- **API endpoint**: empty means `https://elasticmapreduce.<region>.amazonaws.com`.
- Read-only; keys are not written to messages and redirects are not followed.

#### Amazon FSx file system state {#aws-fsx}

The state of an Amazon FSx file system (Windows File Server, Lustre, NetApp ONTAP or OpenZFS) is read from the AWS FSx API (`DescribeFileSystems`; requests are signed with AWS Signature Version 4). `AVAILABLE` is healthy. When the file system is `FAILED`, `MISCONFIGURED`, `MISCONFIGURED_UNAVAILABLE` or `DELETING` or cannot be found the monitor goes down, and the message gives the failure details AWS reports (`FailureDetails`, e.g. a Windows file system that cannot reach Active Directory). `CREATING` and `UPDATING` are waited out. The message also shows the `Name` tag and the file system type.

- **File system**: ID (`fs-…`), ARN (`arn:aws:fsx:<region>:<account>:file-system/fs-…`) or the address of its console page.
- **Region**: taken from the ARN or console address; required when only the ID is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `fsx:DescribeFileSystems` permission is enough. **Session token** is needed only for temporary credentials (STS).
- **Transition limit (min)**: goes down when the file system stays being created or updated longer than this; empty or 0 only notes it in the message. The time is kept in the panel's memory.
- **API endpoint**: empty means `https://fsx.<region>.amazonaws.com`.
- Read-only; keys are not written to messages and redirects are not followed.

#### Amazon EFS file system state {#aws-efs}

The state of an Amazon EFS file system and its mount targets is read from the AWS EFS API (`DescribeFileSystems` and `DescribeMountTargets`; requests are signed with AWS Signature Version 4). `available` is healthy. The monitor goes down in the `error`, `deleting` or `deleted` state, or when the file system is not found. It also goes down when the file system is available but one of its mount targets is in the `error` state; the message names the mount target, its availability zone and subnet. Mount targets being deleted and a file system without any mount target are noted in the message. `creating` and `updating` are waited out. The `Name` tag is shown in the message too.

- **File system**: the ID (`fs-…`), the ARN (`arn:aws:elasticfilesystem:<region>:<account>:file-system/fs-…`) or the address of its console page.
- **Region**: taken from the ARN or console address; required when only the ID is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `elasticfilesystem:DescribeFileSystems` and `elasticfilesystem:DescribeMountTargets` permissions is enough. **Session token** is only needed for temporary credentials (STS).
- **Minimum mount targets**: goes down when fewer mount targets are running (e.g. one per availability zone); empty or 0 means only a mount target in the error state takes it down.
- **Transient state limit (min)**: goes down when the file system stays in creating or updating longer than this; empty or 0 only notes it in the message. The duration is kept in the panel's memory.
- **Endpoint**: empty uses `https://elasticfilesystem.<region>.amazonaws.com`.
- Read only; keys are never written to the message and redirects are not followed.

#### Amazon Data Firehose delivery stream state {#aws-firehose}

The state of an Amazon Data Firehose (formerly Kinesis Data Firehose) delivery stream is read from the AWS Firehose API (`DescribeDeliveryStream`; requests are signed with AWS Signature Version 4). `ACTIVE` is healthy. The monitor goes down in the `CREATING_FAILED`, `DELETING_FAILED` or `DELETING` state, or when the stream is not found; the message shows the error AWS reports (`FailureDescription`). It also goes down when the stream is active but server-side encryption is `ENABLING_FAILED` or `DISABLING_FAILED`; encryption being enabled or disabled is noted in the message. `CREATING` is waited out. The message also shows the source type (`DirectPut`, `KinesisStreamAsSource`, `MSKAsSource`) and the number of destinations.

- **Delivery stream**: the name, the ARN (`arn:aws:firehose:<region>:<account>:deliverystream/<name>`) or the address of its console page.
- **Region**: taken from the ARN or console address; required when only the name is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `firehose:DescribeDeliveryStream` permission is enough. **Session token** is only needed for temporary credentials (STS).
- **Transient state limit (min)**: goes down when the stream stays in creating longer than this; empty or 0 only notes it in the message. The duration is kept in the panel's memory.
- **Endpoint**: empty uses `https://firehose.<region>.amazonaws.com`.
- Read only; keys are never written to the message and redirects are not followed. Delivery errors to the destination (e.g. S3 access) are not reported by this API; watch them with a CloudWatch alarm (`aws_cloudwatch`) on `DeliveryToS3.Success`.

#### AWS Transit Gateway and attachment state {#aws-tgw}

The state of AWS Transit Gateways and their attachments (VPC, VPN, peering, Connect, Direct Connect gateway) is read from the AWS EC2 API (`DescribeTransitGateways`, `DescribeTransitGatewayAttachments`; requests are signed with AWS Signature Version 4). A transit gateway that is `available` with all attachments `available` is healthy. The monitor goes down when a transit gateway is `deleting`/`deleted` or a given transit gateway cannot be found, or when an attachment is `failed`, `failing`, `rejected` or `rejecting`; the message shows the attachment ID, type and resource (e.g. `tgw-attach-… [vpc vpc-…] (failed)`) and the `Name` tag. `pending`, `modifying` and `initiating` are waited out; deleted attachments are not counted.

- **Transit gateways**: one ID (`tgw-…`), ARN (`arn:aws:ec2:<region>:<account>:transit-gateway/tgw-…`) or the address of its console page per line; at most 20. If empty, all transit gateways in the region are monitored (deleted ones are not counted).
- **Region**: taken from the ARN or console address; required when only the ID is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `ec2:DescribeTransitGateways` and `ec2:DescribeTransitGatewayAttachments` permissions is enough. **Session token** is only needed for temporary credentials (STS).
- **Attachments awaiting acceptance count as down**: when off, a peering waiting for the other account to accept it (`pendingAcceptance`) is waited for; when on, it counts as down.
- **Endpoint**: empty uses `https://ec2.<region>.amazonaws.com`.
- Read only; keys are never written to the message and redirects are not followed. For the tunnel state of VPN attachments, also add an [AWS Site-to-Site VPN](#aws-vpn) monitor.

#### AWS Site-to-Site VPN tunnel state {#aws-vpn}

The state of AWS Site-to-Site VPN connections and whether their two IPsec tunnels are up is read from the AWS EC2 API (`DescribeVpnConnections`, tunnel details in `VgwTelemetry`; requests are signed with AWS Signature Version 4). A connection that is `available` with enough tunnels `UP` is healthy. The monitor goes down when fewer tunnels than the minimum are up, when the connection is `deleting` or `deleted`, or when a given connection cannot be found; the message shows the outside IP address of the first down tunnel and the message AWS reports (e.g. `IPSEC IS DOWN`). When one tunnel is down but the minimum is still met the monitor stays up and the message notes "no redundancy". `pending` is waited out. The message also shows the `Name` tag. Both virtual private gateway (VGW) and Transit Gateway connections are supported.

- **VPN connections**: one ID (`vpn-…`), ARN (`arn:aws:ec2:<region>:<account>:vpn-connection/vpn-…`) or the address of its console page per line; at most 50. If empty, all connections in the region are monitored (deleted ones are not counted).
- **Region**: taken from the ARN or console address; required when only the ID is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `ec2:DescribeVpnConnections` permission is enough. **Session token** is only needed for temporary credentials (STS).
- **Minimum tunnels up**: empty or 1 means one of the two tunnels is enough; 2 means a single tunnel going down also counts as down.
- **Endpoint**: empty uses `https://ec2.<region>.amazonaws.com`.
- Read only; keys are never written to the message and redirects are not followed. AWS updates the tunnel state with a few minutes of delay; to catch short drops, also add a `ping` monitor for an address on the remote side.

#### Amazon MWAA (Airflow) environment state {#aws-mwaa}

The state of an Amazon MWAA (Managed Workflows for Apache Airflow) environment is read from the AWS MWAA API (`GetEnvironment`; requests are signed with AWS Signature Version 4). `AVAILABLE` is healthy; when the environment is `CREATE_FAILED`, `UPDATE_FAILED`, `UNAVAILABLE`, `DELETING` or `DELETED` or cannot be found the monitor goes down. Even when the environment is available, a failed last update (`LastUpdate`; AWS rolled the environment back to its previous configuration) takes the monitor down with its error code and message. `CREATING`, `UPDATING`, `ROLLING_BACK`, `CREATING_SNAPSHOT`, `PENDING` and `MAINTENANCE` are transitional, waited out and noted in the message.

- **Environment**: name, ARN (`arn:aws:airflow:<region>:<account>:environment/<name>`) or the address of its console page.
- **Region**: taken from the ARN or console address; required when only the name is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `airflow:GetEnvironment` permission is enough. **Session token** is needed only for temporary credentials (STS).
- **Do not count a failed last update as down**: when on, a failed last update on an available environment is only noted in the message; when off the monitor stays down until the next successful update.
- **Transitional state limit (min)**: goes down when the environment stays in a transitional state longer than this; empty or 0 only notes it in the message. The time is kept in the panel's memory and starts over when the panel restarts.
- **Endpoint**: empty means `https://api.airflow.<region>.amazonaws.com`.
- Read-only; keys are not written to messages and redirects are not followed.

#### AWS Network Firewall status {#aws-network-firewall}

The status of an AWS Network Firewall is read from the AWS Network Firewall API (`DescribeFirewall`; requests are signed with AWS Signature Version 4). The `READY` state with configuration sync (`ConfigurationSyncStateSummary`) `IN_SYNC` is healthy. The monitor goes down in the `DELETING` state, when sync is `CAPACITY_CONSTRAINED`, when the endpoint attachment of an Availability Zone (`Attachment` under `SyncStates`) is `FAILED` or `ERROR`, when there are no endpoints, or when the firewall is not found; the message shows the zone and the message AWS reports (`StatusMessage`). `PROVISIONING` and a `PENDING` sync are waited out; endpoints in `CREATING`, `SCALING` or `DELETING` are noted in the message. The message also shows the VPC ID and the number of active endpoints.

- **Firewall**: the name, the ARN (`arn:aws:network-firewall:<region>:<account>:firewall/<name>`) or the address of a console page that contains the ARN.
- **Region**: taken from the ARN or console address; required when only the name is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `network-firewall:DescribeFirewall` permission is enough. **Session token** is only needed for temporary credentials (STS).
- **Transient state limit (min)**: goes down when the firewall stays provisioning or its configuration stays unsynced longer than this; empty or 0 only notes it in the message. The duration is kept in the panel's memory.
- **Endpoint**: empty uses `https://network-firewall.<region>.amazonaws.com`.
- Read only; keys are never written to the message and redirects are not followed. Rule matches and dropped packets are not reported by this API; watch them with a CloudWatch alarm (`aws_cloudwatch`) on the `AWS/NetworkFirewall` metrics.

#### AWS DMS replication task state {#aws-dms}

The state of an AWS Database Migration Service replication task is read from the AWS DMS API (`DescribeReplicationTasks`; requests are signed with AWS Signature Version 4). `running` is healthy. When the task is `failed`, `failed-move` or `deleting`, stopped because of an error (`FATAL_ERROR`, `RECOVERABLE_ERROR`), has tables in error (`TablesErrored`) or cannot be found the monitor goes down, and the message gives the last error AWS reports (`LastFailureMessage`). A task whose full load finished (`FULL_LOAD_ONLY_FINISHED`) is healthy. A task stopped by hand or never started (`ready`) goes down by default. `creating`, `starting`, `stopping`, `modifying`, `moving` and `testing` are waited out.

- **Replication task**: identifier (e.g. `orders-cdc`), ARN (`arn:aws:dms:<region>:<account>:task:…`) or the address of its console page.
- **Region**: taken from the ARN or console address; required when only the identifier is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `dms:DescribeReplicationTasks` permission is enough. **Session token** is needed only for temporary credentials (STS).
- **Do not count a stopped task as down**: a task stopped by hand or never started counts as up; a task stopped because of an error still goes down.
- **Transition limit (min)**: goes down when the task stays starting, stopping or being modified longer than this; empty or 0 only notes it in the message. The time is kept in the panel's memory.
- **API endpoint**: empty means `https://dms.<region>.amazonaws.com`.
- Read-only; keys are not written to messages and redirects are not followed.

#### AWS Transfer Family server state {#aws-transfer}

The state of an AWS Transfer Family server (SFTP, FTPS, FTP, AS2) is read from the AWS Transfer API (`DescribeServer`; requests are signed with AWS Signature Version 4). `ONLINE` is healthy. It goes down when the server is `START_FAILED`, `STOP_FAILED` or `OFFLINE`, or cannot be found; `STARTING` and `STOPPING` are waited for. The message shows the server's `Name` tag and protocols.

- **Server**: ID (e.g. `s-0123456789abcdef0`), ARN (`arn:aws:transfer:<region>:<account>:server/s-…`) or the address of its console page.
- **Region**: taken from the ARN or console address; required when only the ID is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `transfer:DescribeServer` permission is enough. **Session token** is needed only for temporary credentials (STS).
- **Do not count a stopped server as down**: a server stopped by hand (`OFFLINE`) counts as up; a server that failed to start or stop still goes down.
- **Transition limit (min)**: goes down when the server stays starting or stopping longer than this; empty or 0 only notes it in the message. The time is kept in the panel's memory.
- **API endpoint**: empty means `https://transfer.<region>.amazonaws.com`.
- Read-only; keys are not written to messages and redirects are not followed.

#### Amazon WorkSpaces desktop state {#aws-workspaces}

The state of an Amazon WorkSpaces virtual desktop, or of all desktops in a directory, is read from the AWS WorkSpaces API (`DescribeWorkspaces`; requests are signed with AWS Signature Version 4). `AVAILABLE` is healthy. The monitor goes down when a desktop is `UNHEALTHY`, `ERROR`, `IMPAIRED`, `SUSPENDED`, `TERMINATING` or `TERMINATED` or cannot be found, and the error message AWS gives is written. A stopped (`STOPPED`) desktop in AutoStop mode is normal; `PENDING`, `STARTING`, `REBOOTING`, `REBUILDING`, `RESTORING`, maintenance, `UPDATING` and `STOPPING` are waited out. The message names the desktop's user.

- **Desktop or directory**: a desktop ID (e.g. `ws-0123abcde`), a directory ID (e.g. `d-0123456789`; all desktops in the directory, at most 200, the first five with problems in the message), an ARN or the address of the desktop console page.
- **Region**: taken from the ARN or console address; required when only the ID is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `workspaces:DescribeWorkspaces` permission is enough. The **Session token** is needed only with temporary credentials (STS).
- **Do not count a stopped desktop as down**: also counts AlwaysOn desktops or desktops stopped by hand as up.
- **Transitional state limit (min)**: goes down when a desktop stays in a transitional state longer than this; empty or 0 only writes it in the message. The time is kept in the panel's memory.
- **API endpoint**: empty uses `https://workspaces.<region>.amazonaws.com`.
- Read-only; keys are never written in messages and redirects are not followed.

#### Amazon MQ broker state {#aws-mq}

The state of an Amazon MQ broker (ActiveMQ or RabbitMQ) is read from the AWS Amazon MQ API (`DescribeBroker`; requests are signed with AWS Signature Version 4). `RUNNING` is healthy; a cross-region standby (`REPLICA`) broker also counts as healthy. When the broker is `CRITICAL_ACTION_REQUIRED`, `DELETION_IN_PROGRESS` or `CREATION_FAILED` or cannot be found the monitor goes down, and the message gives the actions AWS asks for (`actionsRequired`, e.g. `RABBITMQ_MEMORY_ALARM`). A required action on a running broker is noted in the message. Creation and reboots are transitional and waited out.

- **Broker**: ID (`b-…`), ARN (`arn:aws:mq:<region>:<account>:broker:<name>:b-…`) or the address of its console page.
- **Region**: taken from the ARN or console address; required when only the ID is given.
- **Access key ID** and **Secret access key**: an IAM user with only the `mq:DescribeBroker` permission is enough. **Session token** is needed only for temporary credentials (STS).
- **Transitional state limit (min)**: goes down when the broker stays in a transitional state longer than this; empty or 0 only notes it in the message. The time is kept in the panel's memory.
- **Endpoint**: empty means `https://mq.<region>.amazonaws.com`.
- Read-only; keys are not written to messages and redirects are not followed.

#### AWS DataSync task execution result {#aws-datasync}

The task status and its latest executions are read from the AWS DataSync API (`DescribeTask`, `ListTaskExecutions`, `DescribeTaskExecution`; requests are signed with AWS Signature Version 4). The execution list carries no times and its order is not documented, so the three executions at each end of the list (up to 1000) are described and sorted by start time. When the newest finished execution is `ERROR` the monitor goes down; the message gives the execution ID, how long ago it started, DataSync's error code and the first line of the error detail, plus how many executions failed in a row since the last success. Running executions (`QUEUED`, `LAUNCHING`, `PREPARING`, `TRANSFERRING`, `VERIFYING`) are not waited for. When the task itself is `UNAVAILABLE` (usually an offline agent) the monitor also goes down.

- **DataSync task**: the task ARN (`arn:aws:datasync:<region>:<account>:task/task-…`), the task page address from the console or the bare task ID; with an address or ID also fill in **AWS account ID** (and **Region** for a bare ID).
- **Access key ID** and **Secret access key**: the `datasync:DescribeTask`, `datasync:ListTaskExecutions` and `datasync:DescribeTaskExecution` permissions are enough. **Session token** is needed only for temporary credentials (STS).
- **Last successful execution at most (hours)**: goes down when the last `SUCCESS` execution started earlier than this, or none of the described executions succeeded; catches a scheduled transfer that stopped running. 0 is off.
- **Do not count cancelled executions as errors**: when on, an execution whose error code says it was cancelled does not go down.
- **Endpoint**: empty means `https://datasync.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read-only; keys are not written to messages and redirects are not followed.

#### AWS EKS cluster and node group health {#aws-eks}

The cluster state and health issues, then the managed node groups, are read from the AWS EKS API (`DescribeCluster`, `ListNodegroups`, `DescribeNodegroup`; requests are signed with AWS Signature Version 4). An `ACTIVE` cluster without issues is successful. The monitor goes down when the cluster is `FAILED` or being deleted, cannot be found, when the cluster or a node group reports a health issue (`health.issues`), or when a group is `DEGRADED`, `CREATE_FAILED` or `DELETE_FAILED`; the message gives the code (e.g. `AsgInstanceLaunchFailures`, `NodeCreationFailure`) and text of the first issue. Cluster creation and updates (`CREATING`, `UPDATING`, `PENDING`) are waited out. Self-managed nodes and Fargate profiles are not evaluated.

- **EKS cluster**: cluster name, ARN (`arn:aws:eks:<region>:<account>:cluster/<name>`) or the address of its console page; the region is read from the ARN and the address.
- **Region**: only needed when a bare cluster name is given.
- **Node groups**: comma-separated names (at most 20). If empty, the first 20 managed node groups of the cluster are checked and groups being deleted are skipped; a group given by name goes down when it is missing or being deleted.
- **Access key ID** and **Secret access key**: an IAM user with the `eks:DescribeCluster`, `eks:ListNodegroups` and `eks:DescribeNodegroup` permissions is enough. **Session token** is only needed for temporary credentials (STS).
- **Endpoint**: if empty, `https://eks.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions).
- Read-only; keys are never written to messages and redirects are not followed.

#### AWS DynamoDB table state {#aws-dynamodb}

The table state is read from the AWS DynamoDB API (`DescribeTable`; requests are signed with AWS Signature Version 4). `ACTIVE` is a success; `CREATING` and `UPDATING` are waited out, and a global secondary index being created is shown in the message. Goes down when the table is being deleted (`DELETING`), archiving or archived (`ARCHIVING`, `ARCHIVED`; the reason is shown) or its encryption key is inaccessible (`INACCESSIBLE_ENCRYPTION_CREDENTIALS`). Also goes down when a global table replica in a region is `CREATION_FAILED`, `REGION_DISABLED` or `INACCESSIBLE_ENCRYPTION_CREDENTIALS`.

- **DynamoDB table**: table name, ARN (`arn:aws:dynamodb:<region>:<account>:table/<name>`) or the address of its console page; the region is read from the ARN and the address.
- **Region**: only needed when a bare table name is given.
- **Require PITR**: when checked, point-in-time recovery is read with `DescribeContinuousBackups`; goes down when it is off.
- **Access key ID** and **Secret access key**: an IAM user with the `dynamodb:DescribeTable` permission (plus `dynamodb:DescribeContinuousBackups` for PITR) is enough. **Session token** is only needed for temporary (STS) credentials.
- **Endpoint**: empty uses `https://dynamodb.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill it in for a VPC endpoint.
- Read-only; table data is not accessed, keys are not written to messages, redirects are not followed.

#### AWS Redshift cluster state {#aws-redshift}

The state of the provisioned cluster is read from the AWS Redshift API (`DescribeClusters`; the request is signed with AWS Signature Version 4). On hardware failure (`hardware-failure`), full storage (`storage-full`), an incompatible state (`incompatible-*`) or deletion (`deleting`, `final-snapshot`), or when the availability status is `Failed` or `Unavailable`, the monitor is down. Creating, modifying, resizing, rebooting and maintenance (`Maintenance`, `Modifying`) are waited out; the message also shows pending changes and deferred maintenance. Serverless (Redshift Serverless) workgroups are out of scope.

- **Redshift cluster**: the cluster identifier (e.g. `dwh-prod`), the ARN (`arn:aws:redshift:<region>:<account>:cluster:<name>`) or the cluster address from the console; the region is read from the ARN and the address.
- **Access key ID** and **Secret access key**: an IAM user with only the `redshift:DescribeClusters` permission is enough. The **Session token** is only needed for temporary credentials (STS).
- **Count a paused cluster as up**: when off, a paused (`paused`) cluster goes down.
- **Transition limit**: goes down when the cluster stays in a transitional state longer than this (minutes); the time is kept in panel memory and resets on restart. 0 = no limit.
- **Endpoint**: empty = `https://redshift.<region>.amazonaws.com` (`.amazonaws.com.cn` in the China regions); fill in for a VPC endpoint.
- Read-only; keys are never written to the message, redirects are not followed.

#### AWS EC2 Auto Scaling group health {#aws-autoscaling}

The group and its last ten scaling activities are read from the AWS Auto Scaling API (`DescribeAutoScalingGroups`, `DescribeScalingActivities`; requests are signed with AWS Signature Version 4). A healthy instance is one with lifecycle state `InService` and health status `Healthy`. When the healthy instance count is below the desired capacity (or the given minimum) the monitor is down and the first unhealthy instance is shown in the message; while instances are launching or terminating (`Pending*`, `Terminating*`) or an activity is in progress it waits. When the latest finished activity is `Failed` (e.g. insufficient capacity in the region, a launch template error) it goes down with the AWS message; a later successful activity counts as recovered. A group being deleted (`Delete in progress`) or not found is down; instances in standby and suspended processes are shown in the message.

- **Auto Scaling group**: the group name (e.g. `web-asg`), the ARN (`arn:aws:autoscaling:<region>:<account>:autoScalingGroup:<id>:autoScalingGroupName/<name>`) or the group address from the console; the region is read from the ARN and the address.
- **Access key ID** and **Secret access key**: an IAM user with only the `autoscaling:DescribeAutoScalingGroups` and `autoscaling:DescribeScalingActivities` permissions is enough. The **Session token** is only needed for temporary credentials (STS).
- **Minimum healthy instances**: 0 = the desired capacity (`DesiredCapacity`); e.g. 3 in a group of 4 tolerates one unhealthy instance.
- **Do not go down on a failed scaling activity** and **Failed activity window**: failed activities older than the window (default 24 hours) are ignored.
- **Scaling wait limit**: goes down when instances keep launching longer than this (minutes) while healthy instances are missing; the time is kept in panel memory. 0 = no limit.
- **Endpoint**: empty = `https://autoscaling.<region>.amazonaws.com` (`.amazonaws.com.cn` in the China regions); fill in for a VPC endpoint.
- Read-only; keys are never written to the message, redirects are not followed.

#### AWS App Runner service state {#aws-apprunner}

The service state is read from the AWS App Runner API (`DescribeService`; requests are signed with AWS Signature Version 4). While `RUNNING`, the latest operation is read too (`ListOperations`). Goes down when the service is `CREATE_FAILED`, `DELETE_FAILED` or `DELETED`, or the last operation is `FAILED` or `ROLLBACK_FAILED`. Also goes down when a deployment failed and was rolled back to the previous version (`ROLLBACK_SUCCEEDED`) and when the service is paused (`PAUSED`). Operations in progress (`OPERATION_IN_PROGRESS`) are waited out.

- **App Runner service**: service ARN (`arn:aws:apprunner:<region>:<account>:service/<name>/<id>`) or the address of its console page (contains `service_arn`); the region is read from the ARN.
- **Do not go down while paused** and **Do not go down on a rolled back deployment**: when checked, these states count as success.
- **Access key ID** and **Secret access key**: an IAM user with the `apprunner:DescribeService` and `apprunner:ListOperations` permissions is enough. **Session token** is only needed for temporary (STS) credentials.
- **Endpoint**: empty uses `https://apprunner.<region>.amazonaws.com`.
- Read-only; keys are not written to messages, redirects are not followed.

#### AWS Backup job result {#aws-backup}

The latest backup jobs are read from the AWS Backup API (`ListBackupJobs`; the request is signed with AWS Signature Version 4; the last 7 days, or longer when the last successful backup age is longer, up to 1000 jobs). The newest finished job of each resource counts: when it is `FAILED`, `ABORTED` or `EXPIRED` the monitor goes down; the message gives the resource, the state, how long ago it finished and the first line of the AWS message, plus the number of other failing resources. An old failure is cleared by a later successful backup of the same resource. Running jobs (`CREATED`, `PENDING`, `RUNNING`) are waited out.

- **Backup vault**: vault name, ARN (`arn:aws:backup:<region>:<account>:backup-vault:<name>`) or the console address of the vault page; the region is taken from it. Empty watches every vault in the region.
- **Resource type** and **Resource ARN**: only jobs of this type (`EC2`, `EBS`, `RDS`, `Aurora`, `DynamoDB`, `EFS`, `S3`, `FSx` ...) or of this resource. With a resource ARN the region is taken from it.
- **Access key ID** and **Secret access key**: an IAM user with only the `backup:ListBackupJobs` permission is enough. **Session token** is needed only for temporary credentials (STS).
- **Last successful backup at most (hours)**: goes down when the last `COMPLETED` job is older than this, or there is none in the window; this catches a backup plan that stopped running. 26 for daily backups; 0 turns it off.
- **Count partial backups as failed**: when on, a partially completed job (`PARTIAL`) goes down; when off, it is noted in the message.
- **Endpoint**: empty uses `https://backup.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; backup contents are not accessed, keys are not written to the message, redirects are not followed.

#### AWS Step Functions execution result {#aws-stepfunctions}

The latest 50 executions of the state machine are read from the AWS Step Functions API (`ListExecutions`; the request is signed with AWS Signature Version 4). If the newest finished execution is `FAILED`, `TIMED_OUT` or `ABORTED`, the monitor is down; the message gives the execution name, its status, how long ago it finished and, when the identity has `states:DescribeExecution`, the error name and the first line of the cause (`errorMessage` for Lambda errors); the number of failed executions in a row since the last success is added. Running executions (`RUNNING`, `PENDING_REDRIVE`) are not waited for. The execution history of Express state machines cannot be listed through the API, so they are not supported.

- **State machine**: ARN (`arn:aws:states:<region>:<account>:stateMachine:<name>`, a version or alias suffix is allowed), the ARN of one of its executions or the console address of the state machine or execution page; the region is taken from it.
- **Access key ID** and **Secret access key**: `states:ListExecutions` is enough; add `states:DescribeExecution` for the failure cause. **Session token** is only needed for temporary credentials (STS).
- **Last successful execution at most (hours)**: goes down when the last `SUCCEEDED` execution is older than this, or there is none in the latest 50; this catches a scheduled (EventBridge) workflow that stopped running. 0 turns it off.
- **Do not count aborted executions as failures**: when on, an execution stopped by hand (`ABORTED`) does not take the monitor down.
- **Endpoint**: empty uses `https://states.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; execution input and output are not read, keys are not written to the message, redirects are not followed.

#### AWS Glue job run result {#aws-glue}

The latest 50 runs of the job are read from the AWS Glue API (`GetJobRuns`; the request is signed with AWS Signature Version 4). If the newest finished run is `FAILED`, `TIMEOUT`, `ERROR` or `EXPIRED`, the monitor is down; the message gives the run ID, its state, how long ago it finished and the first line of the Glue error message; the number of failed runs in a row since the last success is added. Runs in progress (`STARTING`, `RUNNING`, `STOPPING`, `WAITING`) are not waited for.

- **Glue job**: job name, job ARN (`arn:aws:glue:<region>:<account>:job/<name>`) or the address of the job page in Glue Studio; the region is taken from the ARN or address, **Region** is needed when only a name is given.
- **Access key ID** and **Secret access key**: `glue:GetJobRuns` is enough. **Session token** is only needed for temporary credentials (STS).
- **Last successful run at most (hours)**: goes down when the last `SUCCEEDED` run is older than this, or there is none in the latest 50; this catches a scheduled (trigger) job that stopped running. 0 turns it off.
- **Do not count stopped runs as failures**: when on, a run stopped by hand (`STOPPED`) does not take the monitor down.
- **Endpoint**: empty uses `https://glue.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; the job script and arguments are not read, keys are not written to the message, redirects are not followed.

#### AWS Batch job queue {#aws-batch}

The queue state (`DescribeJobQueues`) and its failed jobs (`ListJobs`, `jobStatus=FAILED`, at most 500 jobs) are read from the AWS Batch API; the request is signed with AWS Signature Version 4. The monitor is down when the queue is invalid (`INVALID`, with the AWS reason), being deleted or disabled (`DISABLED`). It is also down when a job failed within the window; the message gives the number of failed jobs, the name of the newest one, how long ago it finished, the container reason (or the job reason) and a non-zero exit code. The monitor recovers by itself once the window passes. AWS lists finished jobs for about 7 days.

- **Job queue**: queue name, queue ARN (`arn:aws:batch:<region>:<account>:job-queue/<name>`) or the console address of the queue page; the region is taken from the ARN or address, **Region** is needed when only a name is given.
- **Access key ID** and **Secret access key**: `batch:DescribeJobQueues` and `batch:ListJobs` are enough. **Session token** is only needed for temporary credentials (STS).
- **Failed job window (hours)**: 24 by default, 1-168.
- **Job name filter**: empty means every job; an exact name or a prefix with a trailing `*` (`report-*`).
- **Do not count a disabled queue as a failure**: when on, a queue disabled on purpose does not take the monitor down; failed jobs are still checked.
- **Endpoint**: empty uses `https://batch.<region>.amazonaws.com` (`.amazonaws.com.cn` in China regions); fill in for a VPC endpoint.
- Read only; job definitions and parameters are not read, keys are not written to the message, redirects are not followed.

#### Google Cloud Build result {#gcp-cloudbuild}

The latest builds of the project or trigger are read from the Google Cloud Build API (`builds.list`; the access token is obtained with a JWT signed by the service account key and kept in memory while it is valid). If the last finished build failed (`FAILURE`), timed out (`TIMEOUT`) or ended with an internal error (`INTERNAL_ERROR`), the monitor is down; the message gives the trigger name (or the project), the first 8 characters of the build ID, how long ago it finished and the first line of the failure detail. Running, queued and expired (`EXPIRED`) builds are not waited for.

- **Service account key (JSON)**: contents of the JSON file downloaded from IAM > Service accounts > Keys. The **Cloud Build Viewer** role (`roles/cloudbuild.builds.viewer`) is enough.
- **Project ID**: empty = `project_id` from the key. If you paste the trigger address from the console (`.../cloud-build/triggers;region=europe-west1/edit/<id>?project=<project>`), the project, location and trigger are extracted.
- **Location**: empty = `global`; for regional triggers, the region (e.g. `europe-west1`).
- **Trigger ID**: empty = all builds in the project. **Branch**: when set, only builds whose `BRANCH_NAME` is this value.
- **Count cancelled builds as failures**: when off, cancelled (`CANCELLED`) builds are skipped.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly scheduled build). 0 = off.
- Read-only; the key is never written to the message and redirects are not followed. If the API is not enabled in the project, the message says so.

#### Google Cloud Run service {#gcp-cloudrun}

The service is read from the Cloud Run Admin API (`GET run.googleapis.com/v2/projects/<project>/locations/<region>/services/<service>`; the access token is obtained from the service account key the same way as for Cloud Build). If the Ready condition (`terminalCondition`) is `CONDITION_SUCCEEDED`, the monitor is up; if it is `CONDITION_FAILED`, the monitor is down and the message gives the first line of Google's condition message. Updates in progress (`reconciling`) are not waited for; the message names the revision serving traffic.

- **Service account key (JSON)**: the **Cloud Run Viewer** (`roles/run.viewer`) role is enough.
- **Service name**: if you paste the service address from the console (`.../run/detail/<region>/<service>/metrics?project=<project>`), the region and project are extracted too.
- **Region**: e.g. `europe-west1`. **Project ID**: empty = `project_id` from the key.
- **Count a revision that is not ready as a failure**: when the latest created revision (`latestCreatedRevision`) is not ready and traffic stays on the old revision, this is only noted in the message when off, and the monitor is down when on.
- Read-only; the key is never written to the message and redirects are not followed. If the API is not enabled in the project, the message says so.

#### Codemagic build result {#codemagic-build}

The latest builds of the app are read from the Codemagic API (`GET /builds?appId=<id>`). If the last finished build failed (`failed` or `timeout`), the monitor is down; the message gives the app, the build number, how long ago it finished and the first line of the error message (or the commit message). Running and skipped builds are not waited for; pull request builds are not counted.

- **App ID**: the ID in `codemagic.io/app/<id>`; if you paste an app address, the ID is extracted.
- **Workflow**: empty = all workflows; otherwise only builds of this workflow (the name in `codemagic.yaml`, e.g. `ios-release`).
- **Branch**: empty = all branches; otherwise only builds of that branch.
- **API token**: Teams > Personal Account > Integrations > Codemagic API; sent in the `x-auth-token` header.
- **Maximum age (hours)**: down if the last finished build is older than this (26 for a nightly scheduled build). 0 = off.
- **Count canceled builds as failure**: when off, canceled builds are skipped and the result before them is used.
- Read-only; the token is never written to the message and redirects are not followed.

#### GitHub Actions runners {#github-runners}

Reads the self-hosted runner list from the GitHub API (`GET /orgs/<org>/actions/runners`, or `/repos/<org>/<repo>/actions/runners` when a repository is set). Counts as down when a runner is offline; the first five are named in the message. When up, the message gives the online and busy counts.

- **Organization or user / Repository**: with an empty repository, organization-level runners are checked. A personal account has no organization level, so it also needs a repository. `owner/repository` or a GitHub page address can be pasted too.
- **Access token**: a fine-grained token is enough; **Self-hosted runners: read** for an organization, **Administration: read** for a repository.
- **Runners**: comma-separated names. When set, each must exist and be online.
- **Minimum online**: with 0 every runner must be online. For autoscaled pools (runners come and go) enter the minimum number that must be online; offline runners alone then do not count as a problem.
- **API address**: empty means `https://api.github.com`; for GitHub Enterprise Server use `https://<server>/api/v3`. Redirects are not followed.
- Read only; the token is never written to the message. An interval of 60 s or more stays well within GitHub's hourly rate limit (5000 per token).

#### GitHub Actions workflow {#github-workflow}

Reads the latest completed run of a workflow from the GitHub API (`GET /repos/<org>/<repo>/actions/workflows/<workflow>/runs?status=completed`). A `failure`, `timed_out` or `startup_failure` result counts as down; the message gives the run number, branch and how long ago it finished.

- **Workflow**: the file name under `.github/workflows` (`ci.yml`) or the numeric ID; the workflow's GitHub page address can be pasted too.
- **Branch**: when empty, the latest run on any branch is checked, including pull requests from forks. With a branch set, runs from a branch of the same name in a fork are passed over; enter the branch to watch your main branch.
- **Access token**: optional for public repositories (60 requests per hour per IP without a token); for private repositories a fine-grained token with **Actions: read**.
- **Maximum age (hours)**: when the latest run is older than this, the monitor is down (26 for a nightly job). 0 disables.
- **Count cancelled runs as failures**: when off, cancelled and `skipped` runs are passed over and the run before them is used. Runs waiting for approval (`action_required`) are always passed over.
- **API address**: empty means `https://api.github.com`; for GitHub Enterprise Server use `https://<server>/api/v3`. Redirects are not followed. Read only.

#### GitHub Actions queue {#github-queue}

Queued runs, and with `status=pending` the runs held by a concurrency group, are read from the GitHub API (`GET /repos/<org>/<repo>/actions/runs?status=queued`, or `/actions/workflows/<workflow>/runs?status=queued` when a workflow is given). If the oldest queued run waits longer than the **maximum wait**, the monitor is down: offline or busy runners, a `runs-on` label that matches nothing, a full concurrency limit. The message names the run, the branch and the wait time.

- **Workflow**: if empty, all workflows of the repository; `ci.yml` or a numeric ID.
- **Branch**: if empty, all branches.
- **Access token**: optional for public repositories, but every check makes at least 2 requests and GitHub allows 60 per hour per IP without a token: enter one for intervals shorter than 2 minutes. For private ones a fine-grained token with **Actions: read**.
- **Maximum wait (minutes)**: 15 by default. The jobs of a run past this limit are read too (up to 10 runs): if none of its jobs is waiting, the run is not counted even if GitHub shows it as "queued".
- **Leftover records**: GitHub shows some runs as queued for months. Runs shown as `queued` for more than 24 hours or `pending` for more than 35 days are not counted.
- **Maximum queue**: if more runs than this are queued, the monitor is down. 0 disables.
- **API address**: `https://api.github.com` if empty; for GitHub Enterprise Server `https://<server>/api/v3`. Runs waiting for approval (`waiting`) are not counted. Redirects are not followed. Read only.

#### Gitea / Forgejo Actions run result {#gitea-actions}

The repository's latest 50 Actions runs are read from the Gitea or Forgejo API (`GET /api/v1/repos/<owner>/<repo>/actions/runs`); Gitea 1.24 or Forgejo 10 or later is required (older versions lack the endpoint and the HTTP 404 is explained in the message). If the latest finished run of the selected workflow and branch is a `failure`, the monitor is down; the message gives the workflow, run number, branch and how long ago it finished. Running workflows are not waited for.

- **Address**: Gitea / Forgejo root address (include the sub-path if any).
- **Owner / repository**: organization or user name and repository name.
- **Workflow**: file name under `.gitea/workflows` (or `.forgejo/workflows`), e.g. `ci.yml`; empty means all workflows.
- **Branch**: empty means all branches.
- **Access token**: optional for public repositories; for private repositories a token with the **read:repository** scope.
- **Maximum age (hours)**: if the latest finished run is older than this, the monitor is down (26 for a nightly job). 0 disables.
- **Count cancelled runs as failures**: when off, cancelled and skipped runs are passed over and the run before them is used.
- Read-only; the token is never written to messages and redirects are not followed.

#### GitLab runners {#gitlab-runners}

Reads the runner list from the GitLab API (`GET /api/v4/groups/<group>/runners`, `/projects/<project>/runners`, or `/runners/all` for the whole instance). Paused runners are not counted; the monitor is down when a runner is offline, stale or has never contacted GitLab, and the first five are named in the message. When up, the message gives the online and paused counts.

- **GitLab address**: empty means `https://gitlab.com`; for a self-managed instance use its root address. Redirects are not followed.
- **Scope / Group or project**: a group, a project (numeric ID, `group/subgroup/project` path or a pasted page address) or the whole instance (administrator token, shared runners included).
- **Access token**: the `read_api` scope is enough; seeing group and project runners needs at least the Maintainer role.
- **Runners**: comma-separated descriptions (names) or IDs such as `#12`. When set, each must exist and be online; when several runners share a name, one of them being online is enough. Inherited and shared runners are also listed for a group or project; without a filter they must be online too. GitLab considers a runner offline about 2 hours after its last contact.
- **Tags**: comma-separated; when set, only runners carrying all of these tags are checked.
- **Minimum online**: with 0 every non-paused runner must be online. For autoscaled pools enter the minimum number that must be online.
- Read only; the token is never written to the message.

#### GitLab pipeline {#gitlab-pipeline}

Reads the latest finished pipeline of a project from the GitLab API (`GET /api/v4/projects/<project>/pipelines?scope=finished`). A `failed` result counts as down; the message gives the pipeline number, branch and how long ago it finished.

- **GitLab address**: empty means `https://gitlab.com`; for a self-managed instance use its root address. Redirects are not followed.
- **Project**: numeric ID or `group/subgroup/project` path; the project page address can be pasted too. A moved project needs its new path.
- **Branch or tag**: when empty, the latest pipeline on any branch is checked; merge request pipelines (`refs/merge-requests/...`) are not counted.
- **Access token**: optional for public projects; for private projects a token with the `read_api` scope and at least the Reporter role.
- **Maximum age (hours)**: when the latest pipeline is older than this, the monitor is down (26 for a nightly scheduled pipeline). 0 disables.
- **Count canceled pipelines as failures**: when off, `canceled` and skipped pipelines are passed over and the pipeline before them is used.
- Read only; the token is never written to the message.

#### FlareSolverr {#flaresolverr}

The status message and version are read from the FlareSolverr root address (`GET /`); counts as down when the message does not contain `ready`. Then `{"cmd":"sessions.list"}` is sent to `POST /v1` and the open browser sessions are counted; when **Maximum open sessions** (default 0 = off) is set and the count exceeds it, the monitor counts as down (sessions that are never closed consume memory).

- **Address**: e.g. `http://10.0.0.5:8191`; a trailing `/v1` is removed.
- **Also test the browser**: each check opens and closes a session named `bekci-test` (`sessions.create`, `sessions.destroy`) and counts as down when it cannot open. FlareSolverr says `ready` even when Chrome cannot start, so only this test sees that failure. Starting takes a few seconds and some memory; keep the interval and timeout long.
- No solve request (`request.get`) is sent; with the test off, no browser is opened either. Redirects are not followed.

#### Mosquitto {#mosquitto}

Connects to the broker and subscribes to `$SYS/broker/version`, `$SYS/broker/clients/connected` (`clients/active` on older versions) and `$SYS/broker/load/messages/received/1min`; Mosquitto publishes these as retained messages, so they arrive at once. Counts as down when the version does not arrive ($SYS is disabled with `sys_interval 0`, or the user cannot read `$SYS/#`). When **Minimum connected clients** and **Maximum connected clients** (default 0 = off) are set, it counts as down when the connected client count is outside that range. Mosquitto publishes this count every `sys_interval` (10 s by default), so it can lag by a few seconds.

- **Broker address**: `tcp://`, `ssl://`, `ws://` or `wss://`, e.g. `tcp://10.0.0.5:1883`.
- If you use ACLs, give the monitoring user only `topic read $SYS/#`. Nothing is published.

#### Watchtower {#watchtower}

Prometheus text is read from the Watchtower HTTP API metrics endpoint (`GET /v1/metrics`, `Authorization: Bearer <token>`): `watchtower_containers_scanned`, `_updated`, `_failed` (last scan) and `watchtower_scans_total`. Counts as down when the number of containers that failed to update in the last scan exceeds **Maximum failed updates** (default 0). When **Scan age limit** (hours, default 0 = off) is set, it also counts as down when the scan counter does not increase for that long (the previous value is kept in the panel's memory; after a panel restart the period starts again).

The failed count covers only the last scan and may reset on the next one: keep the check interval shorter than Watchtower's scan interval. Watchtower 1.7.1 does not expose images whose registry is unreachable in any metric, it only logs them; versions that provide `watchtower_containers_skipped` (e.g. nickfedor/watchtower) show the number of skipped containers in the message, without opening an outage.

- **Address**: e.g. `http://10.0.0.5:8080`; `/v1/metrics` is added when only the server address is given.
- **API token**: the `WATCHTOWER_HTTP_API_TOKEN` value. Watchtower must run with `--http-api-metrics` (or `WATCHTOWER_HTTP_API_METRICS=true`) and port 8080 must be reachable from the panel.
- Read only. Redirects are not followed; the token never appears in the message.

#### Immich {#immich}

Each check reads Immich's unauthenticated `GET /api/server/ping` endpoint; it counts as down when the reply is not 200 with `{"res":"pong"}`. Because that endpoint does not touch the database, `GET /api/server/config` is read as well; Immich answers 500 there when PostgreSQL is down, which counts as down. A pasted page address (`/photos`, `/admin/queues`) is reduced to the root. The version from `GET /api/server/version` goes into the message.

- **API key**: optional. In Immich create a key with the `job.read` permission under Account settings > API keys of an admin account (with only `queue.read`, `GET /api/queues` is read instead). When set, `GET /api/jobs` is read and the failed job counts of every queue (thumbnails, metadata, smart search, face detection...) are summed; when the total exceeds **Maximum failed jobs** (default 0) it counts as down and the five queues with the most failures go into the message. Active and waiting jobs are counted in the message, and paused queues are listed by name (they do not count as down).
- **Queues**: optional, comma separated queue names (e.g. `thumbnailGeneration`); a trailing `*` means prefix. Counts as down when no queue matches the filter.
- Failed jobs keep counting until they are cleared or rerun from Administration > Jobs in Immich.
- Read only. Redirects are not followed; the key never appears in the message.

#### EMQX {#emqx}

Each check reads the EMQX 5 `GET /api/v5/nodes` endpoint with an API key (basic auth: key and secret key). When the number of nodes whose `node_status` is not `running` exceeds the **Stopped node limit** (default 0) the monitor counts as down and the first 5 node names are written to the message. Total live connections (`live_connections`, or `connections`) and the version are added to the message.

- **API key**: created in Dashboard > System > API Keys; the Viewer role is enough. The address is the dashboard port (default 18083).
- **Connection capacity**: optional (licensed or planned maximum connections). When set the usage percentage appears in the message; when it exceeds the **Connection percentage limit** (default 90) the monitor counts as down.
- Read only. Redirects are not followed; the secret key never appears in the message.

#### Technitium DNS {#technitium}

Each check reads `GET /api/dashboard/stats/get?type=LastHour` from the Technitium DNS Server web console (default 5380); the **API token** is sent as the `token` query parameter. When the share of server failure (`ServerFailure`) responses in the last hour exceeds the **Failure rate limit** (default 5%) the monitor counts as down; under 20 queries the rate is not computed. Query and blocked counts and the version (`/api/user/session/get`) are added to the message.

- **API token**: in the console, top right user menu > Create API Token. Dashboard view permission is enough.
- **Block list age limit**: optional (0 off). When set, `/api/settings/get` is read (needs Settings view permission); if a block list URL is configured, the last update is derived by subtracting the update interval from the next update time, and when it is older than this many hours the monitor counts as down.
- Read only. Redirects are not followed; the token is not written to the message.

#### TP-Link Omada {#omada}

Each check reads sites and devices from the Omada controller (5.9+ or Omada Cloud Essentials) through the Open API. On the controller create an application in **Client** mode under **Settings > Platform Integration > Open API** (a viewer role is enough) and enter its Client ID and Client Secret. Each check gets an access token with `POST /openapi/authorize/token?grant_type=client_credentials`, then reads `GET /openapi/v1/{omadacId}/sites` and `.../sites/{siteId}/devices` for each site, page by page. When the number of devices that are not connected (Disconnected, Heartbeat Missed, Isolated) exceeds **Maximum devices not connected**, the monitor counts as down and the first 5 names are written to the message. Devices pending adoption are not counted; they are shown separately in the message.

- **Address**: a dashboard address copied from the browser (`https://server:8043/<omadacId>/login`) is reduced to the root.
- Tested: sign-in, site list and error replies on an Omada 5.15.24 controller. Device states are read according to the controller's own API document and have not been tested with a real device yet, so the type stays experimental.
- **Controller ID (omadacId)**: optional; read from the unauthenticated `GET /api/info` reply when empty (the controller version is added to the message from there too).
- **Sites** and **Devices**: optional, comma separated names; a trailing `*` means prefix. Counts as down when nothing matches the filter.
- Read only. Redirects are not followed; the client secret never appears in the message.

#### Xen Orchestra {#xenorchestra}

Each check reads `GET /rest/v0/hosts?fields=name_label,power_state` from the Xen Orchestra web address; the token is sent in the `authenticationToken` cookie. Create the token under **Authentication tokens** in the user settings or with `xo-cli --createToken`. When the number of machines whose `power_state` is not `Running` exceeds **Maximum machines down** (default 0) it counts as down and the first five names go into the message.

- **Hosts**: optional, comma separated host names; a trailing `*` means prefix. All hosts of the pool are counted when empty.
- **VMs**: optional, comma separated VM names. When set, `GET /rest/v0/vms` is read and only the matching VMs are counted with the same rule; VMs that are intentionally off are normal, so not all VMs are checked. Counts as down when nothing matches the filter.
- When no host is visible the monitor counts as down: Xen Orchestra drops the hosts of a pool whose connection is lost, and a non-admin token's user gets an empty list. With an admin token `GET /rest/v0/servers` is read too; an enabled pool that is not connected counts as down and its name goes into the message (disabled pools are ignored).
- **Address**: an interface address copied from the browser (`/v6/...`, `/v5/#/home`) is reduced to the root.
- The REST API exists in recent Xen Orchestra 5.x releases; a 404 reply means an older release. Read only, machines are never changed. Redirects are not followed; the token never appears in the message.

#### Sentry {#sentry}

Each check reads `GET /_health/?full=1` from the self-hosted Sentry web address without credentials. When the `problems` list is not empty, or a check in `healthy` is false (e.g. background workers have not checked in), the monitor counts as down and the first 5 problems are written to the message. Old versions that answer a plain `ok` count as up. The version is added from the `X-Sentry-Version` response header when present.

- **Address**: the Sentry root address. A dashboard address copied from the browser (`/organizations/<org>/issues/?...`, `/settings/...`, `/auth/login/...`) is reduced to the root.
- A database or Redis outage does not appear as a separate check on Sentry's own health endpoint; because the workers cannot check in, it shows up as the "Background workers haven't checked in" problem after Sentry's 5-minute threshold. Sentry 25.7 does not send the `X-Sentry-Version` header, so the version is not in the message.
- **API token**: optional. When set, `GET /api/0/` is read with `Authorization: Bearer`; if Sentry does not recognise the token the monitor counts as down. This also proves the web worker can reach the database. A user auth token with no scopes is enough.
- Read only. Redirects are not followed; the token is not written to the message.

#### mailcow {#mailcow}

Each check reads `GET /api/v1/get/status/containers` from the mailcow UI with the **API key** (`X-API-Key` header). When the number of containers whose state is not `running` exceeds the **Stopped container limit** (default 0) the monitor counts as down; the first 5 container names are written to the message. When the **Mail queue limit** (default 100, 0 off) is set, `/api/v1/get/mailq/all` is read; when the queue holds more messages than the limit the monitor counts as down, and the deferred count appears in the message. The version (`/api/v1/get/status/version`) is added to the message.

- **API key**: a read-only key from System > Configuration > Access > API is enough. Add the IP address of Bekci (or of the probe running the check) to the allowed list; otherwise mailcow rejects the key and the message names the IP address to add. Attempts with a wrong key count towards mailcow's fail2ban; do not leave it unfixed, the Bekci address can get banned.
- **Address**: enter it with `https://`; mailcow redirects `http://`. A page address copied from the browser (`/admin/dashboard`) is reduced to the root.
- **Ignored containers**: comma separated names (e.g. `sogo, clamd`); containers you turned off on purpose are not counted. When there is an exact name only that one is skipped (`postfix` does not skip `postfix-tlspol`), otherwise name parts are matched.
- **Mail queue**: mailcow lists at most 10000 messages, so the limit can be 9999 at most. When `postfix-mailcow` is not running mailcow shows an empty queue; Bekci then says the queue could not be read.
- **Error messages**: when the Redis, database, dockerapi or php-fpm container stops, the mailcow API cannot answer; the message says which one may be stopped.
- **Limits**: only whether a container is running is checked, the Docker health check (`unhealthy`) is not visible. A removed container is not in the list at all and is not counted.
- Read only. Redirects are not followed; the key is not written to the message.

#### Grafana Loki {#loki}

Each check reads Loki's `GET /ready` endpoint; when the response is not 200 with `ready` the monitor counts as down and the 503 body (e.g. `Ingester not ready`) is written to the message. The version from `/loki/api/v1/status/buildinfo` is added to the message.

- **Ring**: optional. When ingester, distributor, compactor, scheduler, ruler or index-gateway is selected, that ring page is read as JSON. When the number of `UNHEALTHY` members exceeds the **Unhealthy member limit** (default 0) or the ring has no members the monitor counts as down and the first 5 IDs are written to the message. Members in transition such as `JOINING`/`LEAVING` appear in the message. When the selected component does not run in the deployment (404) the message says so.
- **Tenant**: optional `X-Scope-OrgID` header. **Username / Password**: when Loki is behind a gateway or proxy with basic auth.
- Read only. Redirects are not followed; the password never appears in the message.

#### Grafana {#grafana}

Each check reads Grafana's unauthenticated `GET /api/health` endpoint; it counts as down when the reply is not 200 or the `database` field is not `ok` (Grafana returns 503 when it cannot reach its database). The version goes into the message.

- **Service account token**: optional. In Grafana create an account with the Viewer role under Administration > Service accounts and a `glsa_` token. When set, Grafana managed alert rules are read with `GET /api/prometheus/grafana/api/v1/rules`; when the number of firing rules exceeds **Maximum firing rules** (default 0) it counts as down and the first five rule names go into the message. Pending rules are counted in the message.
- Rules whose query fails or returns no data (`error`/`nodata`) are counted in the message; with **Count failing rules as down** they count too.
- **Rules**: optional, comma separated rule names; a trailing `*` means prefix. Counts as down when no rule matches the filter. Only Grafana managed rules are read; for rules defined in a data source (Prometheus, Loki) use the Alertmanager monitor.
- Read only. Redirects are not followed; the token never appears in the message.

#### JFrog Artifactory {#artifactory}

Each check reads Artifactory's unauthenticated `GET /api/system/ping` endpoint; when the response is not 200 with `OK` the monitor counts as down. When the address has no path `/artifactory` is added (the default for JFrog Platform and self-hosted installs); a `/ui/...` address copied from the browser is reduced to its root. Do not enter a repository path (`/artifactory/<repo>`): Artifactory answers 401.

- **Access token**: optional. When given, the file store summary is read from `GET /api/storageinfo`; this endpoint needs an administrator scoped token (with a weaker token the message says 403). The version from `/api/system/version` is added to the message.
- A file store above the **Usage limit** (default 90%, 0 turns it off) counts as down. On cloud storage such as S3, when Artifactory reports no percentage the usage check is skipped and only the storage type is written.
- Read only. Redirects are not followed; the token never appears in the message.

#### Synology DSM {#synology}

Each check signs in to the DSM 6.2/7.x Web API with `SYNO.API.Auth` on `/webapi/entry.cgi`, then reads `SYNO.Storage.CGI.Storage` `load_info` and `SYNO.Core.System` `info`, and signs out at the end. Storage information needs an administrator: create a separate monitoring account in the `administrators` group. Accounts with two-step verification are not accepted (the message says so). No changing method is ever called.

- A failed (`degraded`, `crashed`) storage pool or volume makes the monitor count as down; other non-normal states are added to the message.
- A volume above the **Usage limit** (default 90%, 0 turns it off) counts as down; the fullest volume is added to the message.
- A disk whose status has failed or whose SMART result is not `normal` counts as down.
- For each problem the first 5 names are written to the message. The version and system temperature are added to the message. Redirects are not followed; error messages never contain the password or the session id.

#### OpenMediaVault {#openmediavault}

Each check signs in to the OpenMediaVault 6/7/8 web interface with `Session.login` on `POST /rpc.php`, then reads `FileSystemMgmt.getList`, `MdMgmt.getList` (OMV 6: `RaidMgmt.getList`), `Smart.getList` and `System.getInformation`, and signs out at the end. OMV has no read-only administrator role, so create a separate monitoring user in the `openmediavault-admin` group; on OMV 8 that user must have two-factor authentication turned off. No changing method is ever called.

- A filesystem defined in OMV that is missing (`status` 3) or not mounted makes the monitor count as down; one still being formatted is only added to the message.
- A mounted filesystem above the **Usage limit** (default 90%, 0 turns it off) counts as down; the fullest filesystem is added to the message.
- A disk whose overall SMART status is not `GOOD` counts as down; disks that only had bad attributes in the past are added to the message.
- A RAID array in `degraded`, `inactive` or `failed` state counts as down; resyncing arrays are added to the message. Since OMV 7 RAID management lives in the `openmediavault-md` plugin; without it the RAID check is skipped. If the RAID or SMART list cannot be read for any other reason, the reason is added to the message.
- For each problem the first 5 names are written to the message. The version is added to the message. Redirects are not followed; error messages never contain the password or the server trace.

#### Unraid {#unraid}

Each check sends a GraphQL query with `POST /graphql` to the built-in API of Unraid 7.2 and later; the API key goes in the `x-api-key` header. Create the key in Unraid under **Settings > Management Access > API Keys** with the **Viewer** role (or only ARRAY read permission). No mutation is ever sent.

- When the array state is not `STARTED` (e.g. `STOPPED`) the monitor counts as down.
- When the parity, data and cache disks whose state is not `DISK_OK` (disabled, missing, invalid, wrong disk; empty `DISK_NP` slots do not count) exceed **Max disks with problems** (default 0) the monitor counts as down and the first 5 disks are written to the message.
- When **Disk temperature limit** is above 0, a disk exceeding it makes the monitor count as down; spun-down disks report no temperature.
- A running or failed parity check and the Unraid version are added to the message (ignored if they cannot be read). Redirects are not followed; error messages never contain the key.

#### TrueNAS {#truenas}

Each check first asks `GET /api/versions` without credentials. TrueNAS 25.04 and later returns a version list; on those versions `pool.query` and `alert.list` are read with the API key over WebSocket (JSON-RPC, `/api/current`). TrueNAS removed the REST API, so this is the only way on new versions; a reverse proxy in between must pass WebSocket. On older SCALE and CORE versions `GET /api/v2.0/pool` and `GET /api/v2.0/alert/list` are read and the key is sent as `Authorization: Bearer`. Create the key under Credentials > API Keys for a user with the **Read-Only Admin** role. Always use an `https://` address: TrueNAS 25.04 and later revokes a key that is used over plain HTTP. On those versions the monitor does not send the key to an `http://` address; it counts as down and says why.

- A pool whose `status` is not `ONLINE` (e.g. `DEGRADED`, `FAULTED`) or whose `healthy` is `false` counts as unhealthy. When the number of unhealthy pools exceeds **Max unhealthy pools** (default 0) the monitor counts as down and the first 5 pool names with their state are noted in the message.
- Alerts that are not dismissed with level `CRITICAL`, `ERROR`, `ALERT` or `EMERGENCY` are counted; when the count exceeds **Max critical alerts** (default 0) the monitor counts as down and the first 5 alert classes are noted. `WARNING` alerts are only counted in the message.
- While healthy the version (`system.version`) is added to the message. Redirects are not followed.

#### oVirt / OLVM {#ovirt}

Each check reads `GET /ovirt-engine/api/hosts` on oVirt Engine or Oracle Linux Virtualization Manager with Basic credentials and `Accept: application/json`. The user name is in `user@domain` form (e.g. `admin@internal`); the `ReadOnlyAdmin` role is enough. An administration page address copied from the browser (`/ovirt-engine/webadmin/...`) is reduced to the root.

- Hosts whose status is not `up` (e.g. `non_responsive`, `non_operational`, `down`, `error`) count as down; hosts in maintenance (`maintenance`, `preparing_for_maintenance`) are only counted in the message. When the number of down hosts exceeds **Max down hosts** (default 0) the monitor counts as down and the first 5 host names with their status are noted in the message.
- The **Hosts to watch** filter (comma separated, a trailing `*` means prefix) counts only matching hosts; if none match, the monitor counts as down.
- While healthy the version from `GET /ovirt-engine/api` is added to the message. Redirects are not followed.
- A host being installed (`installing`) also counts as down. oVirt takes about 5 seconds to answer a wrong password; do not set the timeout below 10 seconds.

#### Octopus Deploy {#octopus}

Each check reads the deployment targets on the Octopus Server page by page with `GET /api/{space}/machines` (with an empty space the default space is read via `GET /api/machines`), sending the API key in the `X-Octopus-ApiKey` header. Create the key under Profile > My API Keys; a read-only service account with the `MachineView` permission is enough. Octopus Cloud addresses (`https://example.octopus.app`) work too; a page address copied from the portal (`/app#/...`) is reduced to the root.

- Targets whose `HealthStatus` is `Unhealthy` or `Unavailable` count as unhealthy; disabled (`IsDisabled`) targets are not counted. When the number of unhealthy targets exceeds **Max unhealthy targets** (default 0) the monitor counts as down and the first 5 target names with their status are noted in the message.
- The status comes from the last health check Octopus itself ran, so a failing target shows up here only after that check. Set how often it runs in the Octopus machine policy. Targets never checked (`Unknown`) do not count as unhealthy; their number is noted in the message.
- If the space has no targets, or the key sees none, the monitor stays up and the message says so. To require that certain targets are visible, fill in the filter below.
- `HasWarnings` is only noted in the message; with **Count targets with warnings as unhealthy** on it counts as unhealthy.
- The **Deployment targets** filter (comma separated, a trailing `*` means prefix) counts only matching targets; if none match, the monitor counts as down.
- While healthy the version from `GET /api` is added to the message. Redirects are not followed.

#### LibreNMS {#librenms}

Each check reads `GET /api/v0/devices?type=down` on LibreNMS with the API token in the `X-Auth-Token` header. Create the token under Settings > API > API Settings; a token of a read-only (global read) user is enough. Ignored and disabled devices are not counted. When the number of down devices exceeds **Maximum down devices** (default 0) the monitor counts as down and the first 5 device names are noted in the message.

- **Devices**: optional, comma separated device names; matched against hostname, sysName or display name, a trailing `*` means prefix.
- **Count open alerts as down**: with `GET /api/v0/alerts?state=1` it also counts as down while there are open alerts; when off only their count is added to the message.
- While healthy the version from `GET /api/v0/system` is added to the message. Redirects are not followed.

#### VMware vCenter {#vcenter}

On each check Bekci opens a session on the vCenter Server with basic auth via `POST /api/session` (versions before 7.0 U2 fall back to `/rest/com/vmware/cis/session` automatically), reads `GET /api/vcenter/host` with the returned token and closes the session with `DELETE` at the end, so the vCenter session limit does not fill up. A user with the **Read-only** role is enough, e.g. `monitor@vsphere.local`. When the number of hosts that are not `CONNECTED` exceeds **Max hosts not connected** (default 0) the monitor counts as down; the first 5 hosts show in the message with their state (`disconnected`, `not_responding`). With **Hosts to watch** (comma separated, a trailing `*` means prefix) only matching names count; if none match it counts as down. When `GET /api/appliance/health/system` is `orange` or `red` it counts as down; `yellow` shows as a warning in the message and counts as down with **Count yellow appliance health as down**; without permission only a note is added. The version is added from `GET /api/appliance/system/version`. With a self-signed certificate turn on "Ignore TLS errors". ESXi hosts directly are not supported.

#### MikroTik RouterOS {#routeros}

Each check reads `GET /rest/system/resource` through the REST API of a RouterOS v7 router with basic auth (REST runs over the `www-ssl` or `www` service; `www-ssl` is recommended, and "Ignore TLS errors" can be turned on for a self-signed certificate). A read-only user in a group with the `read` and `rest-api` policies is enough. A `cpu-load` above "Max CPU load" (default 90%) or free memory (`free-memory` / `total-memory`) below "Min free memory" (default 10%) counts as down; 0 turns the respective check off. When "Interfaces to watch" is set (comma separated, trailing `*` means prefix) `GET /rest/interface` is read: an enabled interface in the list that is not `running`, or a name that is not found, counts as down; disabled interfaces are skipped and the first five names are noted in the message. The version, board name and uptime are added to the message. Interface names may contain spaces (e.g. `LAN bridge`); a pasted `/webfig/` address is reduced to the root. 401 is explained as wrong credentials or a missing `rest-api` policy, 500 (not allowed) as a missing `read` policy, 404 as missing RouterOS v7/REST.

#### OpenWrt {#openwrt}

Each check sends `session login` over JSON-RPC to the router's `/ubus` endpoint and opens a 60-second session with the **Username** (default `root`) and **Password**; with that session it reads `system board` (model, version), `system info` (uptime, load, memory) and `network.interface dump`. The endpoint comes with `uhttpd-mod-ubus` and `rpcd` (ready when LuCI is installed). For monitoring a separate user in `/etc/config/rpcd` and an ACL under `/usr/share/rpcd/acl.d` granting read access to `system` (board, info) and `network.interface` (dump) are recommended.

- The monitor counts as down when the 1-minute load average exceeds **Max load** (default 0, off) or available memory drops below the **Min free memory** percentage (default 10%).
- Within **Interfaces to watch** (default `wan`; comma separated logical interface names, a trailing `*` means prefix) a name that is not `up` or not found at all counts as down and the first five names are noted in the message. Clear the field to skip interface checks (e.g. an access point without WAN).
- Model, OpenWrt version, uptime, load and free memory are added to the message; when uptime is under 15 minutes the message says "recently restarted", so an unexpected reboot shows up in the incident history.
- A wrong username or password, a missing ACL permission (JSON-RPC `-32002`) and a missing `/ubus` endpoint (HTTP 404) are explained separately in the message; when `rpcd` or `netifd` is not running or stuck the message names the service. A copied LuCI page address (`/cgi-bin/luci/...`) is reduced to the root. Redirects are not followed; on a self-signed certificate "Ignore TLS errors" can be turned on.

#### FortiGate {#fortigate}

Each check reads `GET /api/v2/monitor/system/status` (model, version) and `GET /api/v2/monitor/system/resource/usage` (CPU and memory usage over the last minute) from the FortiOS REST API. Create the token under System > Administrators > **REST API Admin** with a read-only administrator profile; the address of Bekci (or of the probe running the check) must be in the **Trusted Hosts** list, otherwise FortiGate returns 401.

- When the **CPU limit** or **memory limit** (default 90%, 0 turns it off) is exceeded the monitor counts as down.
- When **minimum HA members** is above 0, `GET /api/v2/monitor/system/ha-peer` is read; when the cluster has fewer members (including this unit) the monitor counts as down. Use 2 for an active-passive pair.
- The management interface usually has a self-signed certificate; turn on **skip TLS verification** in that case. Put the management port in the address (e.g. `https://fw.example.com:4443`).
- Read only. Redirects are not followed; the token is never written to the message.

#### Beszel {#beszel}

Each check logs in to the Beszel hub with `POST /api/collections/users/auth-with-password` using the **Username** (email) and **Password**, then reads `GET /api/collections/systems/records` with the returned token. Only systems this user can see are counted; if the user can see none, the monitor counts as down; a separate read-only user is recommended. Counts as down when the number of systems with status `down` exceeds **Maximum down systems** (default 0); the first five system names go into the message.

- **Systems**: optional, comma separated system names (case insensitive); a trailing `*` means prefix, e.g. `web-*`. Counts as down when no system matches the filter.
- Paused systems are not counted; systems waiting for their first connection (`pending`) are noted in the message.
- A wrong username or password (HTTP 400) is reported in the message; redirects are not followed. Users that require OAuth or OTP are not supported.

#### Proxmox Backup Server {#pbs}

Each check reads `GET /api2/json/status/datastore-usage` on Proxmox Backup Server (default port 8007) with the `Authorization: PBSAPIToken=<id>:<secret>` header. Create the token under Configuration > Access Control > API Token and give it the Audit role on the datastores and `/system/tasks` (permissions given to the user must also be given to the token; without Sys.Audit the token only sees its own tasks, so with the task window on the monitor counts as down and says why). With a self-signed certificate turn on "Ignore TLS errors".

- Usage: counts as down when a datastore goes above "Maximum usage" (default 90%, 0 disables) or reports an error; the fullest datastore is noted in the message.
- Tasks: within the "Failed task window" (default 24 hours, 0 disables) failed tasks that ended in that time are read with `GET /api2/json/nodes/localhost/tasks?errors=1`. A task whose status starts with `WARNINGS` is noted in the message; any other failed backup, verification, prune, sync or garbage collection task counts as down and the first 5 are added to the message.
- Datastore filter: comma separated datastore names; tasks are filtered by their datastore too (the local datastore for a sync job). A listed datastore that is missing counts as down.

#### SABnzbd {#sabnzbd}

Each check reads `GET /api?mode=queue&output=json&apikey=` on the SABnzbd server (the API Key under Config > General > Security; the NZB key is not enough). For an install on a sub path, include it in the address (e.g. `https://home.example/sabnzbd`). The version, number of queued jobs, download speed and the smallest free space of the temporary/completed folders are written to the message, plus the `mode=warnings` warning count. When "Minimum free space (GB)" is above 0, free space below it counts as down. A paused queue is only noted in the message; with "Treat a paused queue as down" it counts as down. A wrong key returns an error with HTTP 200 and counts as down; 403 usually means SABnzbd's external access restriction.

#### changedetection.io {#changedetection}

Each check reads `GET /api/v1/watch` on the changedetection.io server with the `x-api-key` header (the key is under Settings > API). A watch with a non-empty `last_error` is failing; when failing watches exceed "Allowed failing watches" (default 0) it counts as down and the watches are named in the message with title (or address) and error text (first 5). Errors below the limit are only noted in the message. Paused watches are ignored. With a "Tag filter" only watches with that tag are requested (`?tag=`); if no active watch matches it counts as down. 401/403 means a key problem, 404 a wrong address or an old version (the API arrived in 0.40); redirects are not followed.

#### Glances {#glances}

Each check reads `GET /api/4/alert` on the server running `glances -w`; if the endpoint is missing (404), `/api/3/alert` is tried for older versions. Only unfinished alerts (`end` -1) count: a `CRITICAL` alert counts as down and alerts are named in the message with type and peak value (first 5). `WARNING` is noted in the message and counts as down when "Count warnings (WARNING) as down" is on. The type filter takes comma-separated alert types (`MEM`, `CPU`, `LOAD`, `FS`, `SENSORS`...), a trailing `*` matches a prefix. When Glances runs with `--password`, the password (username `glances` when empty) is sent with Basic authentication. When healthy, the host name from `/api/4/system` is added to the message. 401/403, 404 and redirects count as down with their own message; redirects are not followed.

#### Cloudflare Tunnel {#cloudflared}

Each check reads the unauthenticated `GET /ready` on the metrics address of the cloudflared connector; it reports the number of ready tunnel connections (`readyConnections`), and cloudflared answers 503 when there are none. Fewer ready connections than "Minimum connections" (default 1) counts as down. Fewer than "Expected connections" (`--ha-connections`, default 4) is noted in the message and counts as down when "Count missing connections as down" is on. When healthy, the version from the `build_info` line in `GET /metrics` is added. Recent versions pick a random metrics port; start cloudflared with `--metrics 127.0.0.1:2000` (or `0.0.0.0:2000` in Docker) and enter the address without `/ready`. Redirects are not followed.

#### Gotenberg {#gotenberg}

Each check reads the unauthenticated `GET /health` on the Gotenberg server; it reports the overall `status` and, under `details`, components such as `chromium` and `libreoffice` as `up` or `down` (Gotenberg answers 503 when a component is down, possibly with an `error` field). A `status` or component that is not `up`, a response that is not 200, or a body that is not the Gotenberg health JSON counts as down; failing components are named in the message with their error. When healthy, the version from `GET /version` is added to the message. If `API_ENABLE_BASIC_AUTH` is on, enter the username and password; basic auth is sent with both requests. `/health` stays unauthenticated even then, so a wrong password is detected from the `/version` response (401) and counts as down. If `API_ROOT_PATH` is set, include that path in the address. Redirects are not followed.

#### Gotify {#gotify}

Each check reads the unauthenticated `GET /health` on the Gotify server; it reports the `health` and `database` fields as `green` or another value (Gotify answers 500 with `database: red` when the database is unreachable). A field that is not `green`, a response that is not 200, or a body that is not the Gotify health JSON counts as down; failing fields are named in the message with their value. When healthy, the version from the unauthenticated `GET /version` is added to the message. If Gotify is served under a sub-path, include that path in the address. Redirects are not followed.

#### BookStack {#bookstack}

Each check reads the unauthenticated `GET /status` on the BookStack server; it reports the `database`, `cache` and `session` components as `true`/`false` (BookStack answers 500 when any of them fails; if the database is completely down no component list is returned and the message says so). A false component, a response that is not 200, or a body that is not the BookStack status JSON counts as down; failing components are named in the message. If BookStack is served under a sub-path, include that path in the address (e.g. `https://example.com/wiki`). Redirects are not followed.

#### Chatwoot {#chatwoot}

Each check reads the unauthenticated `GET /api` on the Chatwoot server; it reports `version`, `queue_services` (Redis) and `data_services` (PostgreSQL). If either service is not `ok`, the response is not 200, or the body is not the Chatwoot status JSON, the monitor counts as down; failing services are named in the message, and the version when healthy. Chatwoot does not renew its PostgreSQL connection on this endpoint, so it can keep reporting `failing` after the database is back; in that case a non-existent inbox is requested (`GET /public/api/v1/inboxes/bekci-denetim`, writes nothing) and a JSON 404 means the database is working. `queue_services` only looks at Redis: this type does not notice a stopped Sidekiq worker. A copied dashboard address (`/app/accounts/1/dashboard`) is reduced to the root. If Chatwoot is served under a sub-path, include it in the address (e.g. `https://example.com/support`). Redirects are not followed: fix the address if it redirects to a login page.

#### Sonarr / Radarr (*arr) {#arr}

Each check reads `GET /api/v3/health` (Sonarr, Radarr) or `GET /api/v1/health` (Lidarr, Readarr, Prowlarr) on the selected application with the API key (`X-Api-Key`). An error-level issue (e.g. the download client is unreachable) counts as down; warnings (e.g. an indexer is unavailable) go into the message, and with **Count warnings as down** they count as down too. **Ignored sources** (comma-separated, e.g. `UpdateCheck`) are not counted. The version from `/system/status` is added to the message. The key is under Settings > General in the application; add the URL Base to the address if you use one. A rejected key (401) counts as down.

#### Gatus {#gatus}

Each check reads `GET /api/v1/endpoints/statuses?page=1&pageSize=1` on the Gatus server and looks at the latest result of every endpoint (external endpoints included). When more endpoints than **Max failing endpoints** (default 0) have a failing latest result it counts as down; the first five failing endpoints are named in the message as `group/name: error or failed condition`. Endpoints without a result yet are not counted. With **Groups** (comma-separated, case-insensitive) only those groups are checked and a group with no endpoints counts as down. If Gatus is protected with `security.basic`, enter the username and password; OIDC is not supported. Redirects are not followed.

#### Frigate NVR {#frigate}

Each check reads `GET /api/stats` on the Frigate server. Use the unauthenticated internal port (`5000`, e.g. `http://10.0.0.5:5000`); the authenticated port 8971 answers 401. A camera whose `camera_fps` is 0 is not delivering frames and counts as down; failing cameras are named in the message. A camera turned off in Frigate (`enabled: false` in `GET /api/config`) is not counted and is shown as "turned off" in the message. With **Cameras** (comma-separated) only those cameras are checked and a listed camera that is missing from the response or turned off in Frigate counts as down. With **Max inference time (ms)** above 0, a detector whose `inference_speed` exceeds the limit counts as down. The version is added to the message when healthy. While Frigate starts, cameras report 0 frames for the first 20-30 seconds; choose the retry count accordingly to avoid an alert on restart. A page address copied from the browser (`/review`, `/#camera`) is reduced to the root automatically. Redirects are not followed.

#### Ory Kratos {#kratos}

Each check reads the unauthenticated `GET /health/ready` on the Ory Kratos server (admin 4434 or public 4433); this endpoint also checks the database connection. Anything other than 200, or a `status` field other than `ok`, counts as down; the error in the response (e.g. a failed database connection) is added to the message (Kratos hides the reason on the public port, use the admin port for details) and `GET /health/alive` tells whether the process is still alive ("alive but not ready"). When healthy, `GET /version` is read and the version is added to the message (recent versions serve it only on the admin port). Redirects are not followed.

#### PocketBase {#pocketbase}

Each check reads the unauthenticated `GET /api/health` on the PocketBase server (default 8090); anything other than 200, a body that is not JSON, or a `code` field other than 200 counts as down. If PocketBase is served under a sub-path behind a reverse proxy, include that path in the address (e.g. `https://example.com/pb`). Redirects are not followed.

#### MLflow {#mlflow}

Each check reads the unauthenticated `GET /health` on the MLflow tracking server (default 5000); anything other than 200, or a body other than `OK`, counts as down. Then `GET /version` is read and the version is shown in the message. Redirects are not followed.

- **Username and password**: optional. Set them when MLflow runs with `--app-name basic-auth`; requests are sent with Basic credentials and a rejection counts as down. Without credentials, the check still counts as up when the version cannot be read.

#### Unleash {#unleash}

Each check reads the unauthenticated `GET /health` on the Unleash server (default 4242); anything other than 200, or a health other than `GOOD`, counts as down. Unleash keeps saying `GOOD` when its database stops, so the unauthenticated `GET /auth/reset/validate` endpoint, which touches the database, is read next with an invalid token: no reply within 5 seconds or a 5xx counts as down, 401 and 404 are healthy. Redirects are not followed. If Unleash runs under a sub-path, include it in the address.

- **Unleash Edge**: when on, `GET /internal-backstage/ready` on Unleash Edge (default 3063) is read and the status must be `READY`; Edge returns 503 `NOT_READY` when it could not fetch flags from upstream Unleash.

#### Langfuse {#langfuse}

Each check reads the unauthenticated `GET /api/public/health` on the Langfuse web container (default 3000); anything other than 200, or a status other than `OK`, counts as down. Redirects are not followed. When up, the message shows the Langfuse version. A pasted page address (`/project/...`) is reduced to the root.

- **Also check the database**: when on, the request adds `failIfDatabaseUnavailable=true`; Langfuse returns 503 when it cannot reach Postgres, which counts as down. When off, the monitor stays up even if Postgres is down.
- This endpoint does not cover ClickHouse or Redis; add separate monitors for them.

#### Hugging Face TGI {#tgi}

Each check reads `GET /health` on the Text Generation Inference server; anything other than 200 (TGI returns 503 while the model loads or is unhealthy) counts as down. Redirects are not followed. When up, the message shows the model id and TGI version read from `GET /info`.

- **Expected model**: when entered, it is compared with `model_id` from `/info` (case-insensitive); a different loaded model counts as down.
- **Access token**: sent as a Bearer token when TGI runs with `--api-key` or behind an authenticating proxy. TGI's `--api-key` only protects the generation endpoints; `/health` and `/info` stay open without a token, so an entered token is tested on every check with an empty-body `POST /tokenize` (nothing is generated). If it is rejected (401/403) the monitor counts as down.
- An address copied from an endpoint such as `/v1`, `/docs` or `/health` is reduced to the root automatically.

#### vLLM {#vllm}

Each check reads `GET /health` on the vLLM server (default 8000); anything other than 200 (vLLM returns 503 when the engine is not ready) counts as down. Redirects are not followed.

- **Model**: when entered it is looked up in `GET /v1/models` (served name or Hugging Face name); if missing the monitor counts as down and the served models are shown in the message.
- **Maximum waiting requests**: when above 0, `vllm:num_requests_waiting` in `GET /metrics` (multiple engines are summed) above this limit counts as down; the message shows running and waiting requests.
- **Access token**: if vLLM was started with `--api-key`, the `/v1` endpoints require a Bearer token; enter it for the model check. A token you enter is verified on every check even without a model; if it is rejected the monitor counts as down.
- An address ending in `/v1`, or copied from an endpoint such as `/docs` or `/v1/models`, is reduced to the root automatically.
- vLLM may still answer `/health` with 200 and report an empty queue while the engine is stuck and requests get no response (e.g. a long compilation on the first request after startup). To verify that answers are really generated, add an HTTP monitor that calls `POST /v1/completions`.

#### Mattermost {#mattermost}

Each check reads `GET /api/v4/system/ping?get_server_status=true` (default 8065). Authentication is optional: a personal access token (Bearer); needed if the server does not report database and file store status to unauthenticated requests. The monitor is down when any of these holds:

- `status` is not `OK`.
- `database_status` is not `OK`: Mattermost cannot reach its database.
- `filestore_status` is not `OK`: the local disk or S3 file store cannot be written (turn off with **Ignore file store**).

If the server does not report details, only the overall status is evaluated and the message says so.

#### Zammad {#zammad}

Each check reads `GET /api/v1/monitoring/health_check?token=<token>`. The **Monitoring token** is required: in Zammad it is shown on the Admin > System > Monitoring page; it is stored as a secret and the address is never shown in error messages. When the response has `healthy` set to `false` it counts as down; the message contains the issue count and the first issues (e.g. an email channel error, a scheduled job that is not running, piled-up background jobs). A rejected token (HTTP 401/403) counts as down, and so does Zammad losing its database (HTTP 500).

Enter the Zammad root address; the health check address on the Monitoring page can be pasted as is and is reduced to the root address. A stopped scheduler is not reported at once but after Zammad's own allowance (about 8 minutes on top of the job's interval). Zammad does not check Elasticsearch or the websocket service on this endpoint; add separate monitors for them.

- **Ignored issues** (advanced): comma-separated text fragments (case-insensitive). Issues containing one of them do not count as down; when all issues are ignored the message gives the number of ignored issues.

#### Camunda 8 / Zeebe {#zeebe}

Each check reads `GET /v2/topology` from the Zeebe gateway REST API (default 8080; not gRPC 26500); on 8.5 and older `/v1/topology` is tried. The monitor is down when the gateway sees no brokers or a partition has no leader; the message shows the broker and partition counts and the first problem partitions.

- **Expected brokers**: down when the gateway sees fewer brokers; 0 means the size the cluster reports (`clusterSize`).
- **Max unhealthy partition replicas**: down when `unhealthy` or `dead` partition replicas exceed this (default 0).
- **Access token** or **username / password** (advanced): a Bearer token for an OIDC-protected gateway, a user for installations with Basic authentication (8.8+); not both, stored as secrets. Leave empty when authentication is off.

#### VictoriaMetrics vmalert {#vmalert}

Each check reads `GET /api/v1/rules` on the vmalert HTTP address (default 8880). It counts as down when the number of rules whose evaluation fails (`health: err`) exceeds **Max failing rules** (default 0); the first errors are shown in the message as `group/rule: error`. When **Groups** lists comma-separated names, only those rule groups are checked and a missing group counts as down.

When **Max firing alerts** is above 0, `GET /api/v1/alerts` is read and it counts as down if `firing` alerts (only in the filtered groups, if any) exceed that value; `pending` alerts are not counted. If vmalert is protected by `-httpAuth.username`, the username and password are sent with Basic auth. Redirects are not followed.

#### Grafana Tempo {#tempo}

Each check reads `GET /ready` (default port 3200). A 503 response counts as down; the reason Tempo reports (e.g. the ingester warm-up period) is shown in the message.

Then `GET /status/services` is read and it counts as down if any service is not **Running** (Failed, Terminated, Starting, Stopping); the failure reason is added to the message. When **Services** lists comma-separated names, only those services are checked and a listed service that is missing counts as down. On older versions without this endpoint only the `/ready` result is used. Service names depend on the version: Tempo 3 has no `ingester` or `compactor`, they were replaced by `live-store` and `backend-scheduler`; take the names from the `/status/services` output.

In microservices mode each component (distributor, live-store, querier...) can be added as its own monitor with its own address. When Tempo is behind a proxy, the username and password are sent with Basic auth. Redirects are not followed.

#### Centrifugo {#centrifugo}

Each check reads `GET /health` (Centrifugo needs `health.enabled`; if `internal_port` is used, give that address). Any non-200 response counts as down.

When an **API key** (`http_api.key`) is given, `POST /api/info` is read from the server API and it counts as down if:

- the cluster node count falls below **Min nodes** (1 in the form),
- connected clients across all nodes exceed **Max clients** (0 = off).

Redirects are not followed. The key is sent in both the `X-API-Key` and `Authorization: apikey` headers.

#### Redpanda {#redpanda}

Each check reads `GET /v1/cluster/health_overview` from the admin API (any node, default port 9644). The **Admin API address** is the admin API, not the Kafka port (9092). The monitor is down when any of these holds:

- No controller is elected, or a node is in recovery mode (`recovery_mode_enabled`).
- **Max down nodes**: more nodes than this are down (0: all must be up). The first 5 node ids are in the message. Nodes low on disk space are also shown but do not count as down on their own.
- **Max leaderless partitions** and **Max under-replicated partitions**: the counts exceed these limits (both 0). Under-replicated partitions may appear briefly during rolling restarts; raise the limit or the retry count if needed.
- **Min cluster nodes**: the cluster has fewer nodes than this. 0: off.
- With `admin_api_require_auth`, give a superuser (SCRAM) name and password in the advanced settings; they are sent with Basic auth and the password is hidden in API responses.

#### Kafka Connect {#kafka-connect}

Reads the version from `/` and then the state of every connector and its tasks from `/connectors?expand=status` in a single request on the Kafka Connect REST API (usually 8083); versions before 2.3 use `/connectors/<name>/status` per connector. The **Kafka Connect address** can be any worker; expose the REST API only on the internal network.

- **Connectors**: comma separated connector names; only these are read, and a missing connector is down. Empty checks all connectors.
- **Failed limit**: the monitor is down when more connectors and tasks than this are `FAILED` (0 = even a single failed task); the message shows the first line of the first error's stack trace. Connectors and tasks not assigned to any worker (`UNASSIGNED`) count as failed too; deliberately stopped `PAUSED` and `STOPPED` are not counted and are listed as "not running". On Kafka 3.9 and later the worker `/health` endpoint is also checked: a worker that cannot reach the Kafka cluster marks the monitor down even if its connectors still show as running.
- **Username / password**: required when the REST API is protected with Basic authentication; the password is stored as a secret.

#### AdGuard Home / Pi-hole {#dnsfilter}

Checks that blocking on an ad and tracker blocking DNS server is really on; when someone pauses it "for 5 minutes" and forgets, an incident is opened.

- **AdGuard Home**: `/control/status` is read with the login user (Basic auth); the monitor is down when `running` is false or protection (`protection_enabled`) is off. Temporary pauses count as off too.
- **Pi-hole (v6 and later)**: a session is opened with the web interface password via `/api/auth`, and the monitor is down when `/api/dns/blocking` is not `enabled`; the session is closed after every check (the session limit does not fill up). If two-factor authentication is on, create an **app password** under Settings > Web interface / API and enter that. Pi-hole v5 (`/admin/api.php`) is not supported.
- **Check blocklists**: down when filtering is off, no list is enabled or the lists are empty (0 rules; usually the lists fail to download). On Pi-hole the gravity domain count and last update come from `/api/stats/summary`. With a **List age limit**, it is also down when the oldest enabled list has not been updated for that many hours.
- The password is stored as a secret; it must be entered again when the address, product or username changes.

#### Nextcloud {#nextcloud}

`status.php` at the Nextcloud root address is read without authentication; the monitor is down when there is no answer, the installation is not completed, **maintenance mode** is on or a **database upgrade is pending** (`occ upgrade` was not run after an update). When Nextcloud runs under a sub path, include the path (`https://example.com/nextcloud`). Redirects are not followed: when the HTTP address redirects to HTTPS, enter the address with `https://`.

- **serverinfo token** (optional, stored as a secret): set on the server with `occ config:app:set serverinfo token --value <token>` and sent in the `NC-Token` header; no admin account is needed. When set, the free space of the data folder and pending updates from the serverinfo endpoint appear in the message; a wrong token shows an HTTP 401 message.
- **Minimum free space (GB)**: down when the free space drops below this (0 = off; needs the token).
- **Down when updates are available**: when on, a pending core or app update opens an incident; when off it only appears in the message.

#### Syncthing {#syncthing}

The REST API of the Syncthing GUI (usually 8384) is read with the **API key** (Actions > Settings > General; sent as `X-API-Key` and stored as a secret). `/rest/system/status` is read first; a wrong key shows an HTTP 403 message. If the GUI only listens on `127.0.0.1`, run the check from an agent (probe) on the same server.

- **Check devices**: `/rest/config/devices` and `/rest/system/connections` show whether added devices are connected; paused devices are not counted. The monitor is down when disconnected devices exceed the **Disconnected device limit**. The **Devices** filter accepts names or IDs (full or the first 7 characters); use it to leave out devices that are only online occasionally, such as laptops.
- **Check folders**: `/rest/db/status` is read for each folder. A folder in `error` state (e.g. `folder marker missing`, folder path lost) or with more failing items than the **Failing item limit** is down; the first failing file from `/rest/folder/errors` is added to the message. Paused folders are skipped. The **Folders** filter accepts IDs or labels.
- A device or folder named in a filter that is not found is down.

#### Kong Gateway {#kong}

Reads `/status` from the Kong admin API (usually 8001) or status API (`status_listen`, usually 8100) first: when `database.reachable` is false the monitor is down. Then `/status/ready` (Kong 3.3+) is read; HTTP 503 (e.g. no configuration loaded in DB-less mode) is down, and 404 on older versions is ignored. The message shows active connections and total requests. Expose the **Kong admin address** only on the internal network.

- **Admin token**: sent in the `Kong-Admin-Token` header when RBAC is enabled and stored as a secret; a 401/403 answer is down.
- **Upstreams**: comma separated upstream names; `/upstreams/<name>/health` is read for each (needs the admin API; with the status API address the monitor is down). All targets are read for upstreams with more than 100. `UNHEALTHY` or `DNS_ERROR` targets are unhealthy, `HEALTHCHECKS_OFF` is not; a missing upstream or one without targets is down.
- **Unhealthy target limit**: the monitor is down when more targets than this are unhealthy (0 = even a single unhealthy target).
- **Active connection limit**: the monitor is down when `connections_active` exceeds this (0 = off).

#### Envoy {#envoy}

Reads `/ready` from the Envoy admin interface (usually 9901) first: when it returns HTTP 503 with a state other than `LIVE` (e.g. `PRE_INITIALIZING`) the monitor is down. Then the hosts of every cluster are read from `/clusters?format=json`. A host whose active health check (`failed_active_health_check`) or outlier check (`failed_outlier_check`) failed, whose EDS status is `UNHEALTHY`, `DRAINING` or `TIMEOUT`, or whose active check timed out is unhealthy; `DEGRADED` is not counted. The message shows the first five unhealthy hosts as `cluster/address (reason)`. **Envoy admin address** is the address of the admin listener (e.g. `http://envoy.example.com:9901`). The admin interface has no authentication and also has endpoints that change the configuration: expose it only on the internal network.

- **Clusters**: comma separated cluster names; when given only these are counted, and a cluster that is missing or has no hosts (e.g. its name does not resolve) is down. Empty: all clusters; clusters without hosts are only noted in the message, and the monitor is down when no cluster has any host.
- **Unhealthy host limit**: the monitor is down when more hosts than this are unhealthy (0 = even a single unhealthy host).

#### Caddy {#caddy}

Reads `/reverse_proxy/upstreams` from the Caddy admin API (usually 2019). An upstream whose failure count (`fails`) is above zero is failing; the message shows the first five failing upstream addresses with their failure counts. `fails` is filled by passive health checks: without `fail_duration` in `reverse_proxy` it always stays 0. An upstream taken down by active health checks (`health_uri`) does not show in this list; Bekci reads it from the `caddy_reverse_proxy_upstreams_healthy` metric at `/metrics` on the same address and counts it as failing. **Caddy admin address** is only the scheme, host and port (e.g. `http://caddy.example.com:2019`). The admin API has no authentication and listens on `localhost:2019` by default; for remote checks open the `admin` address on the internal network (when it listens on a non-wildcard address add the address Bekci uses to `origins`, otherwise HTTP 403 is returned).

- **Upstream addresses**: comma separated addresses (as in the Caddyfile, e.g. `app1:8080`); when given only these are counted and an address missing from the list is down. Empty: all upstreams; with no upstreams at all the monitor is down.
- **Failing upstream limit**: the monitor is down when more upstreams than this limit are failing (0: a single failing upstream is enough).

#### Traefik {#traefik}

Reads `/api/overview` from the Traefik API and adds up the error counts of HTTP, TCP and UDP routers, services and middlewares. When a router (e.g. one pointing to a missing service) or service is in error, their names are fetched with `?status=disabled` and shown in the message with the first error text. **Traefik address** is where the API is served (with `api.insecure=true` usually `http://traefik.example.com:8080`); include the sub path if it is served under one.

- **Check**: API overview (default), API overview and `/ping`, or `/ping` only (when the API is disabled). `/ping` answers `OK` when `ping` is enabled in the Traefik configuration.
- **Allowed errors**: down when the error total exceeds this (default 0). With **Count warnings too** warnings are added to the total.
- **Credentials**: username and password when the dashboard and API sit behind a `basicauth` middleware; the password is stored as a secret.

#### Prometheus Pushgateway {#pushgateway}

Reads the Pushgateway `/-/healthy` and `/api/v1/metrics` endpoints. The **Pushgateway address** is its HTTP address (default 9091). Down when the health check does not return 200. For each group (job and grouping labels) `push_time_seconds` is the time of the last successful push; it tells you whether batch jobs such as cron or backups are still running.

- **Maximum push age (min)**: down when a group's last successful push is older than this (60 in the form). Pick a little more than the job's run interval; 0: off.
- **Jobs**: comma-separated job names. When empty all groups are evaluated; when set only these jobs are, and a job with no group (never pushed or its group was deleted) is also down.
- Down when the group's last push was rejected (`last_push_successful` false). When basic auth is enabled in the web config, enter the username and password in the advanced settings.

#### Prometheus targets {#prom-targets}

Reads `/api/v1/targets?state=active` from the Prometheus API and counts scrape targets whose `health` is `down`. One monitor watches whether every exporter (node_exporter, mysqld_exporter, ...) is being scraped. **Prometheus address** is scheme, host, port and a sub path if needed (e.g. `http://prometheus.example.com:9090` or `https://x.example.com/prometheus`); VictoriaMetrics and Thanos Query serve the same endpoint.

- **Allowed down targets**: down when the number of `down` targets exceeds this (default 0). The message lists the first five targets as `job/instance` and the `lastError` text of the first one. Targets not scraped yet (`unknown`) are not counted.
- **Jobs**: comma separated `job` names (the scrape pool name when the label is missing). Empty: all active targets are checked; a listed job with no targets (wrong name, service discovery returned nothing) makes the monitor down.
- **Credentials**: username and password when `web.config.yml` or a proxy in front requires Basic authentication, or a token when it requires Bearer; they cannot be used together and secrets are stored hidden.

#### Patroni {#patroni}

Reads `/cluster` from the Patroni REST API of a member (usually port 8008, not the PostgreSQL port 5432); every member of the cluster comes in one response, so one monitor is enough (add a second one for another member in case that member goes down). **Patroni address** is only scheme, host and port (e.g. `http://pg1.example.com:8008`); a `/cluster` or `/patroni` address copied from the browser is reduced to the root.

- With no running leader (`leader`, or `standby_leader` in a standby cluster) the monitor is down; when `pause` is on the message says "maintenance mode on".
- **Unhealthy member limit**: members not in `running` or `streaming` state (e.g. `stopped`, `starting`, `crashed`) are counted; above the limit the monitor is down (0: one member is enough). The message lists the first five members with their state.
- **Minimum healthy members**: a stopped or crashed member drops out of the `/cluster` list entirely once its Patroni TTL (30 s by default) expires and is not counted as unhealthy; enter the cluster size here, the monitor is down when fewer members are healthy (0: not checked).
- When the DCS (etcd, Consul, ZooKeeper) is unreachable Patroni answers `/cluster` with HTTP 503; the message says so.
- **Lag limit (MB)**: down when the `lag` of the most lagging replica exceeds this, or when the lag is `unknown` (0: not checked).
- **Username / password**: sent with Basic authentication when `restapi.authentication` also covers GET requests (with default Patroni settings `/cluster` is readable without credentials); the password is stored as a secret.

#### Consul {#consul}

First reads `/v1/status/leader`: an empty answer means the cluster has no leader (Raft quorum lost) and the monitor is down. With a leader it counts health checks in critical state via `/v1/health/state/critical`. **Consul address** is only the scheme, host and port (e.g. `http://consul.example.com:8500`).

- **Services**: comma separated service names; when empty all critical checks are counted, node checks (e.g. `serfHealth`) included.
- **Critical check limit**: the monitor is down when the number of critical checks exceeds this limit (0: a single critical check is enough). The message lists the first five as `service@node`.
- **ACL token**: sent in the `X-Consul-Token` header when ACLs are enabled; a token with `node:read` and `service:read` is enough. The token is stored as a secret and not shown on the edit screen.

#### Alertmanager {#alertmanager}

First reads `/-/ready` from a Prometheus Alertmanager address (usually 9093); when it does not return 200 the monitor is down. Then `/api/v2/status` is read: when the cluster status is not `ready` (`settling`: still converging with peers after start) the monitor is down; a setup with clustering disabled (`--cluster.listen-address=""`, single node) is fine. **Alertmanager address** is the scheme, host and port; if `--web.route-prefix` is used, add the prefix too (e.g. `http://am.example.com:9093/alertmanager`).

- **Minimum peer count**: the monitor is down when the number of peers seen in the cluster (including this node) drops below this; the message shows the addresses of the peers seen. A cluster that lost a peer or split sends duplicate notifications. 0: not checked. With clustering disabled and a limit set, the monitor is down.
- **Username / Password** (advanced): only needed when Basic auth is enabled with `web.config.file`. The password is stored as a secret.

#### Couchbase {#couchbase}

Reads `/pools/default` from a node's management address (usually 8091, HTTPS 18091). The `status` and `clusterMembership` of every node are checked: a node that is not `healthy` (`unhealthy`, `warmup`) or has been failed over (`inactiveFailed`) is unhealthy. **Couchbase address** is only the scheme, host and port (e.g. `http://cb.example.com:8091`); a dashboard address copied from the browser (`/ui/index.html#/...`) is reduced to the root. Couchbase 8.0 removes a failed-over unreachable node from the list entirely: only the unbalanced cluster remains, and the message says so; turn on **Alert when unbalanced** to get a red monitor in that case.

- **Unhealthy node limit**: the monitor is down when more nodes than this limit are unhealthy (0: a single node is enough). The message shows the names and states of the first five nodes.
- **Alert when unbalanced**: when on, the monitor is down while the cluster needs a rebalance (`balanced` false; e.g. a node was added or removed), but not while a rebalance is running. Nodes added but not yet rebalanced (`inactiveAdded`) are always listed in the message.
- **Username / Password**: sent with Basic auth and required. Any Couchbase user can read the cluster nodes (even one limited to a single bucket); the read-only **Read-Only Admin** role is recommended, and without permission a 403 hint is shown. A node that has not joined a cluster answers 404. The password is stored as a secret.

#### CouchDB {#couchdb}

Reads `/_up` from a node's HTTP address (usually 5984); when the answer is not `{"status":"ok"}` (e.g. `maintenance_mode` while the node is in maintenance mode) the monitor is down. **CouchDB address** is only the scheme, host and port (e.g. `http://couch.example.com:5984`).

- **Check cluster nodes**: when on, `/_membership` is read; nodes listed in `cluster_nodes` that this node is not connected to (not in `all_nodes`) count as missing. The message shows the names of the first five missing nodes. This endpoint needs a server admin.
- **Missing node limit**: the monitor is down when more cluster nodes than this limit are disconnected (0: a single missing node is enough).
- **Username / Password**: sent with Basic auth; a server admin is needed for the cluster check, and for `/_up` too when `require_valid_user` is on. The password is stored as a secret.

#### Nomad {#nomad}

First reads `/v1/status/leader`: an empty answer (or "No cluster leader" from the server) means the cluster has no leader and the monitor is down. With a leader it counts client nodes via `/v1/nodes`. **Nomad address** is only the scheme, host and port (e.g. `http://nomad.example.com:4646`); a `/ui/...` address copied from the browser is accepted too.

- **Datacenters**: comma separated datacenter names; when empty all nodes are counted. When no node matches the filter (or the cluster has no clients) the monitor is down.
- **Unhealthy node limit**: the monitor is down when more nodes than this limit are not `ready` (`down`, `disconnected`, `initializing`) (0: a single node is enough). The message lists the first five with their state.
- **Count draining nodes too**: when on, nodes in `drain` or scheduling-`ineligible` state are counted as unhealthy too; leave it off if nodes drained for maintenance should not alert.
- **ACL token**: sent in the `X-Nomad-Token` header when ACLs are enabled; a token with `node:read` is enough. The token is stored as a secret.

#### PgBouncer {#pgbouncer}

Connects to the PgBouncer admin console (the virtual `pgbouncer` database, usually port 6432) and runs `SHOW POOLS`. The user must be listed in `stats_users` (read only) or `admin_users` in `pgbouncer.ini`; otherwise the message says so.

- **Pools**: comma separated database names; when empty all pools except the admin console are counted. A listed pool that does not exist in PgBouncer makes the monitor down.
- **Waiting client limit**: the monitor is down when the total of clients waiting for a server connection (`cl_waiting`) exceeds this limit (0: off).
- **Longest wait limit**: the monitor is down when the longest time a client has waited (`maxwait`) exceeds this many seconds (0: off, default 5 s). The message names the `database/user` pool with the longest wait.
- The password is stored as a secret; it must be entered again when the user name or SSL mode changes.

#### CockroachDB {#cockroach}

Reads the unauthenticated `/health?ready=1` endpoint on the DB Console (HTTP) port of a node (usually 8080; not the SQL port 26257). When the node is draining, not live or cannot reach the cluster, CockroachDB returns 503 and the monitor is down; CockroachDB's error message is shown.

- **Check nodes**: the liveness of every node in the cluster is read from `/api/v2/nodes/`, so one monitor sees the whole cluster (add a second monitor for another node in case that node goes down). The monitor is down when `DEAD` or `UNAVAILABLE` nodes exceed the **Unhealthy node limit**; decommissioned (`DECOMMISSIONED`) nodes are not counted. With **Also count draining nodes**, `DRAINING` and `DECOMMISSIONING` are counted too.
- A node that is shut down cleanly stays `DRAINING` until `server.time_until_store_dead` (default 5 minutes) passes: the monitor stays up during that time and the message shows the number of draining nodes. Turn on **Also count draining nodes** to be alerted right away.
- On a secure (certificate) cluster the node list requires login: create a user with a SQL password and grant read-only access (admin is not needed), then enter the username and password in the monitor. Each check logs in with `/api/v2/login/` and logs out at the end.

```text
CREATE USER bekci WITH PASSWORD 'a-long-password';
GRANT SYSTEM VIEWCLUSTERMETADATA TO bekci;
```

- If the cluster uses its own certificate authority, choose **Ignore TLS errors** for an HTTPS address. No username is needed on an `--insecure` cluster.

#### ProxySQL {#proxysql}

Connects to the ProxySQL admin interface (MySQL protocol, default port 6032) and reads the `stats_mysql_connection_pool` table. The default `admin:admin` and `stats:stats` users can only connect locally; for remote checks add a new read-only user:

```text
SET admin-stats_credentials='stats:stats;bekci:<password>';
LOAD ADMIN VARIABLES TO RUNTIME;
SAVE ADMIN VARIABLES TO DISK;
```

- **Unhealthy backend limit**: the monitor is down when the number of backends in `SHUNNED` or `OFFLINE_HARD` state exceeds this limit (default 0). The message shows the hostgroup, address and state.
- A hostgroup in scope with no `ONLINE` backend left makes the monitor down regardless of the limit.
- **Hostgroups**: comma separated numbers (e.g. `10,20`); when empty all are checked, a listed hostgroup that is not found makes the monitor down.
- **Count OFFLINE_SOFT backends as unhealthy**: when off, backends drained manually for maintenance are not counted.

#### MariaDB MaxScale {#maxscale}

Each check reads `GET /v1/servers` and `GET /v1/monitors` from the MaxScale REST API (default 8989) with Basic authentication (default `admin` / `mariadb`; a read-only `basic` account is enough). Enable `admin_host` if the REST API is reached from another host. The monitor is down when any of these holds:

- Servers that are `Down` or not `Running` exceed **Max down servers** (default 0); the first 5 are in the message. Servers in `Maintenance`, `Draining` or `Drained` are intentionally not counted.
- No server is in the `Master` state (turn off with **Consider up without a Master** for read-only routing).
- A monitor (`mariadbmon`, `galeramon`) is not `Running`: server states are no longer updated.
- **Servers** (advanced): comma-separated MaxScale server names; empty means all. A missing server makes the monitor down.

#### ArangoDB {#arangodb}

Each check reads `GET /_admin/server/availability` (default 8529). Authentication is optional: Basic (username + password) or a **JWT token** (Bearer), not both. If given, they are also verified with `GET /_api/user/<user>` (no access to the `_system` database needed); rejected credentials count as down. The monitor is down when any of these holds:

- The server returns HTTP 503: starting, shutting down or an active failover follower.
- The server is in read-only mode (turn off with **Consider up in read-only mode**).
- With **Check cluster health** on, `GET /_admin/cluster/health` is read from a coordinator; nodes (DBServer, coordinator, agent) whose `Status` is not `GOOD` exceed **Max unhealthy nodes** (default 0); the first 5 are in the message. If the address is not a coordinator the message says so.

#### YugabyteDB {#yugabyte}

Each check reads `GET /api/v1/health-check` from the yb-master web interface (default 7000). It counts as down if the number of dead tablet servers exceeds **Max dead nodes** (default 0), if under-replicated tablets exceed **Max under-replicated tablets** (default 0), or, on newer versions, if any tablet has no leader; the message lists the first 5 dead node IDs. A non-leader master redirects to the leader (up to 3 redirects are followed). Under-replicated tablets may rise briefly while adding nodes or rebalancing; raise the limit if needed.

#### Pgpool-II {#pgpool}

Connects to the Pgpool-II PostgreSQL port (default 9999) and runs `SHOW POOL_NODES`; Pgpool answers this command itself. Any user that can connect through Pgpool is enough (`pool_hba.conf` and the backend `pg_hba.conf` must allow it).

- **Down node limit**: the monitor is down when the number of nodes in `down` or `quarantine` state exceeds this limit (default 0). `unused` nodes are not counted. The message shows the node number, address and state.
- No running primary node (`primary`, `main` in native replication mode) makes the monitor down regardless of the limit.
- **Replication delay limit (MB)**: the monitor is down when the `replication_delay` of the furthest replica exceeds this limit (0: off). `sr_check_period` must be enabled in Pgpool for the value to be filled.
- **Also count nodes with pg_status down** (Pgpool 4.3+): a node Pgpool sees as `up` whose PostgreSQL is actually down (`pg_status` down) is counted as down.
- The password is stored as a secret; it must be entered again when the user name, database or SSL mode changes.

#### S3 backup freshness {#s3}

Lists the objects in a bucket, or under a **Prefix**, in S3-compatible storage (AWS S3, Cloudflare R2, MinIO, Backblaze B2, Wasabi, Hetzner Object Storage...) with ListObjectsV2 and looks at the **newest** object. When the newest object is older than **Maximum age** hours (26 is recommended for daily backups) or smaller than **Minimum size** (KB), the monitor is down; the message shows the object name, age and size. No objects under the prefix also means down. Empty "folder" objects ending in `/` are not counted. Objects are returned by name, so all of them are scanned; with more than 20,000 objects only the first 20,000 are checked (the message says so), narrow the prefix in that case.

**Endpoint** is only the scheme and host (e.g. `https://s3.eu-central-1.amazonaws.com`, `https://<account>.r2.cloudflarestorage.com`, `http://minio:9000`); the bucket name has its own field. **Region** defaults to `us-east-1`, use `auto` for R2. Turn on **Path-style addressing** for MinIO and most self-hosted storage; when off, requests go to `bucket.endpoint` (AWS). Requests are signed with AWS Signature Version 4; list permission is enough and object contents are not read. Example AWS IAM policy:

```
{"Version": "2012-10-17", "Statement": [{"Effect": "Allow", "Action": "s3:ListBucket", "Resource": "arn:aws:s3:::backups"}]}
```

With an empty access key the request is sent unsigned (public bucket). Each check makes at least one list request, so the shortest check interval is 5 minutes.

#### HAProxy {#haproxy}

Reads the CSV output of the HAProxy stats page (`<stats uri>;csv`; `;csv` is appended automatically). **Stats page address** is the `stats uri` address from the configuration:

```
frontend stats
  bind 127.0.0.1:8404
  stats enable
  stats uri /stats
  stats auth bekci:secret-password
```

A fully down backend (BACKEND row DOWN) always marks the monitor down. Otherwise servers in DOWN state are counted per backend; when the count exceeds **Allowed down servers** (default 0) the monitor is down and the message lists the backend and server names. Servers in maintenance (MAINT), draining (DRAIN), without health checks, and transitional states such as "UP 1/3" are not counted. If **Backends** lists comma-separated names, only those are checked; a listed name missing from the output (wrong name or changed configuration) marks the monitor down. When empty, all backends with servers are checked. If you use `stats auth`, enter the username and password; wrong credentials are reported separately in the message.

#### Proxmox VE {#proxmox}

Reads nodes, VMs/CTs and storage from the Proxmox VE API in a single request (`/api2/json/cluster/resources`). The **Proxmox address** is only scheme, host and port (e.g. `https://pve.example.com:8006`); the address of any node in the cluster is enough. Turn on **Ignore TLS errors** for a self-signed certificate.

Create a read-only API token (Datacenter > Permissions > API Tokens) and grant the **PVEAuditor** role on `/`. With privilege separation on, the token only has the permissions it shares with the user: grant the role to both the user and the token. From the command line:

```
pveum user add bekci@pve
pveum user token add bekci@pve izle --privsep 1
pveum acl modify / --users bekci@pve --roles PVEAuditor
pveum acl modify / --tokens 'bekci@pve!izle' --roles PVEAuditor
```

The **API token ID** is `bekci@pve!izle`, the **API token secret** is the value the command prints (stored hidden in the panel). The check:

- With **Nodes** empty every node in the cluster must be online, otherwise only the listed ones; a listed node that does not exist marks the monitor down.
- Every ID in **VMs/CTs that must run** must exist and be `running`; the message shows the ID, name and state of those that are not.
- With **Storage usage limit** above 0, no enabled storage on the selected nodes may exceed it and all of them must be reachable (a disk that is not mounted or an NFS server that does not answer marks the monitor down). Disabled storage is not checked; disable storage you do not use in Proxmox. The usage of shared storage (NFS, Ceph) is counted once.

A wrong token and missing permissions are reported with separate messages. Proxmox does not return an error to a token without permissions, it only shows the nodes: if a VM/CT or storage check is set and none are visible, the monitor is down. States come from the `pvestatd` service on the node; if that service stops, Proxmox keeps reporting the old state for about 5 minutes, then the monitor goes down.

#### Kafka {#kafka}

Connects with the Kafka wire protocol, without an external library, to the first reachable broker in **Broker addresses** (comma separated `host:port`, at most 10; port 9092 if omitted) and reads the cluster metadata. The message shows the broker count and the controller. Works with Kafka 2.x/3.x/4.x (including KRaft) and Redpanda.

If **Topic** is set, it checks that the topic exists and every partition has a leader: a missing topic or a partition without a leader marks the monitor down. Under-replicated partitions (ISR below the replica count) only show in the message and do not mark the monitor down.

**Use TLS** connects to an SSL listener. For **Authentication** you can choose SASL/PLAIN, SCRAM-SHA-256 or SCRAM-SHA-512; PLAIN sends the password in clear text, so use it together with TLS. With SCRAM the broker's signature is verified as well. A user that can only read cluster metadata is enough:

```bash
kafka-configs.sh --bootstrap-server kafka1:9092 --alter \
  --add-config 'SCRAM-SHA-512=[password=a-strong-password]' \
  --entity-type users --entity-name bekci
kafka-acls.sh --bootstrap-server kafka1:9092 --add \
  --allow-principal User:bekci --operation Describe --topic events
```

**Write a test message** (when a topic is set) writes a small message with the value `bekci deneme <time>` to partition 0 of the topic on every check (acks=1, sent to the partition leader): it shows the write path works, not only reads. Grant the user `--operation Write` on that topic and use a dedicated check topic (e.g. short `retention.ms`) so your consumers are not surprised. If the write fails (not authorized, not enough replicas, leader unreachable) the monitor goes down and the reason is shown in the message.

**Consumer group** (with a topic set) measures the group's lag on that topic: committed offsets come from the group coordinator (OffsetFetch), end offsets from each partition leader (ListOffsets), and the differences are summed. The message shows `group <name> lag <number>`; partitions without a committed offset are left out and their count is shown. When **Max lag** is above zero, the monitor is down once the total exceeds it, and the message names the partition furthest behind. The monitor is also down when the group has no committed offsets on the topic at all (wrong group name or the consumer never ran). Give the user Describe on the group:

```bash
kafka-acls.sh --bootstrap-server kafka1:9092 --add \
  --allow-principal User:bekci --operation Describe --group order-worker
```

If the broker does not support the chosen mechanism, the message lists the supported ones; a wrong username or password is reported separately.

#### Manual monitor {#manual}

Shows the status of a system monitored outside Bekci, or of a planned job, on status pages and in the incident flow. Bekci checks nothing for this type; there is no check interval and no retry. Pick **Manual** as the **Monitor type** and save; the **Up** / **Down** buttons on the detail page (with an optional note) change the status immediately. **Down** opens an incident and sends notifications, **Up** closes it. A script can do the same (full-access API key, editor or admin):

```
curl -X POST https://⟦bekci.example.com⟧/api/monitors/⟦ID⟧/manual \
  -H "Authorization: Bearer ⟦KEY⟧" -H "Content-Type: application/json" \
  -d '{"status":"down","msg":"Storage maintenance"}'
```

#### Incoming alert (Alertmanager / Grafana) {#incoming-alert}

Sends the alerts you already defined in Prometheus Alertmanager or Grafana to Bekci by webhook, so they go through the same incidents, notifications, acknowledgement and on-call flow. Bekci checks nothing for this type and there is no check interval. Pick **Incoming alert** as the **Monitor type** and save; then press **Create token** on the **Connection details** card of the detail page. The token (starts with `bki_`) is shown only once; if you lose it, **Rotate token** issues a new one and the old one stops working immediately. Only editors and admins can create tokens.

For Alertmanager, add a receiver to `alertmanager.yml` (the card shows the same snippet with the address and token filled in):

```yaml
receivers:
  - name: bekci
    webhook_configs:
      - url: https://⟦bekci.example.com⟧/api/incoming
        send_resolved: true
        http_config:
          authorization:
            type: Bearer
            credentials: ⟦TOKEN⟧
```

In Grafana, add a contact point of type Webhook under **Alerting > Contact points**, set the URL to `https://⟦bekci.example.com⟧/api/incoming`, set the **Authorization** header scheme to Bearer with the token as the credential in the optional settings, and attach it to a notification policy. For tools that cannot send headers the token can go in the path (`/api/incoming/⟦TOKEN⟧`), but the header is recommended because URLs can end up in logs. Manual test:

```bash
curl -fsS -X POST https://⟦bekci.example.com⟧/api/incoming \
  -H "Authorization: Bearer ⟦TOKEN⟧" -H "Content-Type: application/json" \
  -d '{"version":"4","status":"firing","alerts":[{"status":"firing","labels":{"alertname":"DiskFull","severity":"critical","instance":"db1:9100"},"annotations":{"summary":"db1 disk at 95%"}}]}'
```

How it works:

- Each alert (fingerprint) opens **its own incident**; the same alert firing again creates no new incident or notification. When `resolved` arrives the incident closes and a recovery notification is sent. A resolved alert that fires again opens a new incident.
- The incident title is the `summary` annotation, otherwise `alertname`; the message is `description`. Severity comes from the `severity` label (default `critical`). The **Alert details** card on the incident shows labels, annotations and the source, dashboard and silence links; Bekci never requests those URLs.
- If an open alert has a severity in **Severities counted as down** (default `critical, error, page`) the monitor is down; if only other severities are open the monitor stays up and the message shows the number of open alerts. The detail page lists **Open alerts**.
- **Auto resolve (min)**: 0 is off; with a value of 30-10080, an incident that gets no new `firing` for that long closes with a "source stopped reporting" entry. Keep it larger than Alertmanager's `repeat_interval`, otherwise ongoing alerts close and reopen.
- If **Allowed IPs / networks** is set (up to 20 addresses or CIDRs), requests from other addresses get 404.
- **Server label** (default `instance`, empty = off): if the host part of the label value (`web1:9100`, `https://web1.example.com/metrics` -> `web1`, `web1.example.com`) exactly matches a server agent's name or reported hostname, the incident also appears on that server's **Incidents** tab. It stays the monitor's incident: only users who can see the monitor see it, and deleting the server does not delete it.
- **Routing rules** (up to 20) are tried in order and the first rule whose labels match applies: **Ignore the alert** (no incident), **Override severity**, or **Notification channels** (only these instead of the monitor's channels). A value starting with `~` is a regular expression that must match the whole value (e.g. `~db-.*`).
- Notification rules (delay, quiet hours, escalation), acknowledgement, snooze, maintenance and monitor dependency apply as for other incidents. No reminders are sent; Alertmanager's `repeat_interval` already repeats.
- Limits: request body up to 1 MiB, up to 500 alerts per request, 120 requests per minute per IP and 600 per minute per monitor. A monitor keeps at most 1000 open alerts at once; the excess is collected in a single "quota reached" incident, nothing is dropped silently. A paused monitor accepts requests but opens no incidents.
- Responses: 200 with opened/resolved/updated counts on success; 400 for malformed payloads (Alertmanager does not retry), 503 for database problems (it retries), 404 for a wrong token. The legacy Grafana alert format (`evalMatches`) is not supported; use unified alerting (Grafana 9 and later).

**Other sources (field mapping)**. For sources that do not send the Alertmanager/Grafana format, such as Zabbix, Sentry, Datadog or your own script, fill in the **Mapping** fields in the advanced settings of the form; if any of them is set, the body is read with these paths. Paths are dot-separated and numbers are array indexes (`data.alerts`, `items.0.title`). If **Alert list path** is empty the root is used: each item of an array is a separate alert, an object is a single alert. If the **Status field** equals one of the **Resolved values** (default `resolved, ok, recovered, resolve, closed, up, normal, 0`) the alert resolves, otherwise it fires; without a status field every request counts as firing and **Auto resolve** closes it. The **ID field** pairs the opening and closing of the same alert (derived from the title when empty). Scalar fields of the alert (such as `host`, `event.id`) become labels that routing rules and the server label can use. Zabbix example: status `event.value`, resolved value `0`, title `trigger.name`, ID `event.id`, severity `event.severity`.

This type is not editable in the mobile app; its incidents still show there and can be acknowledged.

### Yearly calendar {#yearly-calendar}

The **Yearly calendar** card on the monitor detail page shows the last 365 days as a heat map split into weeks: each square is a day and its colour is that day's uptime (exactly 100%, 99.9% and above, between 99% and 99.9%, below 99%, no data). Hovering a square shows the date, the uptime and the number of failed checks; the header shows the yearly uptime and the number of days with downtime. Days follow the server's time zone. The data comes from `GET /api/monitors/{id}/series?range=365d`.

### Monitor dependency {#dependency}

To avoid a separate notification for every site behind a router or uplink that goes down, pick a **Parent monitor** in the **Dependency** card of the monitor form (e.g. the router's ping monitor for the sites behind it). While the parent is down, the child's incident is still opened and listed, but its notification is not sent; the reason is written to the incident history. While the parent is in an unconfirmed failure (pending), the child's notification is held. If the parent recovers but the child is still down, the child's notification is sent at that moment; a recovery is not sent for an incident whose problem notification never went out. A monitor cannot depend on itself or form a loop.

## 3. Add a notification channel {#notifications}

Add at least one channel so you hear about it when a monitor goes down. There are 47 channels, including WhatsApp, Telegram, email, Slack, Discord, Microsoft Teams, Webex, Zulip, DingTalk, WeCom, Feishu/Lark, Threema, AWS SNS, ntfy, PagerDuty, Opsgenie, Splunk On-Call, SIGNL4, incident.io, Squadcast, Rootly, Nextcloud Talk, PagerTree, Prometheus Alertmanager and webhooks. The Alertmanager channel posts to `/api/v2/alerts` with the labels `alertname`, `alertkey`, `severity` and your extra labels, and resolves the alert (`endsAt`) on recovery; an open alert is refreshed by reminders and expires on its own after 24 hours if no recovery arrives. The incident.io channel posts to an HTTP alert source (alert source ID + Bearer token) and resolves the alert with the same `deduplication_key`; the Nextcloud Talk channel posts through a bot installed with `occ talk:bot:install` and signs each request with HMAC-SHA256 using the bot secret. The Squadcast channel posts to the service Incident Webhook URL and resolves with the same `event_id`; the Rootly channel posts to a Generic Webhook alert source with a Bearer token (map `title`, `description`, and resolve with `external_id` + `status: resolved`).

1. On the **Notifications** page, click **New channel**.
2. Pick the channel under **Type** and fill in the details it asks for (e.g. **Bot token** and **Chat ID** for Telegram).
3. Try it with **Send test notification**; the test message should arrive within a few seconds.
4. Tick **Add to new monitors by default** so new monitors get this channel automatically. To add it to your existing monitors as well, tick **Add to all existing monitors**.
5. Click **Save**.

Notifications arrive with a short title: outage, recovery (locations that are still down are listed), partial reachability outage, SSL warning, domain expiry (warning or critical); emails contain both HTML and plain text. For a saved channel, **Send sample notifications** sends one sample of every type. On a temporary failure (network, HTTP 5xx/429) delivery is retried after 5 and 20 seconds; the result is written to the incident's timeline.

**Twilio voice calls**. The Twilio channel's **Delivery mode** can be SMS, **Voice call** or **SMS + voice call**. For calls, each recipient number is dialled in turn and the incident title (with its notes, without links) is read aloud in Turkish or English according to the panel language, **Repeat count** times (1-3, default 2). Calls use the same Account SID, Auth token and sender number as SMS; the sender number needs voice capability in Twilio and call charges go to your Twilio account.

**Telegram buttons**. When **Acknowledge / Snooze 1h buttons** is on for a Telegram channel, problem notifications (outage, reminder, server alert, slow response, incoming alert) carry two inline buttons. The panel polls the bot for updates itself (getUpdates): no public address is needed, but the bot must not have a webhook and must not be polled anywhere else. Whoever presses a button first gets a code from the **Account > Telegram acknowledgement** card and sends `/start <code>` to the bot in a private chat; the code is valid for 10 minutes and works once. Only linked editors and admins can acknowledge or snooze incidents they can see; the audit log records the source as `telegram`.

**Acknowledge link in email**. When **Acknowledge link** is on for an email channel (off by default), problem notifications for an open incident get an "Acknowledge / Snooze 1h" link. The link needs no sign-in: the page it opens only shows the incident, and nothing happens until the button on that page is pressed (link pre-scanning by mail clients does not acknowledge the incident). Each link is single-use and valid for 24 hours; the audit log records `Email link: <channel name>` and the incident shows `Email (<channel name>)` as the acknowledger. Anyone who receives the email (or gets it forwarded) can use it, so turn this on only for channels whose recipients you trust. The link is built from the panel's public address; without `BASE_URL` it is not added ([environment variables](/en/docs/environment-variables/)).

**Acknowledge button in Slack**. When **Acknowledge button** is on for a Slack channel, the same link arrives as an "Acknowledge / snooze" button under the message; it opens the acknowledge page in the browser (no Slack app needed, the incoming webhook is enough). The rules are the same as for email; the audit log records `Slack link: <channel name>` and the incident shows `Slack (<channel name>)`. Anyone in the channel can use it.

The **Webhook** channel sends JSON: `event` (`down`, `up`, `reminder`, `location_down`, `location_up`, `cert`, `domain`, `server_alert`, `server_resolved`, `test`), `title`, `text`, `message`, `time`, `downtime_seconds` (on recovery), `cert_days` (on SSL warnings), `domain` and `domain_days` (on domain alerts), `monitor` (`id`, `name`, `type`, `target`, `url`), `incident` (`id`, `url`; on incident-bound notifications), `locations` (failing locations of a multi-location monitor: `name`, `message`) and `server` (server alerts only: `id`, `name`, `metric`, `value`, `threshold`, `minutes`). An example payload is shown in the channel dialog.

### Notification rules {#notification-rules}

The **Rules** section of the channel dialog decides when the channel is notified and about what. Default: all events, any time, no delay (existing channels are unchanged).

| Rule | What it does |
|---|---|
| **Events to receive** | Unchecked types (e.g. recovery, reminder, SSL) are not sent to this channel. and are selected separately, so you can build a channel that only wants outages. |
| **Quiet hours** | A start-end window in the channel's time zone (`22:00`–`07:00` style windows across midnight are fine). In **Let only critical ones through** mode, outage, server alert and check-location notifications and their recovery go out immediately; slow response, partial reachability outage and SSL warnings are deferred to the end of the window. In **Send nothing** mode everything is deferred. A deferred problem notification is sent when the window ends only if the problem is still ongoing (with a "Quiet hours ended" note); reminders are dropped. |
| **Delay** | "Notify only if it lasts N minutes": short outages (e.g. a two-minute restart) produce no notification. goes out once the time has passed if the problem persists (with a "Delayed notification" note); if it never went out, that incident's recovery and reminders are skipped too. |
| **Escalation** | "Also report every incident that has lasted N minutes": even when the channel is not attached to the monitor or server, every outage, server alert and check-location outage open for this many minutes arrives here with an "Escalation" note, followed by when it resolves. Good for the on-call manager's channel. |
| **Outage summary** | "Outage summary (sec)", 0 = off, at most 600: the first outage notification waits this many seconds; if other monitors go down meanwhile, they all arrive in one message ("5 monitors are down" with each reason). Recoveries are grouped the same way; if only one notification arrived in the window, the usual message goes out. Only monitor outage/recovery notifications are grouped (server alerts, certificates, reminders and escalations go out immediately); each incident still gets its own history entry. Delay and quiet hours rules apply first. |
| **Rate limit** | "Rate limit (messages per hour)", 0 = off, at most 1000: within a one-hour window at most this many messages go to the channel (an outage summary counts as one). The rest are not sent; the incident history shows "the channel hourly rate limit was reached" and they are not retried. When the limit is reached, one "Notification rate limit reached" warning is sent to the channel (with the time the window ends). The counter is kept in memory and resets when the panel restarts; on-call channels and sample notifications are exempt. |
| **Notification language** | Per-channel language (overrides the global setting); tests and samples use it too. |

Skipped and deferred notifications are written to the incident's **timeline** with their reason ("the channel does not receive this event type", "quiet hours", "delay rule"…). Deferred notifications wait in the database and survive a restart. **Send test notification** and **Send sample notifications** ignore the rules.

### Acknowledging and snoozing an incident {#incident-ack}

You no longer need to pause a monitor to stop reminders during an outage. **Acknowledge** on the incident page ("I know, I'm on it"; optional note) acknowledges the incident: **no reminders or escalations** are sent for it, while the recovery notification is still sent when it resolves. **Snooze** does the same for a chosen duration (30 minutes – 7 days); reminders and escalations resume automatically afterwards. Both can be withdrawn with the same buttons. Who acknowledged, when and the note appear in the incident list, on the incident page and in the timeline; they are written to the audit log too. A **first** alert still waiting in the queue because of a delay rule or quiet hours is not affected (acknowledging means "don't nag me again", not "mute the first alert").

If a channel should also receive acknowledgements (e.g. so your on-call tool knows someone is looking), select the **Incident acknowledged** event in the channel rules; this event goes only to channels that select it explicitly, never to unfiltered channels. Webhooks receive it as `event: "acked"` with an `ack: { by, note }` object.

### Merging incidents {#incident-merge}

When one failure takes down several monitors (e.g. five sites on one server), you can group the incidents under a single incident. On the **Incidents** page, click **Select** to enter selection mode, tick the incidents and click **Merge**; in the dialog choose the **Main incident**. The selected incidents are linked to it: in the list they fold under the main incident (**+N linked**), the main incident's page shows them in the **Linked incidents** card, and each linked incident's page says which incident it belongs to.

- **Acknowledge and snooze:** acknowledging or snoozing the main incident also applies to its open linked incidents, so reminders and escalation stop for all of them. If the main incident is already acknowledged when you merge, the linked incidents become acknowledged too.
- **Notifications:** merging sends nothing to your channels, and notifications already sent are not taken back. When a linked incident recovers, the usual "resolved" notification is sent.
- **Durations:** each incident keeps its own start, end and cause; outage durations and uptime percentages do not change. In the Pro SLA report, linked incidents count toward downtime but not toward the **incident count** as long as their main incident is also in the report.
- **Rules:** links are one level deep (a linked incident cannot be a main incident, and a main incident cannot be linked to another); a manually created incident can only be a main incident; at most 100 incidents per merge. Merging is available to editors and admins, and only incidents you can see can be selected.
- **Unlinking:** **Unlink** in the **Linked incidents** card removes the link; an acknowledged incident stays acknowledged. Merges and unlinks are written to the incident history and the audit log.

API: `POST /api/incidents/merge` (`{"parent_id": 12, "ids": [13, 14]}`), `POST /api/incidents/{id}/unmerge`, `GET /api/incidents/{id}/children`.

### Incident statistics {#incident-stats}

The strip at the top of the **Incidents** page summarises the incidents that match the current filter (type, search, monitor, date range): **total**, **ongoing**, **MTTA** (average time from incident start to the first acknowledgement; acknowledged incidents only) and **MTTR** (average time from start to resolution; resolved incidents only), plus the five monitors with the most incidents and their total downtime. Without a date range, incidents that started in the last 30 days are counted. Merged incidents count once, under their parent. The **N incidents ongoing** badge in the header is not limited to 30 days: it counts every ongoing incident that matches the filter (including the date range, if one is set).

API: `GET /api/incidents/stats` (same filter parameters as the list: `kind`, `open`, `monitor_id`, `server_id`, `from`, `to`, `q`).

### Internal incident notes and postmortem {#incident-notes}

The **Internal notes** card on the incident page is for your team ("what was tried, who is on it, next step"). Only editors and admins see and write notes; they never appear on status pages, in notifications or in the RSS feed. A note is at most 5000 characters; its author or an admin can delete it.

Write the root cause, impact and follow-ups in the **Postmortem** card. Simple Markdown is supported (`#`, `##`, `###` headings, `-`/`*`/`1.` list items, paragraphs; HTML and links are not rendered), up to 20000 characters. A saved text is a draft; with **Publish on status pages** checked it appears as a collapsible **Postmortem** section under the incident on the status pages that show it. Viewer accounts only see a published text. Saving an empty text deletes it. Note and postmortem changes are written to the audit log.

### My notification steps {#notification-steps}

**Settings → My account → My notification steps** sets the ways to reach you, tried in order: iOS app, browser notification, email (your account needs an address) or a notification channel. Up to 5 steps; each step's delay is 0-60 minutes and cannot be smaller than the previous step's; the same method cannot be used twice (e.g. the iOS app immediately, email 5 minutes later). The on-call schedule (Pro) uses this order: an incident reaches you through these steps, and once the incident is acknowledged the remaining steps are not sent. **Send me a test** sends a test notification to every saved step without delay and shows the result per step (channel rules do not apply; tests are rate limited per minute). Admins can view users' steps but not change them.

> [!CHECK]
> The test notification reached your channel and the channel shows up in the **Notifications** list. You can also change a monitor's channels on the monitor's edit page.

## 4. Create a status page (optional) {#status-page}

A status page is a public page that shows your customers the state of your services, planned maintenance and past incidents.

1. Under **Status pages**, click **New page**.
2. Enter a **Title** (e.g. “Acme Service Status”) and an **Address (slug)** made of lowercase letters, digits and hyphens (e.g. `acme`).
3. Under **Groups and monitors**, enter a group name (e.g. “Websites”) and pick your monitors with **Add monitor**.
4. Turn on **Published**. You can protect the page with a **Page password** if you want.
5. Click **Create page**.

> [!CHECK]
> Your page opens at `https://⟦bekci.example.com⟧/durum/⟦acme⟧` (`durum` is Turkish for “status”). Open it in a browser where you're not signed in (e.g. a private window) to check.

**Panel users only:** when the **Panel users only** switch in the page editor is on, only users signed in to the panel can see the page; a visitor who is not signed in gets a lock screen with a **Sign in with your panel account** link and returns to the page after signing in. The panel's sign-in rules (required 2FA, sign-in IP allow list, session timeout) apply here too. If you also set a page password, a visitor who knows it can open the page as well (either one is enough). In this mode the embed widget, badge, maintenance calendar (.ics) and Statuspage-compatible JSON are turned off, and RSS is served only to users who can open the page. Because the session cookie is tied to the panel's address, it does not work on a custom domain; share the page at `/durum/<slug>`.

To publish the page on a separate domain such as `status.example.com`, use the page's **Custom domain** field; the domain's DNS record must point to your server. With the Caddy install the HTTPS certificate is obtained automatically and you don't need to touch Caddy; the domain is ready once the badge below the field shows **Active** ([details](/en/docs/install/caddy/#status-domain)). If you use Coolify or another proxy, you also need to add the domain to the proxy ([if you don't use Caddy](/en/docs/install/caddy/#status-domain-other-proxy)).

**Windows:** **Uptime windows** picks which percentages each monitor row shows (24 hours, 7, 30, 90 days; several are shown side by side, none means a single window following the bar view). **Incident window** (7/14/30/90 days) sets how much history the "Recent incidents" section and the RSS feed show. For older incidents, the **Incident history** link at the bottom of the page opens the `/durum/<slug>/gecmis` archive: incidents month by month (previous/next month buttons, at most 500 per month); the page password and "panel users only" rules apply here too, and a page with the incidents section turned off has no archive. The same data is available from `GET /api/public/pages/<slug>/history?month=YYYY-MM`.

**Manual incidents and updates:** announce a problem that is not detected automatically (e.g. a slowdown at your payment provider) with **Incidents → Open incident**: status page, title, severity (minor/major/critical), affected monitors and a first description. The incident appears on the page with its title, severity and state; **Post update** adds a state (Investigating → Identified → Monitoring → Resolved) and text, each update is a separate entry on the page and in the RSS feed; the **Resolved** state closes the incident. Automatic incidents can receive updates too ("cause found, fixing"); their closure is decided by the monitor. Viewer and customer accounts can only read incidents.

**Planned maintenance block:** active maintenance windows affecting the page's monitors (or all monitors) — ongoing ones and those starting within 7 days — appear in the page's **Planned maintenance** section and in the RSS feed. Its position and visibility are set in **Layout → Sections**; the section is not drawn when there is no window.

**Announcements:** add planned-maintenance or information notes from the **Announcements** card below the page editor. When adding one, **Also add to other pages** drops a copy of the same announcement onto the selected pages or all pages at once; copies are edited separately per page afterwards.

**Custom CSS:** use the **Custom CSS** field in the page editor's **Appearance** card to change how the public page looks (colors, font size, spacing). The page's root element is `.sv`; scope your rules under it (e.g. `.sv { --accent: #0a7f5a }`). Up to 20 KB; `@import`, `url(https://…)` pointing to outside addresses and HTML are rejected (only `data:` and the page's own addresses), and the page's security policy blocks outside resources anyway. The preview in the editor applies the CSS to the page area only. Clearing the field and saving removes the custom CSS.

**Visitor analytics:** in the **Appearance** card, pick Plausible, Umami or Google Analytics 4 under **Visitor analytics** and enter the site domain, the website ID or the measurement ID starting with `G-`. If you self-host Plausible or Umami, put its root address in **Your own server** (e.g. `https://stats.example.com`, no path); empty uses the provider's cloud. The script loads only on the public page (and its custom domain); the page's security policy is opened only for that page and only to the chosen provider's addresses. The admin panel and the editor preview are not affected. Arbitrary scripts cannot be added. Informing visitors (cookie/privacy notice) is up to the page owner; Plausible and Umami do not use cookies.

**Hide from search engines:** when **Hide from search engines** is on in the page editor, the page and its data are served with the `X-Robots-Tag: noindex, nofollow` header and the page also carries a `<meta name="robots">` tag, so Google and similar engines leave it out of search results. It is off by default. This is not access control: anyone with the link can still open the page; to restrict access, use **Page password** or **Panel users only**.

### Email subscriptions {#subscriptions}

Visitors can use the **Subscribe** button on your page to get outages, resolutions, maintenance and announcements by email.

**To turn it on:** first set up an SMTP email channel and select it under **Settings → Sign-in & SSO → System email** ([details](/en/docs/sign-in-and-sso/#forgot-password)); subscriber emails are sent through it. Then turn on **Allow subscribing to updates** in the page editor. Without a system email a warning appears under the switch and the page shows no button. The button only appears on a published page; on a password-protected page the visitor has to enter the password first.

**Subscribing and confirmation:** the visitor enters an email address; if the page has several groups they can also pick only the groups they care about (none selected means the whole page). A confirmation link is sent to the address; it is valid for 24 hours and works once. Nothing is sent before confirmation; sign-ups not confirmed within 7 days are deleted automatically. At least 10 minutes pass between two confirmation emails to the same address. To prevent abuse, one IP address can send at most 5 subscribe requests per 15 minutes.

**What is sent:** outages and recoveries of the page's monitors, manually opened incidents (opened and resolved), planned maintenance affecting the page, and announcements. Updates within a 60-second window are merged into one email (a short outage and its recovery land in the same email); a subscriber gets at most 6 emails per hour. Emails are written in the language the subscriber signed up in (Turkish or English).

**Maintenance reminder:** the **Maintenance reminder** choice in the page editor (no reminder, or 1-168 hours before; 24 hours on new and existing pages) sends subscribers a reminder that long before a planned maintenance starts; a message also goes out when it starts and when it ends. Recurring maintenance gets one for each occurrence. Maintenance created after the reminder time gets no reminder (only started/ended); a message more than 15 minutes late is skipped, and the same message is never sent twice, even if the panel restarts. Webhook and Slack subscribers receive the same messages.

**Group selection:** a subscriber who picked groups only gets outages and recoveries of monitors in those groups. Maintenance, announcements and manual incidents go to every subscriber. If a selected group is later renamed or removed, the subscriber starts receiving notices for the whole page.

**Preferences and unsubscribing:** every notice email has an **Unsubscribe** link at the bottom that ends the subscription immediately. If the page has groups to choose from, there is also a **Change which groups you get updates for** link; it opens the page's subscription panel where the subscriber changes the group selection. Emails carry the `List-Unsubscribe` and `List-Unsubscribe-Post` headers (one-click unsubscribe, RFC 8058), so the built-in "unsubscribe" button in Gmail and Outlook works directly. Links stay valid for 60 days after the email is sent; deleting a subscriber invalidates all of their old links.

**Importing from CSV:** use **Import CSV** in the **Subscribers** card to move addresses from another service or list (editor and admin; the page must be published, subscriptions on and a system email selected). One address per line; a column headed `email` is used if present, otherwise the first column; `,` and `;` separators are accepted. At most 1000 addresses per import; existing addresses are skipped, current subscribers are not touched, invalid addresses are listed in the result. By default every new address is added as a pending subscriber and receives the page's confirmation email (emails go out 300 ms apart); anyone who does not confirm gets nothing and is deleted after 7 days. Only an admin can tick **These addresses already gave explicit consent**: the addresses are then added as confirmed without any email. Ticking it is your statement that you hold their consent; the mode and counts are written to the audit log.

**Managing subscribers:** the **Subscribers** card in the page editor lists confirmed and pending addresses, the sign-up/confirmation date and the groups each subscriber picked. You can delete a subscriber there or export the list with **Download CSV** (editors and admins). Deleting the page also deletes its subscribers. For what goes into a backup, see [Updates and backups](/en/docs/updates-backups/).

> [!NOTE]
> Subscriber addresses are personal data. Informing visitors (privacy notice) is up to the page owner; Bekci completes a subscription through a confirmation email (double opt-in); the only exception is an admin importing a list with recorded consent as confirmed via CSV.

### Tag-based rules {#tag-rules}

With hundreds of monitors you want everything tagged "customer = X" to notify the same channel, appear on the same status page and show up in that customer's account. **Tag** the monitors (Settings → Tags; tag plus optional value in the monitor form) and use the tag as a rule. It works in three places:

| Where | How | Effect |
|---|---|---|
| **Notification channel** | **Attach by tag** in the channel dialog: tag and optional value (empty = any value of the tag) | Every monitor carrying the tag (including ones tagged later) uses the channel automatically. The monitor form shows the channel as "attached by tag" and locked. |
| **Status page group** | **Bind to tag** under the group title | The group fills with the monitors carrying the tag, sorted by name (monitors you added explicitly come first, with their custom names). A monitor listed explicitly in another group of the page is not added a second time. |
| **Customer (restricted viewer)** | **Visible monitors by tag** in the user form | The user sees the monitors you picked plus every monitor carrying the tag; a newly tagged monitor appears in the account immediately. |

**Precedence:** tag rules are always applied as a **union**. Explicit selections (channels in the monitor form, monitors picked for a user, monitors added to a group) are never removed or narrowed by a tag; a tag only adds. Deleting a tag deletes the rules bound to it while explicit selections stay. Rules are stored in the backup file by tag name and re-bound on restore.

## 5. Language settings {#language}

Bekci's interface is available in English and Turkish. There are three separate language settings:

| What | Where | Affects |
|---|---|---|
| Interface language | **Settings → My account → Language → Interface language** (the sign-in screen has a language switch too) | Only your own account; applies on every device you sign in on |
| Status page language | **Page language** in the status page editor | Visitors of that page (status texts, dates, durations) |
| Notification language | **Settings → General → Notification language** | All notification messages sent to every channel |

**Multilingual status page:** fill in the title, description and footer on the **Turkish texts** card in the editor (**English texts** if the page language is Turkish), and visitors whose browser uses that language see the page in it, with those texts; **Türkçe / English** links appear in the footer (`?lang=tr` also selects it). On the same card, under **Group names**, you can also give each group its name in that language. Fields you leave empty use the page's own text. In the announcement form, the **Turkish text** section takes the announcement's title and message in that language. These settings are carried in backups. Monitor names, scheduled maintenance and incident updates are not translated.

**Theme:** by default the panel follows your device's light/dark setting. **Settings → My account → Theme** pins the light or dark theme, and the sun/moon button in the sidebar (in the **More** menu on a phone) switches it instantly; the preference is stored with your account. Public status pages follow the visitor's device setting and are not affected by the panel theme.

## 6. Add it to your phone {#phone}

You can add Bekci to your phone like an app; there's nothing to download from a store:

- **iPhone and iPad:** open the panel in **Safari** → **Share** button → **Add to Home Screen**.
- **Android:** open the panel in **Chrome** → menu at the top right → **Install app** (in some versions **Add to Home screen**).

Opened from the home screen icon, it runs full screen and updates live. On Android the **Install app** option only appears when the panel is opened over HTTPS; it doesn't appear for an address such as `http://SERVER-IP:8080`.

### Browser notifications (Web Push) {#web-push}

You can receive outage notifications on your phone or computer without installing a third-party app:

1. Create a channel with **Notifications → New channel → Browser notification (Web Push)** and attach it to monitors. With an empty **Users** field it goes to everyone who registered a device; comma-separated usernames restrict it to those users. [Notification rules](#notification-rules) (event filter, quiet hours, delay, escalation) apply here like for any other channel.
2. Each user goes to **Settings → My account → Browser notifications → Turn on for this device** and accepts the browser's permission prompt; **Send test** checks it. Several devices can be registered (up to 10) and removed from the list.

Notifications arrive even when the app is closed; a tap opens the related incident page. Customer (restricted) accounts only receive notifications for monitors they can see. The server generates the VAPID key pair on first use and stores it in the database (`settings` table, `vapid` row); if the key changes, old subscriptions stop working, the panel says so on the device and notifications are turned on again there; devices that the push service reports as gone (404/410) drop off the list automatically. The content is encrypted for the push service (RFC 8291); Google/Apple/Mozilla servers cannot read it.

Limitations: the panel must be opened over **HTTPS**. On **iPhone and iPad** (iOS 16.4+) notifications work only in the app added to the home screen, not in a Safari tab — **Add to Home Screen** first, then open the app and turn notifications on. Android Chrome, desktop Chrome/Edge/Firefox and macOS Safari 16+ are supported directly. Notifications may be delayed when the browser is in do-not-disturb mode or battery saving cuts the background connection.

## TV / wall display {#tv}

For an office or NOC screen, the **TV screen** button in the **Monitors** page header (address `#/tv`) opens a live, sidebar-free board. The top shows the overall status sentence, counters and a clock; below it, monitors with problems get large cards (newest outage first) and the rest sit in a compact grid.

- **Single tag:** `#/tv?tag=<tag id>` narrows the board to one tag (for example one customer's or one team's monitors).
- **Automatic paging:** If the board does not fit the screen, it moves down one screen every 12 seconds and returns to the top at the end. Touching, scrolling or pressing a key pauses this for 60 seconds; `?scroll=0` turns it off (combine as `#/tv?tag=3&scroll=0`).
- **Screen stays on:** Where the browser supports it (Wake Lock) the screen is kept awake; the button in the top right switches to full screen.

Logging the board in with a separate view-only (viewer role) user is recommended.

## Live topology {#topology}

**Live topology** is a Pro feature (license; the old **#/topology** link opens the Pro page, and without a license the page shows as locked). In the free edition the connection matrix and diagram between check locations stay under **Settings > Check locations**.

The **Live topology** page shows monitors, check locations, servers and notification channels on one screen. It updates over a live stream and falls back to short polling if the stream drops.

- **Problem board:** the items in trouble right now are listed at the top.
- **Relations:** click a server, location, channel or monitor. Only what relates to it stays, the connections are drawn and a detail strip opens.
- **Search and filter:** the search box covers all four columns; **Problems only** hides the rest.
- **Grouping:** group by role, location, customer, region, provider, tag or type. Items without a value are collected under **Not specified**.
- **Channel delivery:** channel rows show the last send, the last error and the hourly send count.

You fill in role, region, provider and code in the check location and server settings. Accounts with the Viewer role do not see tags or notification channels. Customer accounts only see the records assigned to them.

### The server a monitor runs on {#runs-on-server}

The **Runs on server** field in the monitor form is optional. It links the monitor to a server in the topology and does not affect checks. When the target matches a registered server's IP address, hostname, name or DNS record, the form shows a suggestion. No link is created until you accept it and save.

## What next? {#next}

- **Watch your servers:** [install the server agent](/en/docs/server-agent/) for CPU, RAM, disk and network metrics.
- **Check from other locations:** add a [check location](/en/docs/server-agent/#check-location) to check your monitors from another city or network too.
- **Add your team:** create accounts with the **Admin**, **Editor** or **Viewer** role under **Settings → Users**; for your customers you can create accounts that only see the monitors assigned to them.
- **Silence notifications during planned maintenance:** the **Maintenance** section.
- **Move from another service:** import your backup or account from another monitoring tool under **Settings → Backup / Restore**.
- **Add many monitors at once:** under **Settings → Backup / Restore → Bulk monitors (CSV)** you can download monitors as CSV to edit in a spreadsheet, or add many from a CSV. Columns are `name, type, target, interval, timeout, tags, active, description`; tags are `name` or `name=value`, separated by `;`. CSV adds the `http`, `tcp` (target `host:port`), `ping`, `dns`, `tlscert` and `push` types; a monitor with the same name and target is skipped and invalid rows are shown in the preview. Notification channels and advanced settings aren't in the CSV (use a JSON backup for a full move).
- **Set up backups:** [Updates, backups and rollback](/en/docs/updates-backups/).
- **Connect Prometheus/Grafana:** the `GET /metrics` endpoint exposes monitor status, response time and uptime as well as the server agents' CPU, RAM, disk and network metrics ([metric list](/en/docs/integrations/#prometheus)). Create a key under **Settings → API keys** and call it with the `Authorization: Bearer upk_…` header or Basic auth (user `metrics`, password the key); viewer permission is enough.
