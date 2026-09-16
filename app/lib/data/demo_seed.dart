// The sample files the browser demonstration carries.
//
// They are the same three files as db/seed/demo.sql, and
// test/data/seed_parity_test.dart reads that file and asserts the findings this
// app's Dart checker produces for them are the same rule codes on the same lines
// as the ones the Go checker produced when the seed was written.
//
// Every one of them is self-evidently made up: the references start with DEMO-
// and the summaries say so.
//
// Do not hand-edit.
library;

/// One sample file and what it was saved as.
class DemoSample {
  const DemoSample({
    required this.reference,
    required this.title,
    required this.filename,
    required this.scanDate,
    required this.lines,
  });

  final String reference;
  final String title;
  final String filename;
  final String scanDate;

  /// The file, one content line per entry. They are joined with CRLF so the
  /// terminators the checker reports on are in the data.
  final List<String> lines;

  String get source => '${lines.join('\r\n')}\r\n';
}

/// The three sample files, in the order the demo seed writes them.
const List<DemoSample> demoSamples = <DemoSample>[
  DemoSample(
    reference: 'DEMO-0001',
    title: 'Sample: an invitation typed out by hand',
    filename: 'sample-invitation.ics',
    scanDate: '2026-01-12',
    lines: <String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//Sample Org//Sample hand export//EN',
      'BEGIN:VEVENT',
      'UID:sample-0001',
      'DTSTAMP:20260112T101500',
      'DTSTART;TZID=Asia/Kolkata:20260716T093000',
      'DTEND;TZID=Asia/Kolkata:20260716T090000',
      'SUMMARY:Sample data: quarterly planning, made up for this page',
      'DESCRIPTION:This sample description is folded over two lines so the',
      '  report can show that it points at the line a property starts on.',
      'END:VEVENT',
      'END:VCALENDAR',
    ],
  ),
  DemoSample(
    reference: 'DEMO-0002',
    title: 'Sample: a file that breaks nothing',
    filename: 'sample-clean.ics',
    scanDate: '2026-01-12',
    lines: <String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//Sample Org//Sample hand export//EN',
      'BEGIN:VEVENT',
      'UID:sample-0002@example.invalid',
      'DTSTAMP:20260112T101500Z',
      'DTSTART:20260716T040000Z',
      'DTEND:20260716T050000Z',
      'SUMMARY:Sample data: the same meeting written correctly',
      'END:VEVENT',
      'END:VCALENDAR',
    ],
  ),
  DemoSample(
    reference: 'DEMO-0003',
    title: 'Sample: a repeating event bounded twice',
    filename: 'sample-recurring.ics',
    scanDate: '2026-01-13',
    lines: <String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//Sample Org//Sample hand export//EN',
      'BEGIN:VEVENT',
      'UID:sample-0003@example.invalid',
      'DTSTAMP:20260112T101500Z',
      'DTSTART:20260701T060000Z',
      'RRULE:FREQ=WEEKLY;COUNT=10;UNTIL=20260930T060000Z',
      'SUMMARY:Sample data: a weekly review, made up for this page',
      'END:VEVENT',
      'END:VCALENDAR',
    ],
  ),
];
