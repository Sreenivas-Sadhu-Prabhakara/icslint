import 'package:flutter_test/flutter_test.dart';
import 'package:icslint_app/domain/evaluate.dart';
import 'package:icslint_app/domain/ics.dart';
import 'package:icslint_app/domain/models.dart';

/// The Dart checker, tested against the same hand-written fixtures as the Go
/// one in backend/domain/fixtures_test.go, asserting the same rule codes on the
/// same line numbers.
///
/// This is the parity that matters: the browser demonstration has no Go binary
/// behind it, so if these two ever disagreed the page would be saying something
/// about a file that the product does not say.

String ics(List<String> lines) => '${lines.join('\r\n')}\r\n';

String validFile() => ics(<String>[
      /* 1 */ 'BEGIN:VCALENDAR',
      /* 2 */ 'VERSION:2.0',
      /* 3 */ 'PRODID:-//example//icslint fixture//EN',
      /* 4 */ 'BEGIN:VEVENT',
      /* 5 */ 'UID:20260101T090000Z-1@example.com',
      /* 6 */ 'DTSTAMP:20260101T090000Z',
      /* 7 */ 'DTSTART:20260714T090000Z',
      /* 8 */ 'DTEND:20260714T100000Z',
      /* 9 */ 'SUMMARY:Quarterly review',
      /* 10 */ 'END:VEVENT',
      /* 11 */ 'END:VCALENDAR',
    ]);

String timeZoneFile() => ics(<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//icslint fixture//EN',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-2@example.com',
      'DTSTAMP:20260101T090000Z',
      'DTSTART;TZID=Asia/Kolkata:20260714T090000',
      'DTEND;TZID=Asia/Kolkata:20260714T083000',
      'END:VEVENT',
      'END:VCALENDAR',
    ]);

String tzidOnUTCFile() => ics(<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//icslint fixture//EN',
      'BEGIN:VTIMEZONE',
      'TZID:Asia/Kolkata',
      'BEGIN:STANDARD',
      'DTSTART:19700101T000000',
      'TZOFFSETFROM:+0530',
      'TZOFFSETTO:+0530',
      'TZNAME:IST',
      'END:STANDARD',
      'END:VTIMEZONE',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-3@example.com',
      'DTSTAMP:20260101T090000Z',
      'DTSTART;TZID=Asia/Kolkata:20260714T090000Z',
      'DURATION:PT1H',
      'END:VEVENT',
      'END:VCALENDAR',
    ]);

String brokenFile() => ics(<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'BEGIN:VEVENT',
      'UID:no-domain-here',
      'DTSTAMP:20260101T090000',
      'DTSTART;TZID=Europe/Paris:20260714',
      'DTEND:20260714T100000',
      'RRULE:FREQ=WEEKLY;COUNT=5;UNTIL=20260801T000000',
      'END:VCALENDAR',
    ]);

String foldedFile() => ics(<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//icslint fixture//EN',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-6@example.com',
      'DTSTAMP:20260101T090000Z',
      'DESCRIPTION:This description is folded across three lines so that',
      ' the anchor for the property after it is still counted from the',
      ' physical line it is written on.',
      'DTSTART:20260714T090000',
      'DTEND:20260714T100000',
      'END:VEVENT',
      'END:VCALENDAR',
    ]);

String lfFile() => '${<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//icslint fixture//EN',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-7@example.com',
      'DTSTAMP:20260101T090000Z',
      'DTSTART:20260714T090000Z',
      'END:VEVENT',
      'END:VCALENDAR',
    ].join('\n')}\n';

String malformedLinesFile() => ics(<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//icslint fixture//EN',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-8@example.com',
      'DTSTAMP:20260101T090000Z',
      'DTSTART:20260714T090000Z',
      'X BAD NAME:a value',
      'THISLINEHASNOCOLON',
      'ORGANIZER;CN=Ja"ne Doe:mailto:jane@example.com',
      'SUMMARY:a bellhere',
      'END:VEVENT',
      'END:VCALENDAR',
    ]);

String missingPropertiesFile() => ics(<String>[
      'BEGIN:VCALENDAR',
      'PRODID:-//example//icslint fixture//EN',
      'BEGIN:VEVENT',
      'SUMMARY:First summary',
      'SUMMARY:Second summary',
      'END:VEVENT',
      'END:VCALENDAR',
    ]);

String badValueFile() => ics(<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//icslint fixture//EN',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-a@example.com',
      'DTSTAMP:20260101T090000Z',
      'DTSTART:20260714T090000-0500',
      'DTEND:20261301T100000Z',
      'END:VEVENT',
      'END:VCALENDAR',
    ]);

String recurrenceFile() => ics(<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//icslint fixture//EN',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-b@example.com',
      'DTSTAMP:20260101T090000Z',
      'DTSTART:20260714T090000Z',
      'RRULE:FREQ=WEEKLY;UNTIL=20261231T235900',
      'RRULE:FREQ=MONTHLY;COUNT=3',
      'END:VEVENT',
      'END:VCALENDAR',
    ]);

