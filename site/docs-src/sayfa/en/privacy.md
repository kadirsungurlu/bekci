---
id: privacy
title: Privacy policy
nav: Privacy
description: What the Bekci iOS app and the bekci.app website send, where it goes, and what is never collected.
section: Bekci
order: 1
path: /en/privacy/
---

Last updated: December 9, 2026. This policy covers the Bekci iOS app ("the app") and the bekci.app website.

## In short {#in-short}

- Bekci is a monitoring panel that runs on your own server. The app connects only to the panel address you enter.
- The Bekci developer does not collect, store or sell data about you. The app has no sign-up, analytics, advertising, tracking or third-party SDKs.
- The monitors, incidents, servers and users you see in the app live in your panel's database; whoever runs the panel is responsible for that data.

## What the app sends and where {#data-flow}

| Data | Goes to | Why |
|---|---|---|
| Panel address, username, password, 2FA code | Your panel only | To sign in. The password is not stored on the device. |
| Device access key | Hashed on your panel, in the Keychain on the device | Authenticating later requests |
| Device name and model | Your panel only | Account > This device and the panel's device list |
| Notification and Live Activity tokens (push tokens) | Your panel; if notifications are on, the push.bekci.app relay and Apple for delivery | Sending incident notifications |

The app does not access your location, contacts, photos, health data, advertising identifier (IDFA) or information about other apps on the device.

## Notifications and the push.bekci.app relay {#notifications}

You only receive notifications if you turn them on and your panel administrator has enabled iOS notifications. Apple's push service (APNs) requires an app key, so panels use one of two paths:

- **Direct:** the panel sends to Apple with its own Apple key. Bekci infrastructure is not involved at all.
- **Relay:** the panel sends the notification to the relay at push.bekci.app, which forwards it to Apple. For delivery only, the relay receives: the panel ID (a random value), the device token and the notification text (for example the monitor name and state).

The relay does not store or log the notification text or the panel address. Its operational log contains only the time, the first 8 characters of the panel ID, the last 6 characters of the token, the Apple push environment (sandbox or production), a summary of the network the panel connects from (the /24 network for IPv4, /48 for IPv6; the full IP address is not written), and the delivery result and duration; this log is kept for at most 14 days and then deleted automatically. Only the panel ID, a hash of the panel key and counters are kept permanently (to limit abuse).

You can turn notifications off at any time in iOS Settings > Notifications > Bekci; removing the device from the panel deletes the token as well.

## Face ID {#face-id}

Dangerous actions such as deleting require Face ID confirmation. Face data is processed on the device by Apple and is never given to the app. Confirmation uses a signing key created inside the Secure Enclave; the private key never leaves the device, and only the public key and signatures are sent to the panel.

## Stored on the device {#on-device}

The access key and the confirmation key are kept in the iOS Keychain; the panel address and display preferences are kept in the app's own settings. The Home Screen widget keeps the connected panel's address and the latest summary only in a shared Keychain group on the device. "Try the sample panel" mode connects to no panel; its data is generated on the device.

## Removing a device and deleting an account {#deletion}

- **Remove this device:** in the app, More > Account > Remove this device from the panel (or Sign out). The device's panel access is revoked, its notification registration is deleted from the panel and the session and keys on the device are cleared. You can remove your other devices from More > Account > This device or from the web panel.
- **Delete your account:** accounts live on your panel; you have no account with the Bekci developer. In the app, More > Account > Delete account shows you how: ask your panel administrator to delete your account (web panel: Settings > Users). Deleting a user also revokes access for all of their devices. If you run the panel yourself, you can delete the user there.
- Deleting the app also deletes its data on the device.

## The bekci.app website {#website}

The website uses no cookies, analytics or third-party scripts. The server may keep a standard access log (IP address, path, time) for security and operations.

## Children {#children}

The app is an administration tool for monitoring servers and services; it is not directed at children and does not knowingly collect data from children.

## Changes and contact {#contact}

If this policy changes, the current text is published on this page and the date is updated. For questions, [write to us on GitHub](https://github.com/kadirsungurlu/bekci/issues). Support page: [/en/support/](/en/support/).
