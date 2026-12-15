# SMSGate transport (development)

This development-stage plugin contains a Go SMS transport and an outbound OpenResto pull agent. Import `openresto-plugin.json` manually into the plugin settings. It is not ready for production. Run `go test -race ./...`, `go vet ./...` and `go build ./cmd/openresto-sms-agent` in this directory.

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

## Development agent

Copy config.example.json to a private configuration file and replace the example values. Use an HTTPS OpenResto origin and a private gateway origin. Store the API token and SMSGate password in separate files (0600), owned by the agent user. Use a private, persistent local state directory (0700). Run exactly one agent per installed plugin, on Linux:

```sh
go build -o openresto-sms-agent ./cmd/openresto-sms-agent
./openresto-sms-agent /path/to/config.json
```

Keep sendBookings false initially. Import the manifest, configure a consenting test recipient locally and use the OpenResto plugin Test action. Confirm physical receipt. The plugin API's sent state means acceptance, not carrier delivery: gateway_pending is recorded separately as a reason. The pull agent fetches the latest booking via the scoped bookings API only when explicitly enabled locally and remotely. It checks booking identity, date, party size and cancellation state and skips stale events (15 minutes). Initial booking texts are English only. Do not enable automatic guest messaging until configuration, templates, recipient-abuse safeguards and real-device tests are complete.

The durable attempt journal is written before submission. No message content, phone number or credentials are stored in the journal. An ambiguous attempt is not automatically repeated, even after restart. A manually replayed event is rejected at this stage. No automatic journal pruning or post-submission carrier-status polling yet; use a durable state directory and monitor disk usage. Skipped events are acknowledged as processed using the existing protocol's sent status and a skipped_* reason; a distinct skipped status is a future improvement. Do not interpret these as actual SMS sends.
