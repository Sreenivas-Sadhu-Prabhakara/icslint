-- Demo seed: three made-up .ics files and the reports this app produced for
-- them, so a first run, a screenshot and the explainer's worked example have
-- something to show.
--
-- Applied ONLY when the server is started with --seed=demo, after the reference
-- seed. With no --seed=demo these tables stay empty.
--
-- Every row is self-evidently fictional: the references start with DEMO-, the
-- summaries say so, and the interface shows a SAMPLE marker while any of these
-- rows are present. A demo row presented as real is a false claim.
--
-- These rows are source = 'user'. They stand for somebody's own files, not for
-- shipped defaults, so the reference seed never treats them as its own.
--
-- The findings below are not typed out by hand. They are what backend/domain's
-- evaluator produces for the file stored beside them, and TestDemoSeed in
-- backend/store re-derives them from the stored bytes on every run: if the
-- checker changes and this file does not, the suite goes red rather than the
-- sample quietly becoming a fiction about what the app does.
--
-- The file text is written as its lines joined with char(13) || char(10), so
-- that the CRLF terminators the checker reports on are in the data and cannot be
-- rewritten by an editor tidying up this file.

INSERT INTO scan_report (profile_id, reference, title, filename, scan_date, source_text,
                         line_count, finding_count, source)
