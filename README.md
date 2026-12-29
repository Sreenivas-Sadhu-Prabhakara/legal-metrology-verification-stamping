# Legal Metrology Verification & Stamping Tracker

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source tools for micro and small businesses. MIT licensed. One Go binary, no dependencies outside the standard library, no network access of any kind.

## What it does

Every weighing and measuring instrument used in trade must be reverified and stamped by Legal Metrology on its own periodic cycle. A weighbridge or weighing-scale service firm looking after hundreds of client instruments loses track of the dates, and a client ends up trading on an illegal, unstamped scale.

This tool keeps the whole book in one register. For each client instrument you record the type, make, serial, capacity, accuracy class, state and the date it was last verified and stamped. The tool then:

- **works out the next due date** from the instrument type's reverification interval (24, 60 or 12 months), or uses the date printed on the certificate when you enter one — the certificate always wins;
- **ranks a worklist** worst-first: overdue, due inside a reminder tier (90 / 30 / 7 days by default), undated, then in order;
- **forces a reverification after repair or reinstallation**, whatever the interval says;
- **keeps a per-client register**, folding look-alike spellings of a client's name into one customer;
- **exports and imports** the whole register as one CSV.

An instrument is in order through the whole of its due date (the due day itself is nought days left, not overdue). An instrument with no due date recorded reads amber and needs action — never green. An empty register is never reported as "all clear".

## Who it's for

Firms that sell, install and service weighbridges and weighing scales and manage the Legal Metrology verification of their clients' instruments — the operators without a compliance desk.

## The named rules it implements

Verification and stamping are required under the **Legal Metrology Act 2009**; the periods are set by **rule 27(2) of the Legal Metrology (General) Rules 2011**, as amended by the **Seventh Amendment (G.S.R. 905(E), 18 December 2025)**. The intervals below are user-editable starting points; the date on the certificate always wins.

| What it sets | Value | Source | As at |
|---|---|---|---|
| Reverification: weights, capacity & length measures, tapes, beam scales, counter machines, petrol & diesel dispensers | 24 months | Legal Metrology (General) Rules 2011, rule 27(2), amended by G.S.R. 905(E) dated 18 Dec 2025 — [ssrana.in](https://ssrana.in/articles/verification-of-weights-measures-legal-metrology-act/) | 2025-12-18 |
| Reverification: storage tanks | 60 months | Rule 27(2) as amended (same source) | 2025-12-18 |
| Reverification: every other weight or measure, incl. tank lorries | 12 months (residual clause) | Rule 27(2) as amended (same source) | 2025-12-18 |
| Reverification: **weighbridges and electronic scales** | 12 months — **not settled** | Not named in the rule; this tool's reading of the residual clause. **Confirm with your State Legal Metrology office.** | 2025-12-18 |
| After repair or reinstallation | reverify now | Rule 27(2) as amended | 2025-12-18 |
| Who may verify | State officer or Government Approved Test Centre | Govt Approved Test Centre Amendment Rules 2025/2026 — [scconline.com](https://www.scconline.com/blog/post/2025/10/28/legal-metrology-government-approved-test-centre-amendment-rules-2025/) | 2025-10-24 |

The reverification figures above were verified against sources on **22 December 2026**. The weighbridge / electronic-scale interval is the one reading in this tool that is **not** fixed by the rule; the tool marks any due date resting on it as *interval not settled* until you confirm it or enter the certificate date.

## Install and run

Go 1.25 or later:

```sh
# build once, then run the binary anywhere
go build -o legal-metrology-verification-stamping .
./legal-metrology-verification-stamping

# or run from source
go run .

# choose a different port or data file
./legal-metrology-verification-stamping -addr 127.0.0.1:8137 -data ~/instruments.json

# tests
go test ./...
```

Open `http://127.0.0.1:8080/`. It binds to loopback only unless you change `-addr`.

Data lives in one JSON file (`-data`, default `./legal-metrology-verification-stamping-data.json`), written atomically with owner-only permissions. Back it up by copying that file. No certificate is ever uploaded — each instrument holds a *reference* to where the paper is kept. The file names a firm's clients and instrument serials, so it is readable by its owner and nobody else; identifiers never appear in logs or export filenames.

## Scope and accuracy — what it does NOT do

- It is **not** a verification service: it does not carry out, certify or file verification, and it makes no instrument compliant. Only a Legal Metrology officer or an approved test centre can verify and stamp an instrument.
- It knows **only what you typed in**: an instrument you did not add cannot appear, and a date typed wrongly stays wrong.
- It does **not** compute the standard test weights needed to verify a weighbridge.
- It carries **no penalty or fee figures**. The Jan Vishwas (Amendment of Provisions) Act 2026 changed the Legal Metrology Act's penalties from 1 May 2026 (an improvement-notice mechanism for many first offences; penalties that rise over time), so rather than print a figure that could be stale, this tool prints none.
- It does **not** decide an instrument's category or accuracy class, and it is connected to **no** government system.
- Money/quantity note: capacities are held as exact decimals (never binary floats), with the unit explicit. The tool does no arithmetic on them; they are descriptive.

Confirm every period and date with your State Legal Metrology department before acting on anything here.
