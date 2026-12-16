# SMSGate transport (development)

This development-stage plugin contains a Go SMS transport and an outbound OpenResto pull agent. Install SMS Gateway (Android) from the built-in plugin catalog (or import `openresto-plugin.json` manually). It is not ready for production. Run `go test -race ./...`, `go vet ./...` and `go build ./cmd/openresto-sms-agent` in this directory.

The local `POST /message` endpoint and Basic authentication have been tested against an Android device, including over a private VPN. The custom message ID, expiration and status reconciliation must still be verified against the installed SMSGate API; the automated tests use mock HTTP servers. Pending means accepted into the gateway queue, not delivered.

## Android setup

1. Install SMSGate from https://sms-gate.app/.
2. Grant SMS permission. If the option is disabled, open Android app info and, if available, choose Allow restricted settings for SMSGate only. Return to permissions and enable SMS. Vendor/version menus vary.
3. Turn off RCS on the gateway phone in **Google Messages → Messages settings → RCS chats**. SMSGate receives carrier SMS replies. Verify an incoming SMS appears in **SMSGate → Messages → Incoming** before enabling reservation SMS, and check that the sender's compose box says **Text message (SMS)** during the STOP trial. [SMSGate RCS support](https://docs.sms-gate.app/faq/general/)
4. Disable battery optimization for SMSGate in its system settings. Enable Start on boot. Test screen-off and reboot behavior.
5. Enable Local Server and start the service. Record its origin, username and password. Use unique strong credentials; no cloud server is needed.
6. Keep the endpoint private. Use a reserved local IP or stable VPN IP/hostname (e.g. Tailscale). Never expose a plain HTTP Basic-auth endpoint publicly. Verify connectivity from the actual agent runtime.
7. Send a test to an explicitly configured consenting recipient and confirm receipt before enabling automation.

## Integration checklist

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

Keep sendBookings false initially. Import the manifest, configure a consenting test recipient locally and use the OpenResto plugin Test action. Confirm physical receipt. The plugin API's sent state means acceptance, not carrier delivery: gateway_pending is recorded separately as a reason. The pull agent fetches the latest booking via the scoped bookings API only when explicitly enabled locally and remotely. It checks booking identity, date, party size and cancellation state and skips stale events (15 minutes). Select an SMS language (en, nl, de, fr or es) in the plugin settings; the agent uses predefined transactional text for each event. This development agent restricts all booking SMS to the locally configured consenting test recipient, even when sendBookings is true. Do not use for live guest messaging.

For a rehearsal on an internal Docker network, run the agent on the Docker host. Use a loopback-only TLS reverse proxy to the rehearsal container and trust its certificate only in the agent process (for example via `SSL_CERT_FILE` on Linux). Keep remote OpenResto connections on HTTPS. Route only the plugin pull endpoints and the scoped booking lookup through the rehearsal proxy. The host can reach the Android Local Server via an encrypted private network.

The durable attempt journal is written before submission. No message content, phone number or credentials are stored in the journal. An ambiguous attempt is not automatically repeated, even after restart. The result reason distinguishes a gateway connection failure, an HTTP status, and an invalid gateway response. Check gateway status for the original delivery reference and confirm receipt before initiating a separate test. A manually replayed event is rejected at this stage. The agent prunes delivery journal files after seven days. Use persistent local storage. An attempt marker with no result allows a read-only gateway lookup by message ID after restart. A failed lookup leaves the outcome uncertain. The agent does not continuously poll carrier status. Skipped events are acknowledged as processed using the existing protocol's sent status and a skipped_* reason; a distinct skipped status is a future improvement. Do not interpret these as actual SMS sends.

## Message templates

The agent uses predefined localized booking notifications and includes instructions to reply STOP. Older installations may still display custom template fields. The updated agent ignores those fields. Update the installed manifest during the rehearsal upgrade.

Use a dedicated SMSGate SIM and enable incoming SMS in Local Server mode. The agent checks the authenticated `GET /inbox` endpoint before sending and stores keyed suppression records in its private state directory. Keep that directory intact across upgrades. The inbox must return a complete SMS list of at most 500 entries. An unavailable or oversized inbox pauses SMS without affecting reservations. Review inbox size and keep it within the limit. A STOP sender must appear in international format. The first standalone word in the reply must be STOP. A short explanation after STOP is allowed.

