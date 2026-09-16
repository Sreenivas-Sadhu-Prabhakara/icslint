import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:icslint_app/data/demo_api_client.dart';
import 'package:icslint_app/domain/evaluate.dart';
import 'package:icslint_app/screens/rule_book_screen.dart';
import 'package:icslint_app/widgets/provenance_chip.dart';

import '../support/harness.dart';

void main() {
  testWidgets('every rule shows its citation, its ambiguity and its provenance',
      (tester) async {
    useTallSurface(tester, size: const Size(1400, 30000));
    final client = DemoApiClient();
    await tester.pumpWidget(harness(
      RuleBookScreen(client: client, onChanged: () {}),
    ));
    await tester.pumpAndSettle();

    expect(find.text('The rule book'), findsOneWidget);
    expect(find.textContaining('${RuleCodes.all.length} rules'), findsOneWidget);

    // A freshly started copy carries no edits, so every chip says so.
    expect(find.text(ProvenanceChip.defaultLabel), findsWidgets);
    expect(find.text(ProvenanceChip.ownLabel), findsNothing);

    expect(find.byKey(Key('rule-${RuleCodes.lineBreak}')), findsOneWidget);
    expect(find.textContaining('RFC 5545 section 3.1'), findsWidgets);
    expect(find.text('What a file breaking it leaves undecided'), findsWidgets);
  });

  testWidgets('changing a severity marks the rule as the reader own judgement',
      (tester) async {
    useTallSurface(tester, size: const Size(1400, 30000));
    final client = DemoApiClient();
    var changed = 0;
    await tester.pumpWidget(harness(
      RuleBookScreen(client: client, onChanged: () => changed++),
    ));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(Key('tier-${RuleCodes.lineBreak}')));
    await tester.pumpAndSettle();
    await tester.tap(find.text('should — SHOULD').last);
    await tester.pumpAndSettle();

    expect(changed, greaterThan(0));
    expect(find.text(ProvenanceChip.ownLabel), findsOneWidget);

    final rules = await client.listRules(includeRetired: true);
    final edited = rules.firstWhere((r) => r.code == RuleCodes.lineBreak);
    expect(edited.tier.value, 3);
    expect(edited.isDefault, isFalse);
  });

  testWidgets('a rule can be retired, and the card says so', (tester) async {
    useTallSurface(tester, size: const Size(1400, 30000));
    final client = DemoApiClient();
    await tester.pumpWidget(harness(
      RuleBookScreen(client: client, onChanged: () {}),
    ));
    await tester.pumpAndSettle();

    await tester.tap(find.byKey(Key('active-${RuleCodes.lineBreak}')));
    await tester.pumpAndSettle();

    expect(find.text('retired'), findsOneWidget);
    final active = await client.listRules();
    expect(active.where((r) => r.code == RuleCodes.lineBreak), isEmpty);
  });

  testWidgets('the three settings are labelled as uncited defaults',
      (tester) async {
    useTallSurface(tester, size: const Size(1400, 30000));
    await tester.pumpWidget(harness(
      RuleBookScreen(client: DemoApiClient(), onChanged: () {}),
    ));
    await tester.pumpAndSettle();

    expect(find.text('Settings'), findsOneWidget);
    expect(find.text('Editable default, uncited.'), findsNWidgets(3));
    expect(find.textContaining('not drawn from RFC 5545'), findsOneWidget);
  });
}
