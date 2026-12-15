# SMSGate transport (development)

This is the initial standalone Go HTTP transport for an optional Android SMSGate pull agent. It is not yet an installable plugin and does not send reservation notifications. Run `go test ./...` in this directory.

The local `POST /message` endpoint and Basic authentication have been tested against an Android device, including over a private VPN. The custom message ID, expiration and status reconciliation must still be verified against the installed SMSGate API; the automated tests use mock HTTP servers. Pending means accepted into the gateway queue, not delivered.

## Android setup (for the future agent)

1. Install SMSGate from https://sms-gate.app/.
2. Grant SMS permission. If the option is disabled, open Android app info and, if available, choose Allow restricted settings for SMSGate only. Return to permissions and enable SMS. Vendor/version menus vary.
3. Disable battery optimization for SMSGate in its system settings. Enable Start on boot. Test screen-off and reboot behavior.
4. Enable Local Server and start the service. Record its origin, username and password. Use unique strong credentials; no cloud server is needed.
5. Keep the endpoint private. Use a reserved local IP or stable VPN IP/hostname (e.g. Tailscale). Never expose a plain HTTP Basic-auth endpoint publicly. Verify connectivity from the actual agent runtime.
6. Send a test to an explicitly configured consenting recipient and confirm receipt before enabling automation.

## Integration roadmap

- Add optional, validated international customer phone data to bookings, including migration, admin and guest UI, scoped API mappings, and public redaction. Avoid marketing use.
- Use the existing pull-plugin lease/outbox infrastructure. Keep gateway address and secrets in deployment-controlled agent configuration, not guest input or exported manifests. Do not weaken SSRF protection. Give the plugin only necessary guest data.
- Support independent event toggles and locale-aware templates for creation, update, and cancellation. Skip bookings without phone numbers without triggering failure or retry.
- Persist stable message IDs and reconcile uncertain outcomes; verify duplicate ID and expiration semantics on the real device. Distinguish queued, sent and delivered, and avoid sending stale messages.
- Add reminders separately with cancellation/rescheduling semantics. Provide setup instructions and UI translations for en, nl, de, fr and es.
- Test permissions, screen-off, reboot, VPN connectivity, offline recovery, duplicate prevention, stale events, and existing booking/printing/email behavior before deployment.

No production addresses, telephone numbers or credentials belong in this repository.
