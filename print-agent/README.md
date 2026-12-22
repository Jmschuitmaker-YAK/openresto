# OpenResto Print Agent — prototype

A small Go agent for reservation receipts, running independently of the POS.
This is an **unreleased integration prototype**. The branch includes a server outbox and
private protocol; CI, staging and hardware verification are required before production.
Pair a fresh agent identity with each new installation.

## Design

- The agent makes outbound authenticated HTTPS requests only.
- Printers are mapped by local aliases (e.g. bar). The server cannot supply a
  network address or raw ESC/POS commands.
- A local durable journal records intent before the first printer write and
  remembers the terminal outcome by immutable job ID. Never automatically reprint
  an ambiguous delivery. TCP acceptance does not prove a physical receipt printed.
- An offline printer before any write is retryable. A partial write or interrupted
  process is uncertain and needs operator review.
- Journal records contain only job IDs, status and error codes, not guest details.
- Run exactly one process per agent credential and state directory. The agent locks
  its state directory; never reuse a credential on a different machine. Do not delete the journal while jobs
  can be replayed. Server jobs expire after 7 days and terminal history after 30 days. Local journal compaction is not yet implemented.
- Initial target: Linux (systemd), TCP ESC/POS printers. Other OS builds are
  experimental; Windows service installation and durability need further work.
- Initial receipts are portable ASCII (common accents transliterated); printer
  code-page support and layout need testing with actual equipment.

## Local development

From this directory: `go test ./...`, `go build ./...`.
Use a fake TCP printer and mock API for local unit tests. CI produces Linux test binaries and SHA256SUMS.
See protocol.md for the required API contract.

## Linux staging installation

On a staging system after building the agent: install the binary
to /usr/local/bin/openresto-print-agent, create /etc/openresto-print-agent,
copy config.example.json to config.json, set the HTTPS origin and printer mapping,
and set tokenFile to /run/credentials/openresto-print-agent.service/token.
Store the token in /etc/openresto-print-agent/token (root-only, mode 0600).
The config contains no credentials and may be read by the systemd dynamic user.
Install the included unit in /etc/systemd/system, then enable it with systemctl.
Do not install against the current production API.

## Acceptance checklist

1. Use a separate staging instance and fresh database. Confirm the server's HTTPS
   certificate is valid; do not bypass TLS verification.
2. In admin Email & Push, register the agent with the local alias, select receipt
   language, keep automatic printing disabled, and copy the one-time token to the
   protected file. Use an unused state directory for this new identity.
3. Start the service. Refresh status; the agent should connect. Send one test receipt.
   Verify the physical paper (sent status alone is not proof).
4. Enable automatic printing on staging only. Create, change and cancel a dummy
   booking; verify each receipt, language and local time.
5. Disconnect the printer, create a dummy booking, then reconnect. Verify retry and
   original order. Stop/start the agent and server; verify the queue survives.
6. Verify that an uncertain receipt requires explicit operator review; an approved
   reprint has a new identity and a visible REPRINT heading.
7. Revoke the staging agent and verify polling is refused. Restore production only
   through a separately approved deployment. Never share a token between machines.


## Receipt layout and offline preview

Optional per-printer `paperWidthMm`: 58 or 80 (default 80 for existing configs).
The conservative font-A layout wraps long names and notes. Heading, date/time
and guest count are emphasized. ESC d feeds four lines; GS V 66 0 feeds to
the cutting position and requests a partial cut when `cut` is enabled.
Actual cutter support and margins depend on the printer and need a physical check.

Generate a preview without credentials, network or printer:

```sh
./openresto-print-agent-linux-amd64 --preview 80 > receipt-80.html
./openresto-print-agent-linux-amd64 --preview 58 > receipt-58.html
```

Open the HTML in a browser. It uses the same sanitized layout as printing, but
is not an exact hardware emulation. It uses fictional booking data only.

### Optional Epson ticket notification

Per configured printer, `onlineTakeawayBuzzer` and `reservationBuzzer` default
to false. Enable only on a verified Epson TM-T88V with an empty DK connector
and Option Buzzer set to Do Not Use. Pin 5 also drives a cash drawer. Disable
both options before changing the cable, hardware or printer target. The
agent verifies the printer software setting. It cannot detect DK cabling.

The authenticated takeaway producer marks eligible original BAR jobs on
first publication. The existing booking-insert trigger marks original
reservation tickets. Tests, reprints, changes, cancellations, reactivations
and jobs present before the migration have no reservation eligibility. The
agent retains takeaway expiry checks and expects no takeaway expiry on a
reservation claim.

A fresh eligible job gets at most one sound attempt after durable local
`sent` and a successful server acknowledgement. A crash or lost
acknowledgement can omit the sound. Two 100 ms pulses, spaced about 650 ms
apart, use an independent bounded connection to the same printer. A buzzer
failure leaves the receipt bytes, job result and reconciliation unchanged.
Drain existing jobs with the options off before enabling the notification.

### Takeaway BAR receipts

New takeaway BAR receipts begin with `AFHALEN <table> | WEB #<order>` in
bold double height. Pickup and customer name use bold double height and double
width. They wrap at half the normal column count, including the pickup
date/time on 58 mm paper. The receipt ends at the total. Packing boxes remain
beside individual items.

From the repository root, render the approved synthetic fixture with the agent:

```sh
cd print-agent
go run . --preview 80 ../contracts/takeaway-bar-receipt.fixture.txt > takeaway-bar-80.html
go run . --preview 58 ../contracts/takeaway-bar-receipt.fixture.txt > takeaway-bar-58.html
```

New formatting applies as jobs are created. Previously queued text stays
readable with the updated agent. For an approved rollout, update the agent before
the backend so the new name emphasis is available when the first redesigned
receipt arrives. An agent rollback can still print the new plain-text receipt.
