---
id: integrations
title: "Integrations: webhook, Prometheus, RSS and CSV"
nav: Integrations
description: The JSON body of webhook notifications and how to verify their HMAC signature, the Prometheus /metrics endpoint, the status page RSS feed and the CSV export of incidents.
section: Usage
order: 13
slug: integrations
---

Four ways to connect Bekci to your own systems: the generic **webhook** channel (signed), **Prometheus** metrics, the status pages' **RSS** feed and the **CSV** export of incidents.

## Webhook notifications {#webhook}

Choose **Notifications → New channel → Webhook**. On every event a JSON body is sent to your URL with `POST` (or `PUT`). The optional **Headers** field (such as `Authorization: Bearer …`) is added to every request.

```json title="Request body (example)"
{
  "event": "down",
  "title": "Website is down",
  "text": "Website is down\nTarget: https://example.com\n…",
  "message": "HTTP 503 Service Unavailable",
  "time": "2026-09-27T10:15:00+03:00",
  "downtime_seconds": 0,
  "monitor": { "id": 1, "name": "Website", "type": "http", "target": "https://example.com", "url": "https://bekci.example.com/#/monitors/1" },
  "incident": { "id": 42, "url": "https://bekci.example.com/#/incidents/42" }
}
```

`event` values: `down`, `up`, `reminder`, `cert`, `slow`, `slow_resolved`, `location_down`, `location_up`, `server_alert`, `server_resolved`, `server_reboot`, `probe_offline`, `probe_online`, `acked` (only to channels that select this event; carries an `ack: { by, note }` object), `test`. Server alerts add a `server` object (`metric`, `value`, `threshold`, `minutes`); slow-response events add a `slow` object (`avg_ms`, `threshold_ms`, `checks`); multi-location monitors add a `locations` array. If the monitor has a description or runbook URL, the `monitor` object also carries `note` and `runbook`; text channels such as email, Slack, Teams and Telegram add "Description" and "Runbook" lines to the outage notification body. When [notification rules](/en/docs/first-steps/#notification-rules) apply, `escalated: true` (sent to an escalation channel for an incident open for N minutes), `delayed: true` (sent after the delay rule or quiet hours) and `elapsed_seconds` (time elapsed so far) are added.

### HMAC signature {#webhook-signature}

So that your receiver can verify a request really came from Bekci, put a long random value (e.g. `openssl rand -hex 32`) into the channel's **Signing secret (HMAC)** field. From then on every request carries this header:

```plaintext
X-Bekci-Signature: t=1759000000,v1=5f3b1c…e2a9
```

- `t`: when the request was sent (Unix seconds).
- `v1`: hex-encoded `HMAC-SHA256(secret, t + "." + raw body)`.

To verify, split the header, compute the same HMAC over the **raw body** (do not re-serialize the JSON) and compare in constant time. Reject old requests (e.g. `t` older than 5 minutes) to prevent replay attacks.

```javascript title="Node.js (Express) verification"
import crypto from 'node:crypto';
import express from 'express';

const SECRET = process.env.BEKCI_SECRET;
const app = express();

app.post('/bekci', express.raw({ type: 'application/json' }), (req, res) => {
  const sig = Object.fromEntries((req.get('X-Bekci-Signature') ?? '').split(',').map((p) => p.split('=')));
  const t = Number(sig.t);
  if (!t || Math.abs(Date.now() / 1000 - t) > 300) return res.status(400).end('stale request');
  const want = crypto.createHmac('sha256', SECRET).update(`${t}.`).update(req.body).digest('hex');
  if (!sig.v1 || !crypto.timingSafeEqual(Buffer.from(want), Buffer.from(sig.v1))) return res.status(401).end('bad signature');
  const ev = JSON.parse(req.body);
  console.log(ev.event, ev.monitor?.name);
  res.end('ok');
});
app.listen(3000);
```

```python title="Python (Flask) verification"
import hmac, hashlib, time, os
from flask import Flask, request, abort

SECRET = os.environ["BEKCI_SECRET"].encode()
app = Flask(__name__)

@app.post("/bekci")
def bekci():
    parts = dict(p.split("=", 1) for p in request.headers.get("X-Bekci-Signature", "").split(",") if "=" in p)
    t = int(parts.get("t", 0))
    if not t or abs(time.time() - t) > 300:
        abort(400)
    want = hmac.new(SECRET, f"{t}.".encode() + request.get_data(), hashlib.sha256).hexdigest()
    if not hmac.compare_digest(want, parts.get("v1", "")):
        abort(401)
    ev = request.get_json()
    print(ev["event"], ev["monitor"]["name"])
    return "ok"
```

> [!TIP]
> The signing secret is stored like the other secret fields: after saving it is shown masked and only re-entered to change it. The channel's **Send sample notifications** button sends signed requests too; use it to test your receiver.

### Custom body template {#webhook-template}

If the receiver expects a specific JSON (or plain text, form, XML) body, fill in the channel's **Body template** field; when empty, the standard body above is sent. The template only contains named placeholders, no code runs:

`{{event}}`, `{{status}}` (`down` / `up`), `{{title}}`, `{{text}}`, `{{message}}`, `{{monitor}}`, `{{monitor_id}}`, `{{type}}`, `{{target}}`, `{{url}}` (incident or monitor page), `{{time}}` (RFC 3339), `{{unix}}`, `{{incident_id}}`, `{{incident_url}}`, `{{downtime_seconds}}`, `{{note}}` (monitor description), `{{runbook}}` (the monitor's runbook URL).

```json
{"text": "{{title}}", "status": "{{status}}", "link": "{{url}}"}
```

Values are escaped according to the **Content type**: inside a JSON string for `application/json` (put the placeholder in quotes), URL encoding for forms, element escaping for XML; `{{raw:name}}` inserts the value unescaped (e.g. a number field `"id": {{raw:incident_id}}`). JSON templates are filled with a sample event and checked on save; unknown placeholders are rejected. The template can be at most 8 KB; the signature is computed over this body.

## Alertmanager and Grafana alerts {#incoming-alert}

You can send Prometheus Alertmanager or Grafana alerts to Bekci by webhook: each alert opens its own incident that closes when `resolved` arrives, and Bekci's notification channels, acknowledgement, snooze and on-call flow apply to those incidents too. For setup (token, `alertmanager.yml` receiver, Grafana contact point) and routing rules see [Incoming alert monitor](/en/docs/first-steps/#incoming-alert). Endpoint: `POST https://⟦bekci.example.com⟧/api/incoming` (`Authorization: Bearer ⟦TOKEN⟧`).

## Exporting incidents as CSV {#csv}

The **Download CSV** button on the **Incidents** page downloads the incidents of the selected filter (up to 10,000 rows, newest first). The same file is available from the API; a session cookie or an API key is enough, and a user only receives the incidents they are allowed to see:

```bash
curl -H "Authorization: Bearer upk_…" "https://⟦bekci.example.com⟧/api/incidents?format=csv&kind=monitor" -o incidents.csv
```

The `kind` filter: `monitor` (outages), `partial` (partial reachability outages), `server` (server and check-location incidents); empty means all. Columns:

| Column | Meaning |
|---|---|
| `id` | Incident id (`/#/incidents/<id>`) |
| `kind` | `monitor`, `degraded` (slow response), `partial`, `server_offline`, `server_alert`, `probe_offline` |
| `source` | Name of the monitor or of the server / check location |
| `started_at`, `resolved_at` | RFC 3339 in local time; empty `resolved_at` while ongoing |
| `duration_seconds` | Duration in seconds; for an ongoing incident, so far |
| `cause` | Cause (in the request language) |

The file is UTF-8 and starts with a BOM so that Excel opens Turkish characters correctly.

### Recent checks and the audit log {#json-lists}

Two more lists are available with the same authentication:

- `GET /api/monitors/<id>/beats?limit=50` returns the monitor's most recent checks, newest first (`limit` at most 200). Each row has `time` (unix), `status` (0 down, 1 up, 2 retrying, 3 maintenance), `ping_ms` (−1: no measurement), `message` (in the request language) and, for multi-location monitors, `location`.
- `GET /api/audit` (admins only) returns the audit log; filters: `user` (username), `action` (a full code such as `monitor.delete` or an area prefix such as `monitor.`), `from`/`to` (unix), `q` (search in target, details, user and IP), `before` (paging: entries older than this id) and `limit` (at most 500). `GET /api/audit/facets` lists the usernames and action codes present in the log for filter boxes.

## OpenAPI document {#openapi}

The whole API (monitors, notification channels, incidents, status pages, server/check-location read endpoints, Web Push, backup, authentication) is documented in OpenAPI 3.1: `GET https://⟦bekci.example.com⟧/api/openapi.json` (no authentication needed). The source lives in the repository as [`internal/apidocs/openapi.yaml`](https://github.com/kadirsungurlu/bekci/blob/main/internal/apidocs/openapi.yaml) and is compared against the registered routes in every build (an undocumented route fails the test).

Load the document into a viewer such as [Swagger Editor](https://editor.swagger.io/) or [Redocly](https://redocly.github.io/redoc/) by URL, or generate a client:

```bash title="Client generation (openapi-generator example)"
curl -fsS https://⟦bekci.example.com⟧/api/openapi.json -o bekci-openapi.json
npx @openapitools/openapi-generator-cli generate -i bekci-openapi.json -g python -o ./bekci-client
```

Authentication is by API key (`Authorization: Bearer upk_…`); write requests made with a browser session need the `X-Uptime: 1` header. The only group left out of the document is the check-location / server-agent protocol (`/api/probe/*`): an internal contract between agent and server that may change between versions.

## Read-only API key {#read-only}

In **Settings → API keys → New key**, a key with **Access: Read-only** can only read; this is the recommended kind for external scripts and management tools. Its role is always viewer, and if its owner is a restricted user it sees only the records assigned to that user. The key's name, last use and revocation are in the same list; creating and revoking are written to the audit log.

Open endpoints (`GET` only):

| Endpoint | Data |
|---|---|
| `/api/servers`, `/api/servers/{id}` | Servers, latest metrics, disk forecast, firing alerts |
| `/api/servers/{id}/stats`, `/timeline`, `/events`, `/inventory`, `/incidents` | Chart data, event timeline, alerts, inventory, incidents |
| `/api/server-events` | Events of all servers (`since`, `before`, `kind`, `level`, `limit`) |
| `/api/certs` | All certificates, soonest expiry first (`days`, `ignored=1`) |
| `/api/monitors`, `/api/monitors/{id}` | Monitor states |
| `/api/incidents`, `/api/incidents/{id}`, `/api/summary` | Incidents (`open=1` for open ones), summary |

Every other endpoint, including ones added later, returns `403` with the code `read_only_key`. `/metrics` and badges are closed too: use a full-access key with the viewer role for Prometheus. Because this is the viewer view, monitor settings, notification bindings, IP addresses and mesh incidents are not in the responses.

## Prometheus metrics {#prometheus}

`GET /metrics` serves data in the Prometheus text format (0.0.4). Create a key under **Settings → API keys** and call the endpoint with the `Authorization: Bearer upk_…` header or Basic auth (user `metrics`, password the key). Viewer permission is enough; a restricted user's key only sees the monitors and servers assigned to them.

```yaml title="prometheus.yml (excerpt)"
scrape_configs:
  - job_name: bekci
    scheme: https
    static_configs: [{ targets: ['⟦bekci.example.com⟧'] }]
    basic_auth: { username: metrics, password: upk_… }
```

| Metric | Labels | Meaning |
|---|---|---|
| `uptime_monitor_status` | `monitor_id`, `monitor_name`, `monitor_type` | 0 down, 1 up, 2 pending |
| `uptime_monitor_active` | monitor | 1 active, 0 paused |
| `uptime_monitor_response_time_ms` | monitor | Response time of the last check |
| `uptime_monitor_slow` | monitor | 1 = response-time threshold exceeded (only for monitors with a threshold) |
| `uptime_monitor_cert_days_remaining` | monitor | Days until the SSL certificate expires |
| `uptime_monitor_uptime_ratio` | monitor, `window` (24h, 7d, 30d) | Uptime ratio (0-1) |
| `uptime_server_online` | `server_id`, `server_name` | 1 the agent is sending data |
| `uptime_server_last_sample_timestamp_seconds` | server | Time of the last sample |
| `uptime_server_cpu_percent`, `uptime_server_memory_percent`, `uptime_server_memory_used_bytes`, `uptime_server_memory_total_bytes`, `uptime_server_swap_percent` | server | Last sample |
| `uptime_server_load1`, `uptime_server_load5`, `uptime_server_load15`, `uptime_server_load1_per_core` | server | Load averages |
| `uptime_server_net_rx_bytes_per_second`, `uptime_server_net_tx_bytes_per_second` | server | Network traffic |
| `uptime_server_disk_read_bytes_per_second`, `uptime_server_disk_write_bytes_per_second` | server | Disk I/O |
| `uptime_server_disk_percent` | server, `mount` | Partition usage |
| `uptime_server_temperature_celsius` | server | Hottest sensor |
| `uptime_server_uptime_seconds`, `uptime_server_containers` | server | Uptime, container count |
| `uptime_probe_online` | `probe_id`, `probe_name` | 1 check location online (unrestricted users only) |
| `uptime_incidents_open` | `kind` | Ongoing incidents (monitor, degraded, partial, server_offline, server_alert, probe_offline) |

Server values are the agent's last sample (sent once a minute); container and temperature-sensor lists are not exposed as labels, so cardinality stays bounded by the number of servers.

## Status page RSS feed {#rss}

Every published status page has an RSS 2.0 feed; the **RSS** link in the page footer and the `alternate` link in the page's `<head>` point readers to it:

```plaintext
https://⟦bekci.example.com⟧/durum/⟦slug⟧/feed.xml
https://⟦bekci.example.com⟧/api/public/pages/⟦slug⟧/feed.xml
```

The feed contains the incidents within the page's incident window (last 14 days by default; 7/14/30/90 in the editor) (if **Show incidents** is on for the page; start, resolution and duration — never the cause) and published announcements (expired ones included, future-dated ones excluded) in the page's language; when an ongoing incident is resolved, a separate entry is added. Manually opened incidents (with title and severity), every incident update (category "Incident update") and, if the page's **Planned maintenance** section is visible, ongoing/upcoming maintenance windows (category "Planned maintenance") are in the feed as well. Slack, Teams or any RSS reader can subscribe to the address.

> [!NOTE]
> The feed of a password-protected page is only served to a browser that has entered the password; there is no token for RSS readers. That is why the RSS link is not shown on protected pages.

## Statuspage-compatible JSON {#statuspage}

Every published status page without a password can also be read in Atlassian Statuspage's public API format. Status aggregators, chat integrations and browser extensions that read Statuspage can follow a Bekci page without extra setup:

```plaintext
https://⟦bekci.example.com⟧/durum/⟦slug⟧/api/v2/summary.json
https://⟦bekci.example.com⟧/durum/⟦slug⟧/api/v2/status.json
```

`summary.json` returns the page, the overall status (`none`, `minor`, `major`, `maintenance`), components, unresolved incidents and ongoing/upcoming maintenance; `status.json` is only the page and the overall status. Each monitor on the page is a component (with its display name); a titled group is a group component carrying the worst status of its members. Monitor status maps to `operational` (`degraded_performance` when slow), pending to `degraded_performance`, down to `major_outage`, in maintenance or paused to `under_maintenance`. A manual incident's severity becomes `impact`; monitor incidents count as `major`. IDs are derived from the position on the page; monitor targets and error details are never included. Responses are cached for 60 seconds and CORS is open.

## Status page webhook and Slack notifications {#page-webhook}

In the status page editor, the **Webhook and Slack notifications** section adds addresses to the page (editor or admin). Outages and resolutions of the monitors shown on the page, manually opened incidents, maintenance and announcements are sent to these addresses at the same time as the email subscriber digest (60 second batching window, at most 6 requests per address per hour); email subscriptions do not need to be on, the page only has to be published.

- **Slack**: an incoming webhook URL created in Slack (`https://hooks.slack.com/...`). The message is the page name link plus one line per event.
- **Webhook**: JSON body `{"page": {"slug", "title", "url"}, "events": [{"kind", "name", "text", "at"}]}`; `kind` is one of `down`, `up`, `incident`, `resolved`, `maintenance`, `announcement`. The target address and error details are never sent; the monitor's name on the page is used.

Webhook requests are signed with `X-Bekci-Signature: t=⟦unix time⟧,v1=⟦hex⟧`: `v1` = HMAC-SHA256(signing secret, `t + "." + body`). The signing secret (`whsec_...`) is shown only once, when the address is added. Redirects are not followed; editors cannot add internal network addresses (admins can). The time and error of the last delivery are shown in the list.

## GitHub Issues and Jira {#issue-tracking}

The **GitHub Issues** and **Jira** channels under **Notifications → New channel** open an outage as an issue in your issue tracker. Attach the channel to monitors like any other channel; notification rules (event filter, quiet hours, delay) apply here too.

- **When an outage starts** an issue is opened: the title is the notification title, the body is the notification text plus the incident link; the issue gets the `bekci` label (plus your extra labels, at most 10).
- **Reminders** are added to the same issue as comments; no second issue is opened for the same problem.
- **On recovery** a comment is added and the issue is closed.
- The panel stores no issue numbers: the open issue is found by a marker derived from the incident (a hidden `<!-- bekci-… -->` comment in the GitHub body, a `bekci-…` label in Jira). If you close the issue by hand, the next reminder opens a new one. Do not remove the marker or the `bekci` label.
- **Test notifications** do not open an issue; they only check access to the repository or project.

**GitHub:** **Repository** is `owner/repo`. For the **Token**, create a fine-grained personal access token in GitHub limited to this repository with **Issues: Read and write** (a classic token needs the `repo` scope, not recommended). For GitHub Enterprise Server set **API URL** to `https://ghe.example.com/api/v3`; empty means github.com.

**Jira:** **Jira URL** is `https://company.atlassian.net` on Cloud, your own address on Data Center. **Project key** is upper case letters and digits (e.g. `OPS`); **Issue type** must be a name defined in the project (empty means `Task`; e.g. `Bug`, `Incident`). Extra labels cannot contain spaces.

| | Jira Cloud | Jira Data Center / Server |
|---|---|---|
| Credentials | **Email** + API token (id.atlassian.com → Security → API tokens), Basic | **Email** empty + personal access token (PAT), Bearer |
| Permissions needed | Create issues, add comments, transition issues in the project | Same |

On recovery the first workflow transition into the "Done" category is applied; if the workflow has no such transition, or it requires extra fields, the issue stays open with the comment. Tokens are stored masked in the panel and never shown again in the form.
