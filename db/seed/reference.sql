-- Reference seed: the rule corpus this app is.
--
-- Applied on EVERY start, inside its own transaction, after all migrations.
--
-- The provenance rule, which every statement below follows exactly:
--
--   INSERT ... VALUES (..., 'seed')
--   ON CONFLICT (<natural key>) DO UPDATE
--      SET <value columns>
--    WHERE <table>.source = 'seed';
--
-- The WHERE clause is on the TARGET TABLE's source, not EXCLUDED.source. That
-- is what makes a row somebody edited untouchable: any write through the app
-- sets source = 'user', and this statement then never reaches it again.
--
-- The DO UPDATE SET list never assigns source, and never assigns updated_at or
-- active:
--   * source, because a 'seed' row must stay 'seed' and a 'user' row is not
--     reached at all;
--   * updated_at, because it records somebody's edits, and re-applying an
--     unchanged seed must leave every value identical (the idempotency gate
--     compares values row by row, not just counts);
--   * active, because a retired rule must stay retired. The seed must not
--     switch a rule back on that somebody switched off.
--
-- PROVENANCE OF THE RULES THEMSELVES.
--
-- Every row in lint_rule below quotes a sentence, or a piece of the ABNF, that
-- is in RFC 5545 (Internet Calendaring and Scheduling Core Object
-- Specification, September 2009), in the section named in spec_section. The
-- quotes are literal, whitespace-normalised. Where the requirement is written
-- inside an ABNF comment, the quote keeps the leading semicolons exactly as the
-- RFC prints them, so the reader can find the line rather than a paraphrase of
-- it. Nothing here is a claim about what
-- any calendar program does with a file: that is untestable offline, it rots,
-- and it is not what this app is for. The tier says what the SPECIFICATION
-- requires and what the violation leaves undecided, and nothing else.
--
-- lint_setting is the other kind of default entirely: three round numbers that
-- keep a report readable. They are drawn from nothing, they are labelled in the
-- interface as editable defaults with no source, and no screen presents them as
-- researched.

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-W-LINE-BREAK', 'Every content line ends with CRLF, not a bare LF and not a bare CR.', 4, '3.1',
        'Content lines are delimited by a line break, which is a CRLF sequence (CR character followed by LF character).',
        'Whether a lone CR or LF is a line break the author meant or a character that survived a transfer step cannot be settled from the file, so where one content line stops and the next starts is the reader''s guess.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-W-NO-SEPARATOR', 'Every content line carries a colon separating the property name from its value.', 4, '3.1',
        'contentline = name *(";" param ) ":" value CRLF',
        'The line names no property and carries no value, so nothing in the file says what the text on it was meant to be.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-W-BAD-NAME', 'A property name is made only of letters, digits and hyphens.', 4, '3.1',
        'iana-token = 1*(ALPHA / DIGIT / "-")',
        'Whether the text before the colon is a property name, part of a value, or the remains of a fold that went wrong has no answer in the file.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-W-CONTROL-CHAR', 'A content line carries no control character other than HTAB.', 4, '3.1',
        'CONTROL = %x00-08 / %x0A-1F / %x7F ; All the controls except HTAB',
        'Whether the control character is data, a line break that was half removed, or the residue of an encoding step is left open, and so is where the value ends.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-W-UNCLOSED', 'Every BEGIN is closed by an END naming the same component, in the same order.', 4, '3.6',
        'iana-comp = "BEGIN" ":" iana-token CRLF 1*contentline "END" ":" iana-token CRLF',
        'Where the component ends, and therefore which properties belong to it and which belong to the one around it, has no answer in the file.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-W-NOT-VCALENDAR', 'The first and last content lines of the file are BEGIN:VCALENDAR and END:VCALENDAR.', 4, '3.4',
        'The first line and last line of the iCalendar object MUST contain a pair of iCalendar object delimiter strings.',
        'Whether the text is a whole iCalendar object or a fragment cut out of one cannot be told from the file, so a reader cannot know whether anything is missing.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-M-PRODID-MISSING', 'The calendar object carries a PRODID property.', 2, '3.6',
        'An iCalendar object MUST include the "PRODID" and "VERSION" calendar properties.',
        'Nothing in the file says which program wrote it, so an oddity in the data cannot be traced back to the thing that produced it.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-M-VERSION-MISSING', 'The calendar object carries a VERSION property.', 2, '3.7.4',
        'This property MUST be specified once in an iCalendar object.',
        'Which version of the iCalendar specification the file is written against is not stated, so a reader has to assume one and cannot be corrected.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-M-NO-COMPONENT', 'The calendar object carries at least one calendar component.', 2, '3.6',
        'In addition, it MUST include at least one calendar component.',
        'Whether this is an empty calendar or a calendar whose components were lost on the way cannot be told apart.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-M-UID-MISSING', 'Every VEVENT, VTODO, VJOURNAL and VFREEBUSY carries a UID property.', 2, '3.8.4.7',
        'The property MUST be specified in the "VEVENT", "VTODO", "VJOURNAL", or "VFREEBUSY" calendar components.',
        'Nothing identifies the component across files, so a later copy of it cannot be matched to this one and there is no way to tell an update from a second entry.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-M-DTSTAMP-MISSING', 'Every VEVENT, VTODO, VJOURNAL and VFREEBUSY carries a DTSTAMP property.', 2, '3.8.7.2',
        'This property MUST be included in the "VEVENT", "VTODO", "VJOURNAL", or "VFREEBUSY" calendar components.',
        'When this version of the component was written is not recorded, so two copies of it cannot be put in order and neither can be shown to be the later one.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
