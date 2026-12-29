# Guest-WiFi Contact Capture Portal

A free, single-binary **captive-portal splash** for a small property's guest WiFi. A guest who joins your network sees your branded page and — **with their explicit consent** — gives you an email or phone and sees a review prompt, before your router sends them on to the internet. The property, not the booking site, comes to know who its guest is, so it can invite them back for a direct stay.

It runs on your own machine, serves its pages from the binary on the loopback address, and stores everything in one local JSON file. It makes **no outbound network connection of any kind** — no telemetry, no update check, and it sends no email, SMS or WhatsApp itself.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), open-source software for micro and small businesses in India and the Philippines.

## What it does

- Shows a **branded splash** at `/portal` with your business name, tagline and WiFi instructions.
- Shows your **privacy notice** and will not capture anyone until you have written one.
- Captures an **email or phone** (you choose which fields the splash asks for).
- Records a **separate, optional marketing opt-in**. A WiFi sign-in is never by itself marketing consent.
- Offers a **review prompt** with a link the guest taps on their own device.
- Keeps every capture, withdrawal and erasure in an **append-only, hash-chained consent ledger**. Who may be marketed, whose enquiry window is open and who is due for erasure are all **derived by replaying the ledger**, never stored as a running total.
- Lets you **verify** the ledger has not been altered, **export** the marketing-consented contacts as CSV, and **record** withdrawals and erasure requests.

## Who it's for

Small properties offering guest WiFi in **India** and the **Philippines**: homestays, small hotels, guesthouses, cafes and resorts — the operators without a marketing department, who lose the guest to the OTA the moment the stay ends.

## The named rules it implements

Figures are editable in the tool. Each is shown as **confirmed** (checked against the source on the date given) or **check current rules** (unsourced for your region — your own policy).

| Rule it relies on | Instrument | Source | Checked |
| --- | --- | --- | --- |
| Main DPDP duties (notice, consent, security, breach, rights) start mid-May 2027, given as 13 May 2027 — build for then, not required now | Digital Personal Data Protection Act, 2023 & DPDP Rules, 2025 (G.S.R. 846(E)), India | <https://www.meity.gov.in/static/uploads/2025/11/53450e6e5dc0bfa85ebd78686cadad39.pdf> | 2026-12-22 |
| On an erasure request, stop using the data but keep the record and processing log at least one year before erasing | DPDP Rules, 2025 — minimum retention, India | <https://www.meity.gov.in/static/uploads/2025/11/53450e6e5dc0bfa85ebd78686cadad39.pdf> | 2026-12-22 |
| A promotional SMS needs a registered header/template and the number's consent recorded on the DLT system; a WiFi sign-in is not that; an enquiry allows messages for 7 days | Telecom Commercial Communications Customer Preference Regulations, 2018 (TRAI), amended to 2026 | <https://www.trai.gov.in/sites/default/files/2026-11/CR_10112026.pdf> | 2026-12-22 |
| Processing needs the data subject's freely-given, specific, informed consent (s.3(b)); s.16 gives rights to be informed, object, access, correct and order blocking/erasure | Data Privacy Act of 2012 (Republic Act No. 10173), Philippines | <https://www.privacy.gov.ph/data-privacy-act/> | 2026-12-29 |

The DPDP and TRAI entries follow the Open MSME catalogue's `law_check`, verified 22 December 2026; the RA 10173 entry was checked against privacy.gov.ph on 29 December 2026. In the Philippines there is no fixed statutory retention or enquiry figure, so there those two windows are your own policy and the tool says so rather than borrowing India's numbers.

## Install and run

Needs [Go 1.25+](https://go.dev/dl/).

```sh
go build -o guest-wifi-contact-capture-portal .
./guest-wifi-contact-capture-portal            # dashboard http://127.0.0.1:8080/  ·  splash http://127.0.0.1:8080/portal
```

It listens on loopback only and stores everything in `guest-wifi-contact-capture-portal-data.json` beside the binary (change with `-data`). To let guests on your LAN reach the splash, bind it to your network address and point your router's captive-portal / walled-garden landing page at `/portal`:

```sh
./guest-wifi-contact-capture-portal -addr 192.168.1.10:8080
```

Run the tests:

```sh
go test ./...
```

## Scope and accuracy (what it does NOT do)

- **It does not open the internet.** Your router grants access after the guest completes the splash; this tool is the splash and the consent record behind it.
- **It sends nothing.** No email, SMS or WhatsApp leaves this tool. It prepares your marketing list; you send from your own registered channel.
- **It cannot see your DLT registration (India).** A contact being marketable in this tool does not make a promotional SMS to them lawful — check your DLT consent first.
- **It does not sync between devices or machines.** The data is one file on one computer.
- **It does not make you compliant.** It shows the rules you work within and keeps an honest, tamper-evident record; the obligations remain yours.
- **The CSV layouts are this tool's own**, not a prescribed government form.
- **Erasure is not instant deletion.** On an erasure request the tool stops treating the contact as usable and records the earliest date it may be deleted (erasure date + the minimum retention). The actual deletion is yours to do on or after that date.

## Who can read the data

The data file (`*-data.json`) holds guests' names, contacts and consent. The tool writes it readable only by its owner (`0600`) and never sends it anywhere. Keep it on a machine only trusted staff can log into, and back it up. It is excluded from git by `.gitignore`; never commit it. Contact identifiers never appear in log output or in exported filenames.

## Licence

MIT — see [LICENSE](LICENSE).
