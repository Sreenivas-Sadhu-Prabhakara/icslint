import 'package:flutter_test/flutter_test.dart';
import 'package:icslint_app/data/reference_seed.dart';
import 'package:icslint_app/domain/evaluate.dart';
import 'package:icslint_app/domain/ics.dart';
import 'package:icslint_app/domain/models.dart';

import 'evaluate_test.dart' show hitsOf, ics, testCorpus, testSettings;

/// The Dart mirror of backend/domain/citation_test.go. These are about ONE
/// property of a finding: that the section it cites is a section that contains
/// the requirement it says was broken. The browser demonstration renders these
/// citations, so a citation that does not support the finding is published as
/// well as printed.

/// The bell character, written as a code unit so no source file here carries a
/// control character of its own.
final String bell = String.fromCharCode(0x07);

Finding? firstOf(Report report, String code) {
  for (final f in report.findings) {
    if (f.ruleCode == code) {
      return f;
    }
  }
  return null;
}

int countOf(Report report, String code) =>
    report.findings.where((Finding f) => f.ruleCode == code).length;

Rule ruleFromSeed(String code) =>
    referenceRules.firstWhere((Rule r) => r.code == code);

void main() {
  test('RFC 5545 does not forbid a second DTEND in a VEVENT', () {
    final report = evaluate(
        ics(<String>[
          'BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//x//y//EN',
          'BEGIN:VEVENT', 'UID:a@example.com', 'DTSTAMP:20260101T000000Z',
          'DTSTART:20260201T090000Z',
          'DTEND:20260201T100000Z',
          'DTEND:20260201T110000Z',
          'END:VEVENT', 'END:VCALENDAR',
        ]),
        'dup-dtend.ics',
        testCorpus(),
        testSettings);
    expect(countOf(report, RuleCodes.propertyRepeated), 0,
        reason: 'section 3.6.1 groups dtend and duration under a comment about '
            'the two appearing together, not about either appearing twice');
  });

  test('a second DUE in a VTODO is not reported either', () {
    final report = evaluate(
        ics(<String>[
          'BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//x//y//EN',
          'BEGIN:VTODO', 'UID:a@example.com', 'DTSTAMP:20260101T000000Z',
          'DUE:20260201T090000Z',
          'DUE:20260201T100000Z',
          'END:VTODO', 'END:VCALENDAR',
        ]),
        'dup-due.ics',
        testCorpus(),
        testSettings);
    expect(countOf(report, RuleCodes.propertyRepeated), 0);
  });

  test('a second DTEND in a VFREEBUSY is still reported, from section 3.6.4',
      () {
    final report = evaluate(
        ics(<String>[
          'BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//x//y//EN',
          'BEGIN:VFREEBUSY', 'UID:a@example.com', 'DTSTAMP:20260101T000000Z',
          'DTEND:20260201T090000Z',
          'DTEND:20260201T100000Z',
          'END:VFREEBUSY', 'END:VCALENDAR',
        ]),
        'fb.ics',
        testCorpus(),
        testSettings);
    final f = firstOf(report, RuleCodes.propertyRepeated);
    expect(f, isNotNull, reason: hitsOf(report).toString());
    expect(f!.specSection, '3.6.4');
  });

  test('a repeated property cites its own component definition', () {
    final report = evaluate(
        ics(<String>[
          'BEGIN:VCALENDAR', 'VERSION:2.0',
          'PRODID:-//x//y//EN',
          'PRODID:-//a//b//EN',
          'BEGIN:VTIMEZONE',
          'TZID:Europe/London',
          'TZID:Europe/Paris',
          'BEGIN:STANDARD', 'DTSTART:19701025T020000',
          'TZOFFSETFROM:+0100', 'TZOFFSETTO:+0000', 'END:STANDARD',
          'END:VTIMEZONE', 'END:VCALENDAR',
        ]),
        'dup2.ics',
        testCorpus(),
        testSettings);
    final repeats = report.findings
        .where((Finding f) => f.ruleCode == RuleCodes.propertyRepeated)
        .toList();
    expect(repeats.length, 2, reason: hitsOf(report).toString());
    final prodid = repeats.firstWhere((Finding f) => f.line == 4);
    final tzid = repeats.firstWhere((Finding f) => f.line == 7);
    expect(prodid.specSection, '3.6',
        reason: "VCALENDAR's own properties are defined in 3.6, calprops; "
            '3.6.1 is the Event Component and does not mention PRODID');
    expect(tzid.specSection, '3.6.5');
    expect(tzid.specQuote, contains("'tzid' is REQUIRED"));
  });

  test('a repeated property in a VTODO cites section 3.6.2', () {
    final report = evaluate(
        ics(<String>[
          'BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//x//y//EN',
          'BEGIN:VTODO', 'UID:a@example.com', 'DTSTAMP:20260101T000000Z',
          'SUMMARY:one',
          'SUMMARY:two',
          'END:VTODO', 'END:VCALENDAR',
        ]),
        'vt.ics',
        testCorpus(),
        testSettings);
    final f = firstOf(report, RuleCodes.propertyRepeated);
    expect(f, isNotNull, reason: hitsOf(report).toString());
    expect(f!.specSection, '3.6.2');
  });

  test('an impossible hour cites 3.3.12, not the DATE definition', () {
    final report = evaluate(
        ics(<String>[
          'BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//x//y//EN',
          'BEGIN:VEVENT', 'UID:a@example.com', 'DTSTAMP:20260101T000000Z',
          'DTSTART:20260201T250000Z',
          'END:VEVENT', 'END:VCALENDAR',
        ]),
        'badhour.ics',
        testCorpus(),
        testSettings);
    final f = firstOf(report, RuleCodes.valueNotADate);
    expect(f, isNotNull, reason: hitsOf(report).toString());
    expect(f!.specSection, '3.3.12');
    expect(f.specQuote, contains('time-hour'));
    expect(f.detail, isNot(contains('not a date on any calendar')),
        reason: '20260201 IS a date on the calendar; the hour is the fault');
  });

  test('an impossible date cites 3.3.4 and a bad shape cites 3.3.5', () {
    final report = evaluate(
        ics(<String>[
          'BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//x//y//EN',
          'BEGIN:VEVENT', 'UID:a@example.com', 'DTSTAMP:20260101T000000Z',
          'DTSTART:20261301T090000Z',
          'DTEND:2026xx01',
          'END:VEVENT', 'END:VCALENDAR',
        ]),
        'baddate.ics',
        testCorpus(),
        testSettings);
    final values = report.findings
        .where((Finding f) => f.ruleCode == RuleCodes.valueNotADate)
        .toList();
    expect(values.length, 2, reason: hitsOf(report).toString());
    expect(values.firstWhere((Finding f) => f.line == 7).specSection, '3.3.4');
    expect(values.firstWhere((Finding f) => f.line == 8).specSection, '3.3.5');
  });

  test('a control character inside a fold is anchored to its own line', () {
    final report = evaluate(
        ics(<String>[
          'BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//x//y//EN',
          'BEGIN:VEVENT', 'UID:a@example.com', 'DTSTAMP:20260101T000000Z',
          'DTSTART:20260201T090000Z',
          'DESCRIPTION:first part here',
          ' second part${bell}with a bell',
          'END:VEVENT', 'END:VCALENDAR',
        ]),
        'fold.ics',
        testCorpus(),
        testSettings);
    final f = firstOf(report, RuleCodes.controlChar);
    expect(f, isNotNull, reason: hitsOf(report).toString());
    expect(f!.line, 9,
        reason: 'line 8 is "DESCRIPTION:first part here" and carries no '
            'control character');
    expect(f.excerpt, contains(bell),
        reason: 'the excerpt must contain the character the finding reports');
  });

  test('a bad name split across a fold is anchored where the bad byte is', () {
    final report = evaluate(
        ics(<String>[
          'BEGIN:VCALENDAR', 'VERSION:2.0', 'PRODID:-//x//y//EN',
          'BEGIN:VEVENT', 'UID:a@example.com', 'DTSTAMP:20260101T000000Z',
          'DTSTART:20260201T090000Z',
          'X-FO',
          ' O@BAR:value',
          'END:VEVENT', 'END:VCALENDAR',
        ]),
        'foldname.ics',
        testCorpus(),
        testSettings);
    final f = firstOf(report, RuleCodes.badName);
    expect(f, isNotNull, reason: hitsOf(report).toString());
    expect(f!.line, 9);
    expect(f.excerpt, contains('@'));
  });

  test('an unfolded property answers its own line for every offset', () {
    final doc = parseIcs(ics(<String>[
      'BEGIN:VCALENDAR', 'SUMMARY:one line', 'END:VCALENDAR',
    ]));
    final p = doc.props.firstWhere((IcsProperty p) => p.name == 'SUMMARY');
    for (var i = -1; i <= p.raw.length + 1; i++) {
      expect(p.lineAt(i), 2, reason: 'lineAt($i)');
    }
  });

  test('the shipped corpus cites 3.2.19 for TZID, which covers DATE too', () {
    final r = ruleFromSeed('ICS-T-TZID-ON-UTC');
    expect(r.specSection, '3.2.19');
    expect(r.specQuote, contains('DATE properties'));
    expect(r.specQuote, contains('specified in UTC'));
  });

  test('the shipped corpus cites 3.8.5.3 for a repeated RRULE', () {
    final r = ruleFromSeed('ICS-S-RRULE-REPEATED');
    expect(r.specSection, '3.8.5.3');
    for (final name in <String>['VEVENT', 'VTODO', 'VJOURNAL']) {
      expect(r.specQuote, contains(name));
    }
    expect(r.specQuote, contains('SHOULD NOT be specified more than once'));
  });

  test('the read limit is one the save limit can honour', () {
    expect(defaultMaxFileBytes, lessThanOrEqualTo(maxSourceChars));
    final seeded = referenceSettings
        .firstWhere((Setting s) => s.key == settingMaxFileBytes);
    expect(seeded.valueInt, lessThanOrEqualTo(maxSourceChars),
        reason: 'a file the app offers to read has to be one it can save');
  });
}