-- Section 3.6 is "Calendar Components", the section that contains the six
-- component definitions this rule spans: 3.6 itself for VCALENDAR's own
-- properties, and 3.6.1 to 3.6.5 for VEVENT, VTODO, VJOURNAL, VFREEBUSY and
-- VTIMEZONE. The sentence quoted here is the one in 3.6. Every FINDING carries
-- the section and the sentence of the component it was actually found in --
-- backend/domain/document.go holds that table -- because no one sentence in the
-- specification states this requirement for all six. This row used to say
-- '3.6.1' for every one of them, so a repeated PRODID in a VCALENDAR or a
-- repeated TZID in a VTIMEZONE was reported against the Event Component's
-- definition, which mentions neither property, with a sentence from it quoted
-- as proof.
VALUES (1, 'ICS-M-PROPERTY-REPEATED', 'A property the component definition allows only once appears only once.', 2, '3.6',
        '; The following are REQUIRED, ; but MUST NOT occur more than once.',
        'Which of the repeated values is the one that counts is not stated anywhere in the file, and the two may disagree.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-M-PARAM-DQUOTE', 'A property parameter value carries no double-quote character except as its own delimiters.', 2, '3.2',
        'Property parameter values MUST NOT contain the DQUOTE character.',
        'Where the parameter value ends, and therefore where the property value begins, cannot be settled from the line.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
-- Cited from 3.2.19, the TZID parameter's own definition, whose sentence covers
-- both halves of this rule in one. The row used to quote 3.3.5, which prohibits
-- TZID on a DATE-TIME in UTC and says nothing whatever about a DATE value -- so
-- every finding about a DATE shipped with a citation that did not contain the
-- requirement it was offered as proof of.
VALUES (1, 'ICS-T-TZID-ON-UTC', 'TZID is not applied to a value already written in UTC, nor to a DATE value.', 1, '3.2.19',
        'The "TZID" property parameter MUST NOT be applied to DATE properties and DATE-TIME or TIME properties whose time values are specified in UTC.',
        'The value fixes one instant and the parameter names a zone for it as well, so the line gives two answers for one time and does not say which is meant.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-T-TZID-NO-VTIMEZONE', 'Every TZID the file uses has a matching VTIMEZONE component in the same file.', 1, '3.2.19',
        'An individual "VTIMEZONE" calendar component MUST be specified for each unique "TZID" parameter value specified in the iCalendar object.',
        'The offset that turns this written local time into an instant is nowhere in the file, so the moment it denotes depends on whichever zone table the reader happens to hold.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-T-UTC-OFFSET', 'A DATE-TIME value is never written with a numeric UTC offset.', 1, '3.3.5',
        'The form of date and time with UTC offset MUST NOT be used.',
        'The value is in none of the three forms the specification defines, so whether the offset is to be applied, ignored, or read as part of the digits has no answer.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-T-DTEND-BEFORE-DTSTART', 'DTEND is later in time than DTSTART.', 1, '3.8.2.2',
        'its value MUST be later in time than the value of the "DTSTART" property',
        'The component covers no stretch of time going forwards, so how long it lasts is not stated by the file and has to be invented by whoever reads it.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-T-DTEND-TYPE-MISMATCH', 'DTEND has the same value type as DTSTART: both a DATE, or both a DATE-TIME.', 1, '3.8.2.2',
        'The value type of this property MUST be the same as the "DTSTART" property',
        'One end of the component is a whole day and the other is an instant, so where the component ends depends on which of the two readings is taken.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-T-DTEND-AND-DURATION', 'A VEVENT carries DTEND or DURATION, never both.', 1, '3.6.1',
        '; Either ''dtend'' or ''duration'' MAY appear in ; a ''eventprop'', but ''dtend'' and ''duration'' ; MUST NOT occur in the same ''eventprop''.',
        'Two different endings are written down and the file does not say which one is the event''s, so its length is whichever a reader picks.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-T-DTSTAMP-NOT-UTC', 'DTSTAMP is written in the UTC form.', 1, '3.8.7.2',
        'The value MUST be specified in the UTC time format.',
        'When the component was last written is recorded against no fixed zone, so two versions of it cannot reliably be put in order.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-T-UNTIL-AND-COUNT', 'One RRULE carries UNTIL or COUNT, never both.', 1, '3.3.10',
        '; The UNTIL or COUNT rule parts are OPTIONAL, ; but they MUST NOT occur in the same ''recur''.',
        'Where the series stops has two answers on one line, and the file does not say which of them to take.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-T-UNTIL-NOT-UTC', 'When DTSTART is a UTC time or carries a TZID, UNTIL is written in the UTC form.', 1, '3.3.10',
        'If the "DTSTART" property is specified as a date with UTC time or a date with local time and time zone reference, then the UNTIL rule part MUST be specified as a date with UTC time.',
        'The last instance of the series falls at a time that depends on the zone the UNTIL value is read in, so the series can end one occurrence early or one late.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-T-UNTIL-TYPE-MISMATCH', 'UNTIL has the same value type as DTSTART.', 1, '3.3.10',
        'The value of the UNTIL rule part MUST have the same value type as the "DTSTART" property.',
        'Whether the bound is a whole day or an instant is not stated, so the final occurrence may be inside the series or outside it.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-T-DTSTART-MISSING', 'A VEVENT carries DTSTART unless the calendar specifies a METHOD.', 1, '3.6.1',
        '; The following is REQUIRED if the component ; appears in an iCalendar object that doesn''t ; specify the "METHOD" property; otherwise, it ; is OPTIONAL; in any case, it MUST NOT occur ; more than once.',
        'The component has no start, so its end, its length and every occurrence of its recurrence rule rest on a date the reader supplies.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
-- Section 3.3.5 defines DATE-TIME as a date joined to a time, which is what
-- this rule requires a value to be. The two halves are defined elsewhere -- the
-- date in 3.3.4, the time of day in 3.3.12 -- so each FINDING carries the
-- section for the half the value actually broke. This row used to cite 3.3.4
-- for all three faults, which meant an hour of 25 was reported against an ABNF
-- about months and days of the month that says nothing about hours.
VALUES (1, 'ICS-T-VALUE-NOT-A-DATE', 'A DATE or DATE-TIME value names a real calendar date and a real time of day.', 1, '3.3.5',
        'date-time = date "T" time ;As specified in the DATE and TIME ;value definitions',
        'The value has the shape of a date or a date and time and names no moment, so what it denotes is whatever the reader''s own rounding or rejection does with it.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-S-LINE-TOO-LONG', 'A line of text stays at 75 octets or fewer, folding when it would be longer.', 3, '3.1',
        'Lines of text SHOULD NOT be longer than 75 octets, excluding the line break.',
        'Nothing in the file says where the line was meant to break, so anything that folds or truncates it decides that for itself.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-S-FLOATING-TIME', 'Floating time is used only where a wall clock with no zone is what was meant.', 3, '3.3.5',
        'Floating time SHOULD only be used where that is the reasonable behavior.',
        'The value names a wall clock and no zone, so the instant it denotes depends on where the reader is, and the file does not say whether that was the intention.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
-- Cited from 3.8.5.3, the RRULE property's own definition, whose Conformance
-- clause states the requirement once for every component this rule is applied
-- to. The row used to cite 3.6.1, the Event Component, which left a repeated
-- RRULE in a VTODO or a VJOURNAL quoting a section that does not govern it.
VALUES (1, 'ICS-S-RRULE-REPEATED', 'A component carries at most one RRULE.', 3, '3.8.5.3',
        'This property can be specified in recurring "VEVENT", "VTODO", and "VJOURNAL" calendar components as well as in the "STANDARD" and "DAYLIGHT" sub-components of the "VTIMEZONE" calendar component, but it SHOULD NOT be specified more than once.',
        'Whether the series is the union of the rules, the first of them, or the last is not stated, so the set of occurrences is not determined by the file.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_rule (profile_id, code, title, tier, spec_section, spec_quote, ambiguity, source)
VALUES (1, 'ICS-S-UID-NO-DOMAIN', 'A UID carries a domain identifier on the right-hand side of an @.', 3, '3.8.4.7',
        'it is RECOMMENDED that the right-hand side contain some domain identifier (either of the host itself or otherwise) such that the generator of the message identifier can guarantee the uniqueness of the left-hand side within the scope of that domain.',
        'Whether two components carrying this identifier are the same entry or two entries that were numbered alike by two unrelated programs cannot be settled from the files.', 'seed')
ON CONFLICT (profile_id, code) DO UPDATE
   SET title        = EXCLUDED.title,
       tier         = EXCLUDED.tier,
       spec_section = EXCLUDED.spec_section,
       spec_quote   = EXCLUDED.spec_quote,
       ambiguity    = EXCLUDED.ambiguity
 WHERE lint_rule.source = 'seed';

INSERT INTO lint_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'max_findings_per_report', 'Most findings one report carries', 'findings', 500, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE lint_setting.source = 'seed';

INSERT INTO lint_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'max_file_bytes', 'Largest file this app will read', 'bytes', 2000000, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE lint_setting.source = 'seed';

INSERT INTO lint_setting (profile_id, setting_key, label, unit, value_int, source)
VALUES (1, 'excerpt_chars', 'How much of an offending line is quoted back', 'characters', 120, 'seed')
ON CONFLICT (profile_id, setting_key) DO UPDATE
   SET label     = EXCLUDED.label,
       unit      = EXCLUDED.unit,
       value_int = EXCLUDED.value_int
 WHERE lint_setting.source = 'seed';
