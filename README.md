# Driving-School TDC/PDC Course Register

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/), free and open-source tools for micro and small businesses in India and the Philippines.

## What it does

A course register for Philippine driving schools that run the LTO Theoretical Driving Course (TDC) and Practical Driving Course (PDC):

- **Enrol** students with their LTMS client ID, in the TDC or in the PDC for one licence code. A fee above the cap in your rules is saved with a warning.
- **Schedule** sessions (date, time, module, instructor, and a vehicle for the PDC). It refuses an instructor not accredited for that course on that date, a vehicle of the wrong category or with lapsed registration, and an instructor or vehicle already booked at that time.
- **Log hours per module**: the minutes each student actually attended. They count only after the session's own instructor signs them off.
- **Issue the school's own completion record**, serial-numbered per course and year (`PREFIX-TDC-2026-000001`), with a QR code holding the serial and a check code, only when every rule is met. Each refusal names the rule and the shortfall.
- **Verify** a record by pasting the QR text or typing the serial and check code: live, voided, unknown, altered, or check code missing.
- **Keep the accreditation register**: school, instructors and vehicles with their validity dates, CSV exports of the hour log, serial register, instructors and vehicles, and a full JSON backup.

Everything is one append-only log. Nothing is edited or deleted: a correction voids an entry (with a reason) and logs a new one, and a voided serial is never reused. Totals are recomputed from the log every time. Each entry stores the SHA-256 hash of the one before it, under the version tag `lto-ds-entry-v1`. **Accreditation register → Register file** re-walks the chain and names the first entry that was changed, inserted or removed. Entries cut from the end of the file leave no break, so note the entry count it shows. While the chain is broken, no record can be issued and Verify answers "cannot verify", never "valid".

## Who it's for

LTO-accredited driving schools in the Philippines that deliver the theoretical and practical courses: the office staff who enrol and schedule, the instructors who sign off hours, and whoever faces the LTO inspection.

## The named rules it implements

The LTO's website blocked automated reading when this was built. Every figure below comes from secondary sources, checked on 22 December 2026. The tool ships them **unconfirmed**, and no record can be issued until the school confirms them in the Rules tab, giving a name. Each issued record keeps a copy of the rule it was judged against.

| Rule | Figure in the tool | Source (checked 2026-12-22) |
|---|---|---|
| LTO MC JMT-2023-2390: TDC length | 15 h, at least 2 days, at most 8 h counted per day (the "7 h then 8 h" split), from 2023-04-15 | [Top Gear PH, 2023-03-23](https://www.topgear.com.ph/features/feature-articles/lto-driving-school-fees-explainer-a2619-20230323) |
| LTO MC JMT-2023-2390: PDC length | at least 8 h per licence code, at least 2 days; motorcycle may be 1 day on the instructor's recorded finding | [Top Gear PH, 2023-03-23](https://www.topgear.com.ph/features/feature-articles/lto-driving-school-fees-explainer-a2619-20230323) |
| Fee cap, TDC | PHP 1,000 (warning, not a block) | [Inquirer, 2023](https://newsinfo.inquirer.net/1746466/lto-to-impose-cap-on-driving-schools-fees-starting-april-15) |
| Fee cap, PDC motorcycle / light / heavy | PHP 2,500 / 4,000 / 8,000 (warning, not a block) | [sulit.ph, 2026](https://sulit.ph/driving-school-fees-philippines-lto-price-cap-2026/) |
| Licence codes per category | A, A1 motorcycle; B, B1, B2, BE light; C, D, CE heavy. BE's group is **unverified**: check current rules | [Manila Bulletin, 2021-01-08](https://mb.com.ph/2021/01/08/new-drivers-license-codes-what-can-you-drive/), [Top Gear PH](https://www.topgear.com.ph/features/feature-articles/drivers-license-restriction-codes-guide-a4354-20220223) (checked 2026-12-29) |
| Student must have an LTMS client ID | required before a record is issued | [ltoguide.com](https://ltoguide.com/lto-student-permit-requirements/) |

Not implemented: the 80% quiz pass mark of the online theoretical course (MC 2024-2503). The entry's solution does not ask for online delivery. The tool ships no TDC or PDC module list: the school types its own approved curriculum.

## Install and run

Needs Go 1.25 or later and nothing else (standard library only).

```sh
go build -o tdc-pdc-register .
./tdc-pdc-register -addr 127.0.0.1:8080 -data ./lto-driving-school-tdc-pdc-course-data.json
# open http://127.0.0.1:8080
go test ./...
```

Set up in this order: **Accreditation register** (school name, accreditation, serial prefix, instructors, vehicles), then **Rules** (modules, then check and confirm the figures), then **Students**, **Schedule**, **Hours & sign-off**, and **Completion records**.

### Who can read the data

Everything sits in the one JSON file given by `-data`, written with permissions `0600`. Only the computer account that runs the tool (and an administrator of that machine) can read it. It holds students' names and LTMS client IDs. The tool makes no network connection, sends nothing to LTMS or anywhere else, and logs nothing about students to the console. Exported file names carry only the export type and the date. Back up the file yourself: the **Full register backup** download is the same file.

## Scope and accuracy: what it does NOT do

- **It is not the LTO certificate.** The official TDC/PDC certificates are issued through the LTO's LTMS. This tool prints the school's own completion record, and says so at the top of the paper and in the first line of the QR code. It does not upload to LTMS.
- **QR verify is local.** The QR holds plain text (disclaimer, school, serial, course, student name, hours, check code; not the LTMS ID). Any phone can read it. Only the school's own copy of this tool can say whether it matches the register. There is no public verify URL. For a certificate third parties can check offline with a public key, see the sibling [Verifiable Skill Certificate Issuer](https://sreenivas-sadhu-prabhakara.github.io/verifiable-cert-issuer/).
- **Sign-off is not authenticated.** The instructor signs off on the school's machine. The tool records which instructor's sign-off was entered, but it has no per-instructor PIN or signature. Anyone at the keyboard can enter it.
- **The hash chain shows the file was not edited outside the tool.** It does not show that what was typed was true, and someone who rewrites the whole file and re-hashes it would not be detected. Neither would entries cut from the end of the file: removing a trailing void would make that voided record read as live again. Note the entry count shown under Register file, for example at each inspection.
- A rules version takes effect when it is saved, so its "in force from" date cannot be after today.
- "Today" is the date on the machine running the tool, in its own time zone.
- It makes no one compliant, accredited or eligible. Confirm every figure with the LTO.

## Licence

MIT. See [LICENSE](LICENSE).
