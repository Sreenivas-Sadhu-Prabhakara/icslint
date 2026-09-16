import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:icslint_app/data/demo_api_client.dart';
import 'package:icslint_app/domain/models.dart';
import 'package:icslint_app/screens/reports_screen.dart';
import 'package:icslint_app/widgets/provenance_chip.dart';

import '../support/harness.dart';

void main() {
  testWidgets('the sample banner is up while sample reports are on screen',
      (tester) async {
    useTallSurface(tester);
    await tester.pumpWidget(harness(
      ReportsScreen(client: DemoApiClient(), reportsRevision: 0),
    ));
    await tester.pumpAndSettle();

    expect(find.text(SampleDataBanner.message), findsOneWidget);
    expect(find.text('Saved reports'), findsOneWidget);
    expect(find.byKey(const Key('scan-${sampleReferencePrefix}0001')),
        findsOneWidget);
    expect(find.textContaining('made up'), findsWidgets);
  });

  testWidgets('opening a report shows its findings and the file it was made '
      'from, numbered the same way', (tester) async {
    useTallSurface(tester, size: const Size(1400, 12000));
    await tester.pumpWidget(harness(
      ReportsScreen(client: DemoApiClient(), reportsRevision: 0),
    ));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('scan-${sampleReferencePrefix}0001')));
    await tester.pumpAndSettle();

    expect(find.text('${sampleReferencePrefix}0001'), findsOneWidget);
    expect(find.text('The file, as it was saved'), findsOneWidget);
    // The invitation sample breaks five rules, two of them on line 8.
    expect(find.textContaining('5 findings'), findsWidgets);
    expect(find.text('line 8'), findsNWidgets(2));
    expect(find.textContaining('RFC 5545 section'), findsWidgets);
  });

  testWidgets('a report of a file that breaks nothing says so', (tester) async {
    useTallSurface(tester, size: const Size(1400, 12000));
    await tester.pumpWidget(harness(
      ReportsScreen(client: DemoApiClient(), reportsRevision: 0),
    ));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(const Key('scan-${sampleReferencePrefix}0002')));
    await tester.pumpAndSettle();

    expect(
      find.textContaining('broke none of the rules that were in use'),
      findsOneWidget,
    );
  });
}