/// The convention backend/domain/codes.go documents: the letter after ICS- says
/// which tier the shipped corpus puts the rule in.
Tier tierForCode(String code) {
  if (code.startsWith('ICS-W-')) {
    return Tier.wellFormed;
  }
  if (code.startsWith('ICS-M-')) {
    return Tier.must;
  }
  if (code.startsWith('ICS-T-')) {
    return Tier.timeShift;
  }
  return Tier.should;
}

Map<String, Rule> testCorpus() => <String, Rule>{
      for (final code in RuleCodes.all)
        code: Rule(
          code: code,
          title: 'requirement for $code',
          tier: tierForCode(code),
          specSection: '3.1',
          specQuote: 'quoted sentence for $code',
          ambiguity: 'what is left undecided by $code',
          active: true,
          source: Source.seed,
        ),
    };

const LintSettings testSettings = LintSettings();

List<String> hitsOf(Report report) => <String>[
      for (final f in report.findings) '${f.line} ${f.ruleCode}',
    ];

void main() {
  test('a file that breaks nothing produces no finding', () {
    final report = evaluate(validFile(), 'clean.ics', testCorpus(), testSettings);
    expect(hitsOf(report), isEmpty);
    expect(report.clean, isTrue);
    expect(report.lineCount, 11);
    expect(report.rulesConsidered, RuleCodes.all.length);
  });

  test('local times under a zone the file never defines', () {
    final report =
        evaluate(timeZoneFile(), 'zones.ics', testCorpus(), testSettings);
    expect(hitsOf(report), <String>[
      '7 ${RuleCodes.tzidNoVTimezone}',
      '8 ${RuleCodes.dtEndBeforeStart}',
      '8 ${RuleCodes.tzidNoVTimezone}',
    ]);
  });

  test('TZID on a value already in UTC, and no false floating-time finding '
      'inside the zone definition', () {
    final report =
        evaluate(tzidOnUTCFile(), 'utc.ics', testCorpus(), testSettings);
    expect(hitsOf(report), <String>['16 ${RuleCodes.tzidOnUTC}']);
  });

  test('many faults at once', () {
    final report =
        evaluate(brokenFile(), 'broken.ics', testCorpus(), testSettings);
    expect(hitsOf(report), <String>[
      '1 ${RuleCodes.prodIdMissing}',
      '1 ${RuleCodes.unclosed}',
      '3 ${RuleCodes.unclosed}',
      '4 ${RuleCodes.uidNoDomain}',
      '5 ${RuleCodes.dtStampNotUTC}',
      '6 ${RuleCodes.tzidNoVTimezone}',
      '6 ${RuleCodes.tzidOnUTC}',
      '7 ${RuleCodes.floatingTime}',
      '7 ${RuleCodes.dtEndTypeMismatch}',
      '8 ${RuleCodes.untilAndCount}',
      '8 ${RuleCodes.untilTypeMismatch}',
      '9 ${RuleCodes.unclosed}',
    ]);
  });

  test('a folded property does not shift the lines below it', () {
    final report =
        evaluate(foldedFile(), 'folded.ics', testCorpus(), testSettings);
    expect(hitsOf(report), <String>[
      '10 ${RuleCodes.floatingTime}',
      '11 ${RuleCodes.floatingTime}',
    ]);
  });

  test('every bare line feed is reported', () {
    final report = evaluate(lfFile(), 'lf.ics', testCorpus(), testSettings);
    expect(
      hitsOf(report),
      <String>[for (var i = 1; i <= 9; i++) '$i ${RuleCodes.lineBreak}'],
    );
  });

  test('four ways one content line fails to be one', () {
    final report = evaluate(
        malformedLinesFile(), 'malformed.ics', testCorpus(), testSettings);
    expect(hitsOf(report), <String>[
      '8 ${RuleCodes.badName}',
      '9 ${RuleCodes.noSeparator}',
      '10 ${RuleCodes.paramDQuote}',
      '11 ${RuleCodes.controlChar}',
    ]);
  });

  test('required and repeated properties', () {
    final report = evaluate(
        missingPropertiesFile(), 'missing.ics', testCorpus(), testSettings);
    expect(hitsOf(report), <String>[
      '1 ${RuleCodes.versionMissing}',
      '3 ${RuleCodes.dtStampMissing}',
      '3 ${RuleCodes.uidMissing}',
      '3 ${RuleCodes.dtStartMissing}',
      '5 ${RuleCodes.propertyRepeated}',
    ]);
  });

  test('values in a form the specification does not define', () {
    final report =
        evaluate(badValueFile(), 'values.ics', testCorpus(), testSettings);
    expect(hitsOf(report), <String>[
      '7 ${RuleCodes.utcOffset}',
      '8 ${RuleCodes.valueNotADate}',
    ]);
  });

  test('recurrence bounds', () {
    final report = evaluate(
        recurrenceFile(), 'recurrence.ics', testCorpus(), testSettings);
    expect(hitsOf(report), <String>[
      '8 ${RuleCodes.untilNotUTC}',
      '9 ${RuleCodes.rruleRepeated}',
    ]);
  });

  test('both sides of the 75-octet boundary', () {
    final exactly75 = 'SUMMARY:${'x' * (75 - 'SUMMARY:'.length)}';
    final tooLong = 'LOCATION:${'y' * (76 - 'LOCATION:'.length)}';
    final src = ics(<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//icslint fixture//EN',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-c@example.com',
      'DTSTAMP:20260101T090000Z',
      'DTSTART:20260714T090000Z',
      exactly75,
      tooLong,
      'END:VEVENT',
      'END:VCALENDAR',
    ]);
    final report = evaluate(src, 'long.ics', testCorpus(), testSettings);
    expect(hitsOf(report), <String>['9 ${RuleCodes.lineTooLong}']);
  });

  test('the octet count is bytes, not characters', () {
    final src = ics(<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//icslint fixture//EN',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-d@example.com',
      'DTSTAMP:20260101T090000Z',
      'DTSTART:20260714T090000Z',
      'SUMMARY:${'क' * 40}',
      'END:VEVENT',
      'END:VCALENDAR',
    ]);
    final report = evaluate(src, 'devanagari.ics', testCorpus(), testSettings);
    expect(hitsOf(report), <String>['8 ${RuleCodes.lineTooLong}']);
  });

  test('a retired rule produces no finding', () {
    final corpus = testCorpus();
    corpus[RuleCodes.lineBreak] =
        corpus[RuleCodes.lineBreak]!.copyWith(active: false);
    final report = evaluate(lfFile(), 'lf.ics', corpus, testSettings);
    expect(hitsOf(report), isEmpty);
    expect(report.rulesConsidered, RuleCodes.all.length - 1);
  });

  test('an empty corpus produces no finding, however broken the file', () {
    final report =
        evaluate(brokenFile(), 'broken.ics', <String, Rule>{}, testSettings);
    expect(hitsOf(report), isEmpty);
    expect(report.rulesConsidered, 0);
  });

  test('the tier comes from the corpus row, not from the code', () {
    final corpus = <String, Rule>{
      RuleCodes.lineBreak: const Rule(
        code: RuleCodes.lineBreak,
        title: 'line breaks are CRLF',
        tier: Tier.should,
        specSection: '3.1',
        specQuote: 'q',
        ambiguity: 'a',
        active: true,
        source: Source.user,
      ),
    };
    final report = evaluate(lfFile(), 'lf.ics', corpus, testSettings);
    expect(report.countAtTier(Tier.should), 9);
    expect(report.countAtTier(Tier.wellFormed), 0);
    expect(report.findings.first.ruleTitle, 'line breaks are CRLF');
  });

  test('an empty file is reported as empty, not as clean', () {
    final report = evaluate('', 'empty.ics', testCorpus(), testSettings);
    expect(hitsOf(report), <String>['1 ${RuleCodes.notVCalendar}']);
    expect(report.clean, isFalse);
    expect(report.findings.first.detail, contains('no content line'));
  });

  test('a file over the size limit is not reported as clean', () {
    const settings = LintSettings(maxFileBytes: 20);
    final report = evaluate(validFile(), 'big.ics', testCorpus(), settings);
    expect(report.tooLarge, isTrue);
    expect(report.clean, isFalse);
    expect(report.findingCount, 0);
    expect(report.lineCount, 0);
    expect(report.limitBytes, 20);
    expect(report.sizeBytes, utf8Length(validFile()));
  });

  test('both sides of the findings cap', () {
    var report =
        evaluate(lfFile(), 'lf.ics', testCorpus(), const LintSettings(maxFindings: 9));
    expect(report.truncated, isFalse);
    expect(report.findingCount, 9);

    report = evaluate(
        lfFile(), 'lf.ics', testCorpus(), const LintSettings(maxFindings: 4));
    expect(report.truncated, isTrue);
    expect(report.truncatedAt, 4);
    expect(report.findingCount, 4);
    expect(report.countAtTier(Tier.wellFormed), 4);
  });

  test('a long excerpt is cut at the setting and says so', () {
    final tooLong = 'LOCATION:${'y' * 200}';
    final src = ics(<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//icslint fixture//EN',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-e@example.com',
      'DTSTAMP:20260101T090000Z',
      'DTSTART:20260714T090000Z',
      tooLong,
      'END:VEVENT',
      'END:VCALENDAR',
    ]);
    final report = evaluate(
        src, 'long.ics', testCorpus(), const LintSettings(excerptChars: 20));
    expect(report.findings, hasLength(1));
    expect(report.findings.first.excerpt, endsWith('…'));
    expect(report.findings.first.excerpt.runes.length, 21);
  });

  test('the report is the same every time', () {
    final first = hitsOf(
        evaluate(brokenFile(), 'broken.ics', testCorpus(), testSettings));
    for (var i = 0; i < 20; i++) {
      expect(
        hitsOf(evaluate(brokenFile(), 'broken.ics', testCorpus(), testSettings)),
        first,
      );
    }
  });
}
