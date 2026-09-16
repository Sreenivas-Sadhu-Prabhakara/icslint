import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:icslint_app/data/demo_api_client.dart';
import 'package:icslint_app/screens/check_screen.dart';

import '../support/harness.dart';

String ics(List<String> lines) => '${lines.join('\r\n')}\r\n';

String lfSource() => <String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//screen test//EN',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-screen@example.com',
      'DTSTAMP:20260101T090000Z',
      'DTSTART:20260714T090000Z',
      'END:VEVENT',
      'END:VCALENDAR',
    ].join('\n');

String cleanSource() => ics(<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//screen test//EN',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-screen@example.com',
      'DTSTAMP:20260101T090000Z',
      'DTSTART:20260714T090000Z',
      'DTEND:20260714T100000Z',
      'END:VEVENT',
      'END:VCALENDAR',
    ]);

Widget screen({VoidCallback? onSaved}) => harness(
      CheckScreen(
        client: DemoApiClient(),
        rulesRevision: 0,
        onReportSaved: onSaved ?? () {},
      ),
    );

void main() {
  testWidgets('it starts with an empty form and no report', (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(screen());
    expect(find.text('Check a calendar file'), findsOneWidget);
    expect(find.byKey(const Key('check-button')), findsOneWidget);
    expect(find.textContaining('findings in'), findsNothing);
  });

  testWidgets('a file with faults shows each one on its own line number',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 8000));
    await tester.pumpWidget(screen());

    await tester.enterText(find.byKey(const Key('source-field')), lfSource());
    await tester.tap(find.byKey(const Key('check-button')));
    await tester.pumpAndSettle();

    // Nine content lines with a bare line feed after each, and the last line
    // carries no terminator at all, which this app deliberately does not report.
    expect(find.textContaining('8 findings in'), findsOneWidget);
    expect(find.textContaining('ICS-W-LINE-BREAK'), findsWidgets);
    expect(find.text('line 1'), findsOneWidget);
    expect(find.text('line 8'), findsOneWidget);

    // Every finding carries its citation and the ambiguity it leaves.
    expect(find.textContaining('RFC 5545 section 3.1'), findsWidgets);
    expect(find.text('What this leaves undecided'), findsWidgets);
  });

  testWidgets('a file that breaks nothing says so rather than showing an empty '
      'list', (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(screen());

    await tester.enterText(find.byKey(const Key('source-field')), cleanSource());
    await tester.tap(find.byKey(const Key('check-button')));
    await tester.pumpAndSettle();

    expect(find.textContaining('Nothing found in'), findsOneWidget);
    expect(find.textContaining('checked against 29 active rules'),
        findsOneWidget);
  });

  testWidgets('an empty box is refused with a message on the field',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(screen());
    await tester.tap(find.byKey(const Key('check-button')));
    await tester.pumpAndSettle();
    expect(find.text('there is no file content to check'), findsWidgets);
  });

  testWidgets('a report can be kept, and the sample marker is refused',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 9000));
    var saved = 0;
    await tester.pumpWidget(screen(onSaved: () => saved++));

    await tester.enterText(find.byKey(const Key('source-field')), cleanSource());
    await tester.tap(find.byKey(const Key('check-button')));
    await tester.pumpAndSettle();

    await tester.enterText(find.byKey(const Key('reference-field')), 'DEMO-77');
    await tester.enterText(find.byKey(const Key('title-field')), 'Mine');
    await tester.tap(find.byKey(const Key('save-button')));
    await tester.pumpAndSettle();
    expect(find.textContaining('is reserved for the sample reports'),
        findsWidgets);
    expect(saved, 0);

    await tester.enterText(
        find.byKey(const Key('reference-field')), 'TEAM-2026-07');
    await tester.tap(find.byKey(const Key('save-button')));
    await tester.pumpAndSettle();
    expect(find.text('Saved as TEAM-2026-07.'), findsOneWidget);
    expect(saved, 1);
  });
}