Public reservations require an explicit, unchecked SMS opt-in. Changing the stored contact number revokes existing consent. The intake limit allows five new SMS opt-ins per IP per hour in each backend process. Set `BookingSms__TrustedProxies__0` to the immediate trusted reverse proxy IP if it appends the true socket peer to X-Forwarded-For. Without this setting, the limiter uses the socket peer and users behind the proxy share its budget. Disabling the SMS plugin retires queued and leased items and the agent rechecks the plugin immediately before sending booking SMS. Messages already submitted to Android cannot be recalled by this switch.

## First real-device trial (isolated test environment)

1. Check that the branch's CI, migration and Go tests pass. Do not merge or deploy to production. Build the branch in a separate test environment with its own database, no live email delivery, and no existing printer or plugin keys. Back up the test database before any migration.
2. On Android enable SMS permission, Local Server, disable battery optimization, enable Start on boot. Use a private LAN or Tailscale address. Check the gateway `/health` from the host that will actually run the agent. Cloud is not needed.
3. In the test OpenResto admin, install SMS Gateway (Android) for the test restaurant only and keep it disabled. Grant bookings:read and guests:read. Store the generated API token in a private file; store SMSGate's password separately. Copy the example configuration locally and fill in the HTTPS origin, gateway origin, username, file paths and the consenting test number. Never commit that configuration. Keep sendBookings false.
4. From plugins/smsgate, run go test -race ./... and go build -o openresto-sms-agent ./cmd/openresto-sms-agent. Run the binary with the private config path. Use the plugin Test action. Confirm one SMS arrives, and compare the gateway's reported message ID and state with the OpenResto delivery reference. Do not equate Pending with actual receipt.
5. For the booking trial only, stop the agent, set sendBookings true and restart using the same state directory. Enable the plugin, collectGuestPhone, sendConfirmation and the desired language; leave updates/cancellations off initially. Open /book in the test instance. Enter the locally configured test number in international format (e.g. +31, not 06), a test email and a future booking. Confirm one SMS arrives and the booking remains saved. Repeat with update and cancellation toggles separately; test stale events, screen off and interruption. Never use real guest data.
6. Verify that a different phone number receives nothing, and that stopping the agent does not block reservations. Disable the plugin and set sendBookings false after the trial. Keep the durable state directory intact; do not delete it to force retries.

The initial test build deliberately restricts booking sends to one configured test number. Public guest delivery requires a separate recipient-abuse design and approval. The existing journal prevents automatic repeats after an uncertain submission; it does not prove carrier delivery. An international input with example is supported; a country-code selector is not required for this controlled trial and remains future UX work.


## Linux service and operations

Install the binary at `/usr/local/bin/openresto-sms-agent` and the supplied unit at
`/etc/systemd/system/openresto-sms-agent.service`. Put `config.json`, `token` and `password`
in `/etc/openresto-sms` as root-owned files with mode 0600. Set `stateDir` to
`/var/lib/openresto-sms`. Systemd loads the files as service credentials and provisions
the private state directory. Run `sudo systemctl enable --now openresto-sms-agent`.
Use `journalctl -u openresto-sms-agent` for connectivity errors. Keep the state directory
during upgrades and restarts. Stop the service before updating the binary.

The rolling limits are five attempts per recipient and 100 total each day.
Test, booking and ambiguous attempts all count. Use one agent per gateway, or share
the same persistent local state directory across that gateway's agents so the limits
are shared. Rate limiting skips the notification and leaves the reservation intact.
The budget stores keyed recipient hashes rather than phone numbers. A missing or
unreadable budget after a failed write should be investigated before resuming.
Avoid deleting the state directory to clear a limit or retry an uncertain send.

In the delivery list, queued means awaiting an agent, and the shared plugin protocol
uses sent for acknowledged deliveries. Read the reason with the status. A
`skipped_*` reason means the agent made no SMS request. Gateway pending and processed
mean the gateway accepted the message. Gateway sent and delivered are device or carrier
reports. Verify handset receipt separately during a trial. A gateway failure or
unknown response needs operator investigation before another send.

Booking update SMS are sent for changed reservation times, party sizes or restaurants
through the admin edit flow. Internal table and note edits, extensions of the
internal end time and unchanged saves are excluded.
