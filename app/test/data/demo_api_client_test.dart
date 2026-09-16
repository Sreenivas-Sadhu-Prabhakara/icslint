import 'package:flutter_test/flutter_test.dart';
import 'package:icslint_app/data/api_client.dart';
import 'package:icslint_app/data/demo_api_client.dart';
import 'package:icslint_app/data/demo_seed.dart';
import 'package:icslint_app/domain/evaluate.dart';
import 'package:icslint_app/domain/models.dart';

/// The demonstration's service is not a mock. It runs the real rules over the
/// real bytes, and it enforces the same refusals the Go service does, so the
/// page cannot be made to say something the product would not.

String ics(List<String> lines) => '${lines.join('\r\n')}\r\n';

String cleanSource() => ics(<String>[
      'BEGIN:VCALENDAR',
      'VERSION:2.0',
      'PRODID:-//example//demo test//EN',
      'BEGIN:VEVENT',
      'UID:20260101T090000Z-demo@example.com',
      'DTSTAMP:20260101T090000Z',
      'DTSTART:20260714T090000Z',
      'DTEND:20260714T100000Z',
      'END:VEVENT',
      'END:VCALENDAR',
    ]);

String lfSource() => cleanSource().replaceAll('\r\n', '\n');

void main() {
  test('it starts with the shipped corpus, every rule marked as shipped', () async {
    final client = DemoApiClient();
    final rules = await client.listRules(includeRetired: true);
    expect(rules, hasLength(RuleCodes.all.length));
    for (final rule in rules) {
      expect(rule.source, Source.seed, reason: rule.code);
      expect(rule.isDefault, isTrue, reason: rule.code);
    }
  });

  test('it starts with the sample reports, and says they are samples', () async {
    final client = DemoApiClient();
    final scans = await client.listScans();
    expect(scans, hasLength(demoSamples.length));
    for (final scan in scans) {
      expect(scan.isSample, isTrue, reason: scan.reference);
    }
    expect(client.hasSampleData, isTrue);
  });

  test('checking a file returns findings anchored to lines', () async {
    final client = DemoApiClient();
    final report = await client.check(filename: 'lf.ics', source: lfSource());
    expect(report.findingCount, 10);
    expect(report.clean, isFalse);
    for (var i = 0; i < report.findings.length; i++) {
      expect(report.findings[i].line, i + 1);
      expect(report.findings[i].ruleCode, RuleCodes.lineBreak);
      expect(report.findings[i].specReference, startsWith('RFC 5545 section '));
    }
  });

  test('a file that breaks nothing comes back clean', () async {
    final client = DemoApiClient();
    final report =
        await client.check(filename: 'clean.ics', source: cleanSource());
    expect(report.clean, isTrue);
    expect(report.findingCount, 0);
    expect(report.rulesConsidered, RuleCodes.all.length);
  });

  test('retiring a rule stops the findings it explained', () async {
    final client = DemoApiClient();
    final before =
        await client.check(filename: 'lf.ics', source: lfSource());
    expect(before.findingCount, greaterThan(0));

    await client.setRuleActive(RuleCodes.lineBreak, active: false);
    final after = await client.check(filename: 'lf.ics', source: lfSource());
    expect(after.findingCount, 0);
    expect(after.rulesConsidered, before.rulesConsidered - 1);
  });

  test('a write marks the row as the reader own judgement, permanently', () async {
    final client = DemoApiClient();
    final rules = await client.listRules();
    final target = rules.first;

    final updated = await client.updateRule(
      target.code,
      RuleUpdate(
        title: target.title,
        tier: Tier.should,
        specSection: target.specSection,
        specQuote: target.specQuote,
        ambiguity: target.ambiguity,
      ),
    );
    expect(updated.source, Source.user);
    expect(updated.isDefault, isFalse);
    expect(updated.tier, Tier.should);

    // And nothing puts it back: switching the rule off and on again is still a
    // write, and the row stays the reader's.
    final off = await client.setRuleActive(target.code, active: false);
    final on = await client.setRuleActive(target.code, active: true);
    expect(off.source, Source.user);
    expect(on.source, Source.user);
    expect(on.tier, Tier.should);
  });

  test('a tier outside the four-way scale is refused by name', () async {
    final client = DemoApiClient();
    final rules = await client.listRules();
    try {
      await client.updateRule(
        rules.first.code,
        RuleUpdate(
          title: 'x',
          tier: const Tier(9),
          specSection: '3.1',
          specQuote: 'q',
          ambiguity: 'a',
        ),
      );
      fail('tier 9 was accepted');
    } on ApiException catch (e) {
      expect(e.statusCode, 400);
      expect(e.forField('tier'), isNotNull);
    }
  });

  test('the sample marker is reserved for the sample reports', () async {
    final client = DemoApiClient();
    try {
      await client.createScan(ScanDraft(
        reference: '${sampleReferencePrefix}9999',
        title: 'Mine',
        filename: 'mine.ics',
        scanDate: '2026-07-14',
        source: cleanSource(),
      ));
      fail('a real report was saved under the sample marker');
    } on ApiException catch (e) {
      expect(e.statusCode, 400);
      expect(e.forField('reference'), isNotNull);
    }
  });

  test('saving a report keeps the file and the findings', () async {
    final client = DemoApiClient();
    final saved = await client.createScan(ScanDraft(
      reference: 'TEAM-2026-07',
      title: 'Team export',
      filename: 'team.ics',
      scanDate: '2026-07-14',
      source: lfSource(),
    ));
    expect(saved.isSample, isFalse);
    expect(saved.findingCount, 10);
    expect(saved.sourceText, lfSource());

    final back = await client.getScan(saved.id);
    expect(back.findings, hasLength(10));

    final list = await client.listScans();
    expect(list.first.reference, 'TEAM-2026-07');
  });

  test('a duplicate reference is refused', () async {
    final client = DemoApiClient();
    final draft = ScanDraft(
      reference: 'SAME',
      title: 't',
      filename: 'f.ics',
      scanDate: '2026-07-14',
      source: cleanSource(),
    );
    await client.createScan(draft);
    try {
      await client.createScan(draft);
      fail('a duplicate reference was accepted');
    } on ApiException catch (e) {
      expect(e.statusCode, 409);
    }
  });

  test('a file over the limit is not saved and is not called clean', () async {
    final client = DemoApiClient();
    await client.updateSetting(settingMaxFileBytes, 20);

    final report =
        await client.check(filename: 'big.ics', source: cleanSource());
    expect(report.tooLarge, isTrue);
    expect(report.clean, isFalse);

    try {
      await client.createScan(ScanDraft(
        reference: 'BIG',
        title: 't',
        filename: 'big.ics',
        scanDate: '2026-07-14',
        source: cleanSource(),
      ));
      fail('a report of a file nothing read was saved');
    } on ApiException catch (e) {
      expect(e.forField('source'), isNotNull);
    }
  });

  test('a truncated list is not saved as if it were the whole one', () async {
    final client = DemoApiClient();
    await client.updateSetting(settingMaxFindings, 2);
    try {
      await client.createScan(ScanDraft(
        reference: 'CUT',
        title: 't',
        filename: 'lf.ics',
        scanDate: '2026-07-14',
        source: lfSource(),
      ));
      fail('a truncated report was saved');
    } on ApiException catch (e) {
      expect(e.forField('source'), isNotNull);
    }
  });

  test('a setting write flips its provenance too', () async {
    final client = DemoApiClient();
    final updated = await client.updateSetting(settingExcerptChars, 60);
    expect(updated.valueInt, 60);
    expect(updated.source, Source.user);
    expect(updated.isDefault, isFalse);
  });
}
