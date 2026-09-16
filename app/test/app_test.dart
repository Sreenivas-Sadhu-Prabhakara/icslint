import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:icslint_app/data/demo_api_client.dart';
import 'package:icslint_app/main.dart';

import 'support/harness.dart';

/// The whole app, started the way the published page starts it.
void main() {
  testWidgets('it opens on the check screen and the three tabs are reachable',
      (tester) async {
    useTallSurface(tester, size: const Size(1200, 6000));
    await tester.pumpWidget(IcsLintApp(client: DemoApiClient()));
    await tester.pumpAndSettle();

    expect(find.text('Check a calendar file'), findsOneWidget);

    await tester.tap(find.text('Rule book'));
    await tester.pumpAndSettle();
    expect(find.text('The rule book'), findsOneWidget);

    await tester.tap(find.text('Saved reports'));
    await tester.pumpAndSettle();
    expect(find.text('Saved reports'), findsWidgets);

    await tester.tap(find.text('Check a file'));
    await tester.pumpAndSettle();
    expect(find.text('Check a calendar file'), findsOneWidget);
  });

  testWidgets('it renders in the dark palette too', (tester) async {
    useTallSurface(tester, size: const Size(1200, 6000));
    tester.platformDispatcher.platformBrightnessTestValue = Brightness.dark;
    addTearDown(tester.platformDispatcher.clearPlatformBrightnessTestValue);

    await tester.pumpWidget(IcsLintApp(client: DemoApiClient()));
    await tester.pumpAndSettle();
    expect(find.text('Check a calendar file'), findsOneWidget);
  });

  testWidgets('editing a rule clears a report that was produced under the old '
      'ones', (tester) async {
    // A report left on screen after the rules changed is a report this app
    // would no longer produce, sitting where a reader will read it as current.
    useTallSurface(tester, size: const Size(1200, 9000));
    await tester.pumpWidget(IcsLintApp(client: DemoApiClient()));
    await tester.pumpAndSettle();

    await tester.enterText(
      find.byKey(const Key('source-field')),
      'BEGIN:VCALENDAR\nVERSION:2.0\nEND:VCALENDAR\n',
    );
    await tester.tap(find.byKey(const Key('check-button')));
    await tester.pumpAndSettle();
    expect(find.textContaining('findings in'), findsOneWidget);

    await tester.tap(find.text('Rule book'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('active-ICS-W-LINE-BREAK')));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Check a file'));
    await tester.pumpAndSettle();
    expect(find.textContaining('findings in'), findsNothing);
  });
}
