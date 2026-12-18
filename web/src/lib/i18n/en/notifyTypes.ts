import type { Shape } from '../types';
import type tr from '../tr/notifyTypes';

export default {
  /** Örnek adreslerdeki alan adı (placeholder, webhook örneği). */
  exampleDomain: 'example.com',
  groups: {
    messaging: 'Messaging',
    emailSms: 'Email & SMS',
    mobile: 'Push notifications',
    incident: 'Incident management',
    general: 'General',
  },
  form: {
    optional: '(optional)',
    keptHelp: 'The saved value is kept; type a new one to change it.',
    keptKey: 'Saved key is kept',
    keptValue: 'Saved value is kept (hidden)',
    replace: 'Replace',
    keepKey: 'Cancel, keep the saved key',
    keepValue: 'Cancel, keep the saved value',
  },
  errors: {
    required: '{field} is required.',
    url: '{field} must be a valid http(s) URL.',
    invalid: '{field} is invalid.',
    integer: '{field} must be a whole number.',
    number: '{field} must be a number.',
    range: '{field} must be between {min} and {max}.',
    pem: '{field} must be in PEM format (starts with -----BEGIN …).',
  },
  whatsapp: {
    help: 'Sends WhatsApp messages via WP API.',
    fields: {
      url: { label: 'WP API URL' },
      api_key: { label: 'API key' },
      to: {
        label: 'Recipient',
        placeholder: '905xxxxxxxxx or 1203...@g.us',
        help: 'Phone number with country code (without +) or a group ID ending in @g.us.',
      },
      from_number_id: {
        label: 'Sender number ID',
        help: 'Which number to send from, if you have more than one connected.',
      },
    },
  },
  telegram: {
    help: 'Create a bot with @BotFather, add it to your group/channel and enter the chat ID.',
    fields: {
      bot_token: { label: 'Bot token' },
      chat_id: { label: 'Chat ID' },
      thread_id: {
        label: 'Thread ID',
        help: 'The topic to post to in groups that use topics.',
      },
      interactive: {
        label: 'Acknowledge / Snooze 1h buttons',
        help: 'Adds buttons to problem notifications. Whoever presses them must be an editor or admin who linked their Telegram account on the Account page. The panel polls the bot for updates itself: the bot must not have a webhook and must not be polled elsewhere.',
      },
    },
  },
  email: {
    label: 'Email (SMTP)',
    fields: {
      host: { label: 'SMTP server' },
      security: { label: 'Security', none: 'None (25)' },
      from: { label: 'From' },
      to: { label: 'To', help: 'Separate multiple addresses with commas.', placeholder: 'me@example.com, team@example.com' },
      ack_links: {
        label: 'Acknowledge link',
        help: 'Adds an "Acknowledge / snooze" link to problem notifications: acknowledges the incident or snoozes it for 1 hour without signing in. The link is single-use, valid for 24 hours and recorded in the audit log with the channel name. Anyone who receives the email can use it; a public address (BASE_URL) is required.',
      },
    },
  },
  discord: {
    help: 'In Channel settings → Integrations, create a webhook and paste its URL.',
    fields: {
      webhook_url: { label: 'Webhook URL' },
    },
  },
  slack: {
    help: 'Turn on “Incoming Webhooks” in your Slack app and paste the generated URL.',
    fields: {
      webhook_url: { label: 'Webhook URL' },
      ack_links: {
        label: 'Acknowledge button',
        help: 'Adds an "Acknowledge / snooze" button to problem notifications: it opens the acknowledge page in the browser, where the incident can be acknowledged or snoozed for 1 hour without signing in. The link is single-use, valid for 24 hours and recorded in the audit log with the channel name. Anyone in the channel can use it; a public address (BASE_URL) is required.',
      },
    },
  },
  webhook: {
    exampleName: 'Website',
    fields: {
      url: { label: 'URL' },
      method: { label: 'Method' },
      headers: { label: 'Headers', help: 'One header per line: “Name: value”. Stored as a secret.' },
      secret: { label: 'Signing secret (HMAC)', help: 'When set, every request carries an X-Bekci-Signature header: t=<unix>,v1=HMAC-SHA256(secret, t + "." + body). The receiver can verify the request came from Bekci.' },
      body_template: { label: 'Body template', help: 'If empty, the standard JSON body is sent. Placeholders: {{event}}, {{status}} (down/up), {{title}}, {{text}}, {{message}}, {{monitor}}, {{monitor_id}}, {{type}}, {{target}}, {{url}}, {{time}}, {{unix}}, {{incident_id}}, {{incident_url}}, {{downtime_seconds}}, {{note}} (monitor description), {{runbook}}. Values are escaped for the content type (in JSON, put them inside quotes); {{raw:name}} inserts the value unescaped. JSON templates are validated on save.' },
      content_type: { label: 'Content type' },
    },
  },
  ntfy: {
    fields: {
      server: { label: 'Server' },
      topic: { label: 'Topic', placeholder: 'my-uptime-topic' },
      token: { label: 'Access token', help: 'For protected topics.' },
      priority: { label: 'Priority (1-5)', help: 'Used for down notifications.' },
    },
  },
  gotify: {
    fields: {
      server: { label: 'Server' },
      app_token: { label: 'App token' },
      priority: { label: 'Priority (1-10)' },
    },
  },
  pushover: {
    fields: {
      user_key: { label: 'User key' },
      app_token: { label: 'App token' },
      device: { label: 'Device', help: 'Leave empty to send to all devices.' },
      priority: { label: 'Priority', lowest: 'Lowest (-2)', low: 'Low (-1)', high: 'High (1)' },
    },
  },
  teams: {
    help: 'Sends notifications to a Teams channel as an Adaptive Card (Workflows webhook).',
    fields: {
      webhook_url: {
        label: 'Webhook URL',
        help: 'In the Teams channel, create a “Workflows” › “Post to a channel when a webhook request is received” flow and paste the URL it gives you (the old “Incoming Webhook” connector has been retired).',
      },
    },
  },
  googlechat: {
    help: 'Sends notifications to a Google Chat space via webhook.',
    fields: {
      webhook_url: { label: 'Webhook URL', help: 'Create one under “Webhooks” in the space settings.' },
    },
  },
  mattermost: {
    help: 'Sends notifications to a Mattermost incoming webhook.',
    fields: {
      webhook_url: { label: 'Webhook URL', help: 'System Console › Integrations › Incoming Webhooks' },
      channel: { label: 'Channel', placeholder: '#alerts', help: "Leave empty to use the webhook's channel." },
      username: { label: 'Display name' },
      icon_url: { label: 'Icon URL', placeholder: 'https://example.com/icon.png' },
    },
  },
  rocketchat: {
    help: 'Sends notifications to a Rocket.Chat incoming webhook.',
    fields: {
      webhook_url: { label: 'Webhook URL', help: 'Administration › Integrations › Incoming' },
      channel: { label: 'Channel', placeholder: '#alerts' },
      alias: { label: 'Display name' },
      avatar: { label: 'Avatar URL' },
    },
  },
  matrix: {
    help: 'Sends messages to a Matrix room.',
    fields: {
      homeserver_url: { label: 'Homeserver URL' },
      access_token: {
        label: 'Access token',
        help: 'Element › Settings › Help & About › Advanced › Access Token (preferably a separate bot account).',
      },
      room_id: { label: 'Room ID', help: 'Room settings › Advanced (not the alias).' },
    },
  },
  signal: {
    help: 'Sends Signal messages via a signal-cli-rest-api server.',
    fields: {
      url: { label: 'Server URL' },
      number: { label: 'Sender number' },
      recipients: { label: 'Recipients', help: 'Separate multiple recipients with commas.' },
    },
  },
  pagerduty: {
    help: 'Triggers an incident in PagerDuty via Events API v2 and resolves it on recovery.',
    fields: {
      routing_key: { help: 'The service’s “Events API v2” integration key.' },
      severity: {
        label: 'Severity',
        help: 'SSL certificate alerts are always sent as “warning”.',
        critical: 'Critical',
        error: 'Error',
        warning: 'Warning',
        info: 'Info',
      },
    },
  },
  opsgenie: {
    help: 'Opens an alert in Opsgenie and closes it on recovery.',
    fields: {
      api_key: { label: 'API key', help: 'Teams › Integrations › API' },
      region: { label: 'Region', us: 'US (us)', eu: 'Europe (eu)' },
      priority: {
        label: 'Priority',
        p1: 'P1 — Critical',
        p2: 'P2 — High',
        p3: 'P3 — Moderate',
        p4: 'P4 — Low',
        p5: 'P5 — Informational',
      },
    },
  },
  splunkoncall: {
    help: 'Opens an incident in Splunk On-Call (VictorOps) via the REST integration and resolves it on recovery.',
    fields: {
      url: { label: 'REST endpoint URL', help: 'The URL on Integrations › REST › Generic; a trailing “$routing_key” is removed automatically.' },
      routing_key: { label: 'Routing key', help: 'A key defined under Settings › Routing Keys.' },
      level: {
        label: 'Level',
        help: 'SSL certificate and other warnings are sent as “WARNING” at most.',
        critical: 'Critical (CRITICAL)',
        warning: 'Warning (WARNING)',
        info: 'Info (INFO)',
      },
    },
  },
  alertmanager: {
    help: 'Sends alerts to Prometheus Alertmanager (POST /api/v2/alerts) and resolves them on recovery; routing, silencing and grouping happen in Alertmanager.',
    fields: {
      url: { label: 'Alertmanager URL', help: 'Base URL; a trailing /api/v2/alerts is removed automatically.' },
      username: { label: 'Username (optional)', help: 'If it is behind basic authentication.' },
      password: { label: 'Password (optional)', help: 'Basic authentication password.' },
      alertname: { label: 'Alert name', help: 'The alertname label; Bekci if empty.' },
      severity: { label: 'Severity', help: 'The severity label; critical if empty. Firing and resolved alerts carry the same label.' },
      labels: { label: 'Extra labels (optional)', help: 'name=value, comma separated (up to 20). For Alertmanager routing.' },
    },
  },
  signl4: {
    help: 'Raises a signal in SIGNL4 through the team webhook and resolves it on recovery.',
    fields: {
      team_secret: { label: 'Team secret', help: 'The team secret from the team settings, or the full webhook URL.' },
      service: { label: 'Service (optional)', help: 'Category/service name in SIGNL4 (X-S4-Service).' },
    },
  },
  incidentio: {
    help: 'Raises an alert in incident.io through an HTTP alert source and resolves it on recovery (same deduplication_key).',
    fields: {
      source_id: { label: 'Alert source config ID', help: 'The ID at the end of the HTTP alert source URL, or the full URL.' },
      token: { label: 'Token', help: 'The Bearer token shown when you create the HTTP alert source.' },
    },
  },
  squadcast: {
    help: 'Opens an incident in Squadcast through the Incident Webhook alert source and resolves it on recovery (same event_id).',
    fields: {
      webhook_url: { label: 'Webhook URL', help: 'Incident Webhook URL from the service alert sources (api.squadcast.com or api.eu.squadcast.com).' },
    },
  },
  rootly: {
    help: 'Sends the alert to a Rootly Generic Webhook alert source; map title/description and resolve with external_id + status resolved.',
    fields: {
      url: { label: 'Webhook URL (optional)', help: 'Leave empty for the default Rootly address.' },
      token: { label: 'Token', help: 'Bearer token of the Generic Webhook alert source.' },
    },
  },
  nextcloudtalk: {
    help: 'Posts a message to a Nextcloud Talk conversation through a bot (HMAC-SHA256 signed request).',
    fields: {
      server_url: { label: 'Nextcloud address', help: 'For example https://cloud.example.com; the conversation link (…/call/<token>) works as well.' },
      room: { label: 'Conversation token', help: 'The part after /call/ in the conversation link; leave empty if the link is in the address.' },
      secret: { label: 'Bot secret', help: 'The 40-128 character secret given to occ talk:bot:install; enable the bot in the conversation.' },
    },
  },
  webex: {
    help: 'Posts a Markdown message to a Webex space through a bot.',
    fields: {
      bot_token: { label: 'Bot token', help: 'The access token shown when you create a bot under developer.webex.com › My Apps.' },
      room_id: { label: 'Room ID', help: 'The bot must be a member of the space; the ID is in the GET /v1/rooms response or the space details.' },
    },
  },
  sns: {
    help: 'Publishes to an Amazon SNS topic (email, SMS, Lambda, SQS subscribers).',
    fields: {
      topic_arn: { label: 'Topic ARN', help: 'The ARN of the SNS topic.' },
      region: { label: 'Region (optional)', help: 'If empty, the region in the ARN is used.' },
      access_key: { label: 'Access key ID', help: 'An IAM user with only the sns:Publish permission is recommended.' },
      secret_key: { label: 'Secret access key', help: 'Not shown again after saving.' },
      session_token: { label: 'Session token (optional)', help: 'Only for temporary (STS) credentials.' },
    },
  },
  dingtalk: {
    help: 'Sends a Markdown message to a DingTalk group robot.',
    fields: {
      webhook_url: { label: 'Webhook URL', help: 'The URL with access_token shown after adding a custom robot under group settings › Robots.' },
      secret: { label: 'Signing secret (optional)', help: 'The key starting with SEC if the robot uses the “signature” security setting.' },
    },
  },
  wecom: {
    help: 'Sends a Markdown message to a WeCom (WeChat Work) group robot.',
    fields: {
      webhook_url: { label: 'Webhook URL', help: 'The URL with key shown after adding a group robot to the chat.' },
    },
  },
  zulip: {
    help: 'Posts to a Zulip stream with a bot account.',
    fields: {
      url: { label: 'Zulip URL', help: 'Your organization’s Zulip address.' },
      bot_email: { label: 'Bot email', help: 'Email of an “incoming webhook” or “generic” bot created under Personal settings › Bots.' },
      api_key: { label: 'API key', help: 'The bot’s API key; not shown again after saving.' },
      stream: { label: 'Stream', help: 'The bot must be allowed to post in this stream.' },
      topic: { label: 'Topic (optional)', help: 'If empty, each monitor posts to its own topic named after it.' },
    },
  },
  feishu: {
    help: 'Sends a text message to a custom bot in a Feishu or Lark group.',
    fields: {
      webhook_url: { label: 'Webhook URL', help: 'The URL shown after adding a custom bot under group settings › Bots (open.feishu.cn or open.larksuite.com).' },
      secret: { label: 'Signing secret (optional)', help: 'The key shown if “signature verification” is on in the bot’s security settings.' },
    },
  },
  threema: {
    help: 'Sends a Threema message through Threema Gateway (basic mode); each message uses Gateway credits.',
    fields: {
      gateway_id: { label: 'Gateway ID', help: 'The 8-character ID starting with * from gateway.threema.ch.' },
      secret: { label: 'Gateway secret', help: 'The API secret of the Gateway ID; not shown again after saving.' },
      recipient_type: { label: 'Recipient type', identity: 'Threema ID', phone: 'Phone number', email: 'Email address' },
      recipient: { label: 'Recipient', help: 'A Threema ID (8 characters), a phone number with country code (15551234567) or the email linked to the recipient’s Threema.' },
    },
  },
  pagertree: {
    help: 'Opens an alert in PagerTree and resolves it on recovery.',
    fields: {
      integration_url: { label: 'Integration URL', help: 'The URL shown after creating a “Webhook” integration in PagerTree.' },
      urgency: {
        label: 'Urgency',
        help: 'Warning-level events are sent as “medium” at most.',
        silent: 'Silent',
        low: 'Low',
        medium: 'Medium',
        high: 'High',
        critical: 'Critical',
      },
      keep_open: { label: 'Leave open on recovery', help: 'If on, the PagerTree alert is not resolved when the monitor recovers; close it by hand.' },
    },
  },
  homeassistant: {
    help: 'Sends notifications through a Home Assistant notify service (mobile app, etc.).',
    fields: {
      url: { label: 'Home Assistant URL' },
      token: { label: 'Long-lived access token', help: 'Profile › Security › Long-lived access tokens' },
      service: {
        label: 'Notify service',
        help: 'Without the “notify.” prefix.',
        pattern: 'Notify service may only contain lowercase letters, digits and underscores (without the notify. prefix).',
      },
    },
  },
  netgsm: {
    help: 'Sends SMS to Turkish phone numbers via Netgsm.',
    fields: {
      usercode: { label: 'User code' },
      password: { label: 'API password' },
      msgheader: { label: 'Sender ID', placeholder: 'COMPANY', help: 'A sender ID approved in Netgsm.' },
      gsm: { label: 'Phone numbers', help: 'Separate with commas. 0, 90 and +90 prefixes are fixed automatically.' },
      turkish_chars: {
        label: 'Turkish characters',
        help: 'When on, ç, ğ, ı, ö, ş, ü are kept (fewer characters may fit in each SMS).',
      },
    },
  },
  twilio: {
    help: 'Sends SMS or places a voice call via Twilio (the message is read aloud).',
    fields: {
      from: { label: 'From number', help: 'With country code, starting with +.' },
      to: { label: 'Recipient numbers', help: 'Separate with commas; each number with + and country code.' },
      mode: {
        label: 'Delivery mode',
        call: 'Voice call',
        both: 'SMS + voice call',
        help: 'Calls read the incident title in Turkish or English; call charges go to your Twilio account.',
      },
      call_loops: { label: 'Repeat count', help: 'How many times the message is read once the call is answered.' },
    },
  },
  pushbullet: {
    help: 'Sends Pushbullet notifications.',
    fields: {
      access_token: { label: 'Access token', help: 'Settings › Access Tokens' },
      channel_tag: { label: 'Channel tag', help: 'Can’t be used together with a device ID.' },
      device_iden: { label: 'Device ID', help: 'Leave empty to send to all your devices.' },
    },
  },
  bark: {
    help: 'Sends iOS notifications to the Bark app.',
    fields: {
      server: { label: 'Server URL' },
      device_key: { label: 'Device key' },
      sound: { label: 'Sound' },
      group: { label: 'Group' },
    },
  },
  line: {
    help: 'Sends messages via the LINE Messaging API (LINE Notify has been shut down).',
    fields: {
      channel_access_token: { label: 'Channel access token' },
      to: {
        label: 'Recipient ID',
        help: 'User (U…), group (C…) or room (R…) ID.',
        pattern: 'Recipient ID must be a 33-character ID starting with U, C or R.',
      },
    },
  },
  webpush: {
    label: 'Browser notification (Web Push)',
    help: 'Sends notifications straight to the browsers and installed home-screen apps of users signed into the panel. Users register their devices under Settings → My account → Browser notifications; customer accounts only receive notifications for monitors they can see.',
    fields: {
      users: { label: 'Users', help: 'Comma-separated usernames. Leave empty to notify everyone who registered a device.' },
    },
  },
  ios: {
    label: 'iOS app',
    help: 'Sends push notifications to devices that turned on notifications in the Bekci iOS app. Problem notifications offer Acknowledge and Snooze 1 hour on the lock screen. The panel needs an APNs key (APNS_KEY_FILE) or a push relay (RELAY_URL); customer accounts only receive notifications for monitors they can see.',
    fields: {
      users: { label: 'Users', help: 'Comma-separated usernames. Leave empty to notify everyone who turned on notifications in the app.' },
    },
  },
  github: {
    help: 'Opens an issue in a GitHub repository when an outage starts (with the bekci label), adds reminders as comments and comments + closes it on recovery. The test notification opens no issue, it only checks repository access.',
    fields: {
      repo: { label: 'Repository', help: 'In owner/repo form' },
      token: { label: 'Token', help: 'Fine-grained token: this repository only, Issues read and write' },
      labels: { label: 'Extra labels', help: 'Comma separated; the bekci label is always added' },
      api_url: { label: 'API URL', help: 'GitHub Enterprise only (e.g. https://ghe.example.com/api/v3); empty means github.com' },
    },
  },
  jira: {
    help: 'Opens an issue in a Jira project when an outage starts, adds reminders as comments and on recovery comments and applies the first "Done" transition of the workflow. The test notification opens no issue, it only checks project access.',
    fields: {
      base_url: { label: 'Jira URL' },
      email: { label: 'Email', help: 'Jira Cloud account; leave empty for a Data Center personal access token' },
      api_token: { label: 'API token', help: 'Cloud: id.atlassian.com › Security › API tokens' },
      project: { label: 'Project key' },
      issue_type: { label: 'Issue type', help: 'Name defined in the project (Task, Bug, Incident)' },
      labels: { label: 'Extra labels' },
    },
  },
  apprise: {
    help: 'Sends to 100+ services through your own Apprise API server.',
    fields: {
      server: { label: 'Apprise server URL' },
      urls: { label: 'Apprise URLs', help: 'Separate multiple URLs with commas. Stored as a secret.' },
    },
  },
} satisfies Shape<typeof tr>;
