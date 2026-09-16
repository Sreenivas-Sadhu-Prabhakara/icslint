# icslint

Open a `.ics` calendar file and see every RFC 5545 rule it breaks: each one
quoted to the section of the specification it comes from, anchored to the line in
your file, and told with the ambiguity the violation leaves behind.

It is one Go binary with two ways to run it. Name some files and it prints what
is wrong with them; start it with none and it serves a JSON API on localhost.
Both read the same rule book, out of one SQLite file it makes for you.

Nothing it does reaches a network. The whole of RFC 5545 that it knows is
compiled into the binary.

## Run it

Check some files:

```
go run ./backend/cmd/server calendar.ics another.ics
```

One line per finding, in the shape editors and scripts already understand, with
the rule, the quoted requirement and the ambiguity under it:

```
calendar.ics:8: time    ICS-T-DTEND-BEFORE-DTSTART  DTEND 20260716T090000 is before DTSTART 20260716T093000 on line 7
        | DTEND;TZID=Asia/Kolkata:20260716T090000
        rule:      DTEND is later in time than DTSTART.
        RFC 5545 section 3.8.2.2: its value MUST be later in time than the value of the "DTSTART" property
        leaves open: The component covers no stretch of time going forwards, so how long it lasts is not stated by the file and has to be invented by whoever reads it.
```

It exits `0` when nothing was found, `1` when something was, and `2` when it
could not do the job at all.

Serve the JSON API instead:

```
go run ./backend/cmd/server
```

The browser interface is built separately, by `scripts/build-web.sh`, which
writes the published page into `docs/`. The binary serves whatever has been
copied into `backend/cmd/server/webdist/`, and what is checked in there is a
placeholder page that says so, so a fresh clone serves the API and nothing else.

There is nothing to install and nothing to start first. The database is a single
file, created on the first run under your own config directory
(`~/Library/Application Support/icslint/icslint.db` on macOS, `~/.config/icslint/`
on Linux); `--db /some/other/path.db` puts it wherever you like.

The server applies any unapplied migrations, applies the reference seed, and only
then does anything else. A start that cannot migrate or seed exits non-zero
rather than working against a schema it is not sure of.

To save a copy of your data, copy that file while nothing is running. There is no
import and no restore button, so this is a copy you make and keep, not a backup
the app manages.

To fill the database with sample reports for a first look:

```
go run ./backend/cmd/server --seed=demo
```

Every report it puts there is labelled `DEMO-`, the `.ics` files behind them are
made up, and the interface keeps a SAMPLE banner up while any of them are
present. `DEMO-` is reserved: a report you save yourself is refused if it starts
with it, so nothing of yours is ever shown to you as made up. There is no delete
— the banner goes when you use a database file the sample rows were never
applied to.

## The rule book

`db/seed/reference.sql` is the product. It carries one row per rule, and every
row names an RFC 5545 section and quotes the sentence, or the piece of the
grammar, that states the requirement. Where the requirement is written inside a
comment in the grammar, the quote keeps the leading semicolons exactly as the RFC
prints them, so you can find the line rather than a paraphrase of it.

Severity is a four-way scale, and every tier is something the specification
itself settles:

| Tier | Meaning |
|------|---------|
| 1 | a MUST-violation that changes the meaning of a date or a time |
| 2 | a MUST-violation that changes no date and no time |
| 3 | a SHOULD-violation |
| 4 | not a well-formed content line |

The scale is deliberately not "how loudly some other program fails". That is a
claim about software this program cannot see, cannot test offline, and which
changes without notice.

The rule book is also yours. Re-grade a rule or switch it off in the interface
and that row is marked as yours, permanently: a later version can correct a rule
you never touched and will never overwrite one you chose. A detector with no rule
in the book reports nothing at all, so switching a rule off stops the findings it
explained on the very next check.

## The two seed layers

`db/seed/reference.sql` is applied on every start. Each row it writes is marked
`source = 'seed'`, and the moment you change a rule through the app that row is
marked `source = 'user'` and the seed never touches it again.

`db/seed/demo.sql` is three sample `.ics` files and the reports this program
produced for them, applied only under `--seed=demo`. The findings in it are not
typed out by hand: they are the checker's own output, and the test suite
re-derives them from the stored bytes on every run.

## Layout

```
backend/domain/     the reader and the rule evaluator: no SQL driver, no net/http, no database/sql
backend/store/      SQLite, migrations and seeding
backend/api/        HTTP handlers, request shapes, validation
backend/cmd/server/ flags, wiring, and the command-line mode
db/migrations/      numbered SQL, forward only, applied in one transaction each
db/seed/            reference.sql and demo.sql
app/                the browser interface
explainer/          the page that shows how the check is done, in full
docs/               the built demonstration and its landing page
scripts/            verify.sh, test.sh, build-web.sh, check_explainer.sh
```

`scripts/verify.sh` is the gate: Go, Flutter, the built page in a real browser,
the migrations and both seeds against a throwaway SQLite file, and both
reader-facing pages. It prints `ALL VERIFY GREEN` only when every check passes.

## Honest limits

<!-- limits:start -->
- icslint reads a .ics file and says where it breaks RFC 5545. It cannot tell you whether the file says what its author meant.
- It says nothing about what any calendar program will do with a file, because it cannot see one, it cannot test one offline, and an answer like that would stop being true without anyone noticing.
- It carries no time zone database, so it will not put two local times written under two different TZID values in order, and it says nothing rather than guessing.
- It reports a line break that is not CRLF. It does not report a file whose last line has no line break at all.
- It checks the rules in its own rule book and no others, so a file it passes is a file that broke none of those rules, not a file that is correct.
- It repairs nothing. There is no fix, no reformat and no rewrite: it reads the file and tells you, and the editing is yours.
- Your files and your saved reports live in one SQLite file on your own machine. Nothing here copies it anywhere, and there is no backup, so copying that file is your job.
<!-- limits:end -->

## Licence

MIT. See `LICENSE`. RFC 5545, "Internet Calendaring and Scheduling Core Object
Specification (iCalendar)", is published by the IETF and is free to read.