VALUES (1, 'DEMO-0001', 'Sample: an invitation typed out by hand', 'sample-invitation.ics',
        '2026-01-12',
        'BEGIN:VCALENDAR' || char(13) || char(10) ||
       'VERSION:2.0' || char(13) || char(10) ||
       'PRODID:-//Sample Org//Sample hand export//EN' || char(13) || char(10) ||
       'BEGIN:VEVENT' || char(13) || char(10) ||
       'UID:sample-0001' || char(13) || char(10) ||
       'DTSTAMP:20260112T101500' || char(13) || char(10) ||
       'DTSTART;TZID=Asia/Kolkata:20260716T093000' || char(13) || char(10) ||
       'DTEND;TZID=Asia/Kolkata:20260716T090000' || char(13) || char(10) ||
       'SUMMARY:Sample data: quarterly planning, made up for this page' || char(13) || char(10) ||
       'DESCRIPTION:This sample description is folded over two lines so the' || char(13) || char(10) ||
       '  report can show that it points at the line a property starts on.' || char(13) || char(10) ||
       'END:VEVENT' || char(13) || char(10) ||
       'END:VCALENDAR' || char(13) || char(10),
        13, 5, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

INSERT INTO scan_finding (profile_id, scan_id, finding_no, rule_code, line_no, tier,
                          excerpt, detail, rule_title, spec_section, spec_quote, ambiguity)
SELECT 1, r.id, 1, 'ICS-S-UID-NO-DOMAIN', 5, 3,
       'UID:sample-0001',
       'the UID carries no @ and so no domain identifier on its right-hand side',
       lr.title, lr.spec_section, lr.spec_quote, lr.ambiguity
  FROM scan_report r, lint_rule lr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND lr.profile_id = 1 AND lr.code = 'ICS-S-UID-NO-DOMAIN'
ON CONFLICT (profile_id, scan_id, finding_no) DO NOTHING;

INSERT INTO scan_finding (profile_id, scan_id, finding_no, rule_code, line_no, tier,
                          excerpt, detail, rule_title, spec_section, spec_quote, ambiguity)
SELECT 1, r.id, 2, 'ICS-T-DTSTAMP-NOT-UTC', 6, 1,
       'DTSTAMP:20260112T101500',
       'DTSTAMP is DATE-TIME, local time with no time zone; section 3.8.7.2 requires the UTC form',
       lr.title, lr.spec_section, lr.spec_quote, lr.ambiguity
  FROM scan_report r, lint_rule lr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND lr.profile_id = 1 AND lr.code = 'ICS-T-DTSTAMP-NOT-UTC'
ON CONFLICT (profile_id, scan_id, finding_no) DO NOTHING;

INSERT INTO scan_finding (profile_id, scan_id, finding_no, rule_code, line_no, tier,
                          excerpt, detail, rule_title, spec_section, spec_quote, ambiguity)
SELECT 1, r.id, 3, 'ICS-T-TZID-NO-VTIMEZONE', 7, 1,
       'DTSTART;TZID=Asia/Kolkata:20260716T093000',
       'TZID=Asia/Kolkata, and this file carries no VTIMEZONE with that TZID',
       lr.title, lr.spec_section, lr.spec_quote, lr.ambiguity
  FROM scan_report r, lint_rule lr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND lr.profile_id = 1 AND lr.code = 'ICS-T-TZID-NO-VTIMEZONE'
ON CONFLICT (profile_id, scan_id, finding_no) DO NOTHING;

INSERT INTO scan_finding (profile_id, scan_id, finding_no, rule_code, line_no, tier,
                          excerpt, detail, rule_title, spec_section, spec_quote, ambiguity)
SELECT 1, r.id, 4, 'ICS-T-DTEND-BEFORE-DTSTART', 8, 1,
       'DTEND;TZID=Asia/Kolkata:20260716T090000',
       'DTEND 20260716T090000 is before DTSTART 20260716T093000 on line 7',
       lr.title, lr.spec_section, lr.spec_quote, lr.ambiguity
  FROM scan_report r, lint_rule lr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND lr.profile_id = 1 AND lr.code = 'ICS-T-DTEND-BEFORE-DTSTART'
ON CONFLICT (profile_id, scan_id, finding_no) DO NOTHING;

INSERT INTO scan_finding (profile_id, scan_id, finding_no, rule_code, line_no, tier,
                          excerpt, detail, rule_title, spec_section, spec_quote, ambiguity)
SELECT 1, r.id, 5, 'ICS-T-TZID-NO-VTIMEZONE', 8, 1,
       'DTEND;TZID=Asia/Kolkata:20260716T090000',
       'TZID=Asia/Kolkata, and this file carries no VTIMEZONE with that TZID',
       lr.title, lr.spec_section, lr.spec_quote, lr.ambiguity
  FROM scan_report r, lint_rule lr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0001'
   AND lr.profile_id = 1 AND lr.code = 'ICS-T-TZID-NO-VTIMEZONE'
ON CONFLICT (profile_id, scan_id, finding_no) DO NOTHING;

INSERT INTO scan_report (profile_id, reference, title, filename, scan_date, source_text,
                         line_count, finding_count, source)
VALUES (1, 'DEMO-0002', 'Sample: a file that breaks nothing', 'sample-clean.ics',
        '2026-01-12',
        'BEGIN:VCALENDAR' || char(13) || char(10) ||
       'VERSION:2.0' || char(13) || char(10) ||
       'PRODID:-//Sample Org//Sample hand export//EN' || char(13) || char(10) ||
       'BEGIN:VEVENT' || char(13) || char(10) ||
       'UID:sample-0002@example.invalid' || char(13) || char(10) ||
       'DTSTAMP:20260112T101500Z' || char(13) || char(10) ||
       'DTSTART:20260716T040000Z' || char(13) || char(10) ||
       'DTEND:20260716T050000Z' || char(13) || char(10) ||
       'SUMMARY:Sample data: the same meeting written correctly' || char(13) || char(10) ||
       'END:VEVENT' || char(13) || char(10) ||
       'END:VCALENDAR' || char(13) || char(10),
        11, 0, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

INSERT INTO scan_report (profile_id, reference, title, filename, scan_date, source_text,
                         line_count, finding_count, source)
VALUES (1, 'DEMO-0003', 'Sample: a repeating event bounded twice', 'sample-recurring.ics',
        '2026-01-13',
        'BEGIN:VCALENDAR' || char(13) || char(10) ||
       'VERSION:2.0' || char(13) || char(10) ||
       'PRODID:-//Sample Org//Sample hand export//EN' || char(13) || char(10) ||
       'BEGIN:VEVENT' || char(13) || char(10) ||
       'UID:sample-0003@example.invalid' || char(13) || char(10) ||
       'DTSTAMP:20260112T101500Z' || char(13) || char(10) ||
       'DTSTART:20260701T060000Z' || char(13) || char(10) ||
       'RRULE:FREQ=WEEKLY;COUNT=10;UNTIL=20260930T060000Z' || char(13) || char(10) ||
       'SUMMARY:Sample data: a weekly review, made up for this page' || char(13) || char(10) ||
       'END:VEVENT' || char(13) || char(10) ||
       'END:VCALENDAR' || char(13) || char(10),
        11, 1, 'user')
ON CONFLICT (profile_id, reference) DO NOTHING;

INSERT INTO scan_finding (profile_id, scan_id, finding_no, rule_code, line_no, tier,
                          excerpt, detail, rule_title, spec_section, spec_quote, ambiguity)
SELECT 1, r.id, 1, 'ICS-T-UNTIL-AND-COUNT', 8, 1,
       'RRULE:FREQ=WEEKLY;COUNT=10;UNTIL=20260930T060000Z',
       'this RRULE carries both UNTIL and COUNT',
       lr.title, lr.spec_section, lr.spec_quote, lr.ambiguity
  FROM scan_report r, lint_rule lr
 WHERE r.profile_id = 1 AND r.reference = 'DEMO-0003'
   AND lr.profile_id = 1 AND lr.code = 'ICS-T-UNTIL-AND-COUNT'
ON CONFLICT (profile_id, scan_id, finding_no) DO NOTHING;
