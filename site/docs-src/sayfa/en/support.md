---
id: support
title: Support
nav: Support
description: Frequently asked questions about the Bekci iOS app and how to reach us.
section: Bekci
order: 2
path: /en/support/
---

The Bekci iOS app connects to a Bekci panel you run yourself. Most problems come down to the panel address, network access or panel settings, so the answers below check those first. For the panel itself, see the [docs](/en/docs/) and the [troubleshooting page](/en/docs/troubleshooting/).

## I can't connect to my panel {#cant-connect}

- Enter the panel address the way you type it in a browser, with `https://` (for example `https://uptime.example.com`). Panels on the internet need HTTPS with a valid certificate; `http://` only works for local network addresses (for example `http://192.168.1.10:8080`).
- Open the same address in the phone's browser. If it does not load, the problem is the network: the panel may only be reachable from an internal network or over VPN.
- The app needs panel version 1.10 or later. On an older panel you will see a warning that the panel does not support the mobile app; [update the panel](/en/docs/updates-backups/).
- If the panel is behind a reverse proxy (Nginx, Caddy, Cloudflare), make sure the `/api/mobile/` paths are not blocked.
- If you just want to look around, the **Try the sample panel** button on the sign-in screen lets you explore the app without a panel.

## Two-factor authentication (2FA) {#2fa}

If 2FA is on for your account, the app asks for a verification code after your password. Enter the 6-digit code from your authenticator app; codes change every 30 seconds, so make sure your phone's clock is set automatically. If you cannot reach your authenticator, use one of your recovery codes. If you have no recovery codes either, your panel administrator can reset your 2FA in the web panel under Settings > Users.

## Signing in with SSO (OIDC) {#oidc}

If your panel and app version support SSO (OIDC) sign-in for mobile, an SSO button appears on the sign-in screen; sign-in opens in the system browser and returns to the app. If you do not see the button, update the panel or ask your panel administrator to set a local password for your account; the app also signs in with a username and password.

## Notifications don't arrive {#notifications}

1. Check that notifications are on in iOS Settings > Notifications > Bekci. A Focus (Do Not Disturb) mode can silence them.
2. In the app, More > App shows the notification permission status; the panel decides which events are sent.
3. Your panel administrator must have enabled iOS notifications: the panel either sends directly with its own Apple key or uses the push.bekci.app relay. If neither is configured, the test notification returns an error.
4. Check that the notification rules cover you: notifications only arrive for channels attached to the monitor and for monitors you can see.

The [privacy policy](/en/privacy/#notifications) explains what data a notification carries.

## Removing a device {#remove-device}

- For this device: More > Account > Remove this device from the panel. The device's panel access is revoked and its notification registration is deleted.
- For another device (for example a lost phone): remove it from the other devices list under More > Account > This device, or from the mobile devices section of your account settings in the web panel.
- Changing your password removes access for all mobile devices automatically.

## Contact us {#contact}

For bug reports, suggestions or questions, [open an issue on GitHub](https://github.com/kadirsungurlu/bekci/issues). Include the app and panel versions and how we can reproduce the problem; do not share secrets such as passwords, access keys or your panel address.
