import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:icslint_app/data/demo_seed.dart';
import 'package:icslint_app/data/reference_seed.dart';
import 'package:icslint_app/domain/evaluate.dart';
import 'package:icslint_app/domain/models.dart';

/// The parity gate.
///
/// The browser demonstration carries its own copy of the rule corpus and of the
/// three sample files, because it has no Go binary behind it. A copy that has
/// drifted from db/seed/ is a page that says something about a .ics file that
/// the product does not say, which is the one thing a demonstration must never
/// do. So this test reads the SQL that ships and holds the Dart to it, field by
/// field.

/// db/seed, relative to app/, which is where `flutter test` runs.
File seedFile(String name) => File('../db/seed/$name');

/// Unwraps a single-quoted SQL string starting at [start], returning the value
/// with doubled quotes collapsed, and the index after the closing quote.
({String value, int next}) readSqlString(String sql, int start) {
  final buf = StringBuffer();
  var i = start + 1;
  while (i < sql.length) {
    if (sql[i] == "'") {
      if (i + 1 < sql.length && sql[i + 1] == "'") {
        buf.write("'");
        i += 2;
        continue;
      }
      return (value: buf.toString(), next: i + 1);
    }
    buf.write(sql[i]);
    i++;
  }
  return (value: buf.toString(), next: i);
}

/// Every single-quoted string in one statement, in order.
List<String> sqlStrings(String statement) {
  final out = <String>[];
  var i = 0;
  while (i < statement.length) {
    if (statement[i] == "'") {
      final read = readSqlString(statement, i);
      out.add(read.value);
      i = read.next;
      continue;
    }
    i++;
  }
  return out;
}

/// Splits a seed file into its statements, respecting quoted strings.
List<String> sqlStatements(String sql) {
  final out = <String>[];
  final buf = StringBuffer();
  var i = 0;
  while (i < sql.length) {
    if (sql[i] == "'") {
      final read = readSqlString(sql, i);
      buf.write("'${read.value.replaceAll("'", "''")}'");
      i = read.next;
      continue;
    }
    if (sql[i] == ';') {
      out.add(buf.toString());
      buf.clear();
      i++;
      continue;
    }
    buf.write(sql[i]);
    i++;
  }
  if (buf.toString().trim().isNotEmpty) {
    out.add(buf.toString());
  }
  return out.where((s) => s.trim().isNotEmpty).toList(growable: false);
}

/// Strips `--` comments that are not inside a string.
String stripComments(String sql) {
  final buf = StringBuffer();
  var i = 0;
  while (i < sql.length) {
    if (sql[i] == "'") {
      final read = readSqlString(sql, i);
      buf.write("'${read.value.replaceAll("'", "''")}'");
      i = read.next;
      continue;
    }
    if (sql[i] == '-' && i + 1 < sql.length && sql[i + 1] == '-') {
      final nl = sql.indexOf('\n', i);
      i = nl < 0 ? sql.length : nl;
      continue;
    }
    buf.write(sql[i]);
    i++;
  }
  return buf.toString();
}

void main() {
  test('db/seed/reference.sql and the Dart corpus carry the same rules', () {
    final sql = stripComments(seedFile('reference.sql').readAsStringSync());
    final fromSql = <String, Rule>{};

    for (final statement in sqlStatements(sql)) {
      if (!statement.contains('INSERT INTO lint_rule')) {
        continue;
      }
      // VALUES (1, code, title, tier, section, quote, ambiguity, 'seed')
      final strings = sqlStrings(statement);
      expect(strings.length, greaterThanOrEqualTo(7),
          reason: 'cannot read $statement');
      final tier = RegExp(r",\s*(\d+),\s*'").firstMatch(statement);
      expect(tier, isNotNull, reason: 'no tier in $statement');
      fromSql[strings[0]] = Rule(
        code: strings[0],
        title: strings[1],
        tier: Tier(int.parse(tier!.group(1)!)),
        specSection: strings[2],
        specQuote: strings[3],
        ambiguity: strings[4],
        active: true,
        source: Source.seed,
      );
    }

    expect(fromSql, isNotEmpty,
        reason: 'no INSERT INTO lint_rule was read out of reference.sql');
    expect(referenceRules.length, fromSql.length,
        reason: 'the Dart corpus has ${referenceRules.length} rules and '
            'reference.sql has ${fromSql.length}');

    for (final rule in referenceRules) {
      final sqlRule = fromSql[rule.code];
      expect(sqlRule, isNotNull,
          reason: '${rule.code} is in the Dart corpus and not in reference.sql');
      expect(rule.title, sqlRule!.title, reason: '${rule.code} title');
      expect(rule.tier.value, sqlRule.tier.value, reason: '${rule.code} tier');
      expect(rule.specSection, sqlRule.specSection,
          reason: '${rule.code} section');
      expect(rule.specQuote, sqlRule.specQuote, reason: '${rule.code} quote');
      expect(rule.ambiguity, sqlRule.ambiguity,
          reason: '${rule.code} ambiguity');
    }
  });

  test('every shipped rule cites a section and quotes a sentence', () {
    for (final rule in referenceRules) {
      expect(rule.specSection.trim(), isNotEmpty, reason: rule.code);
      expect(rule.specQuote.trim(), isNotEmpty, reason: rule.code);
      expect(rule.ambiguity.trim(), isNotEmpty, reason: rule.code);
      expect(rule.tier.known, isTrue,
          reason: '${rule.code} ships outside the four-way scale');
      expect(rule.specReference, startsWith('RFC 5545 section '),
          reason: rule.code);
    }
  });

  test('the Dart corpus and the Dart checker know the same rule codes', () {
    final corpus = referenceRules.map((r) => r.code).toSet();
    final detectors = RuleCodes.all.toSet();
    expect(corpus.difference(detectors), isEmpty,
        reason: 'the corpus carries rules nothing produces');
    expect(detectors.difference(corpus), isEmpty,
        reason: 'the checker produces codes the corpus cannot explain');
  });

  test('db/seed/reference.sql and the Dart settings carry the same values', () {
    final sql = stripComments(seedFile('reference.sql').readAsStringSync());
    final fromSql = <String, int>{};
    for (final statement in sqlStatements(sql)) {
      if (!statement.contains('INSERT INTO lint_setting')) {
        continue;
      }
      final strings = sqlStrings(statement);
      final value = RegExp(r",\s*(\d+),\s*'seed'").firstMatch(statement);
      expect(value, isNotNull, reason: 'no value in $statement');
      fromSql[strings[0]] = int.parse(value!.group(1)!);
    }
    expect(fromSql, isNotEmpty);
    expect(referenceSettings.length, fromSql.length);
    for (final setting in referenceSettings) {
      expect(setting.valueInt, fromSql[setting.key], reason: setting.key);
    }
  });

  test(
      'the Dart checker produces, for the sample files, the findings '
      'db/seed/demo.sql stored', () {
    final sql = stripComments(seedFile('demo.sql').readAsStringSync());

    // One entry per stored finding: reference, finding number, rule code, line.
    final stored = <String, List<String>>{};
    for (final statement in sqlStatements(sql)) {
      if (!statement.contains('INSERT INTO scan_finding')) {
        continue;
      }
      final head = RegExp(r"SELECT 1, r\.id, (\d+), '([^']+)', (\d+), (\d+),")
          .firstMatch(statement);
      final ref = RegExp(r"r\.reference = '([^']+)'").firstMatch(statement);
      expect(head, isNotNull, reason: 'cannot read the finding in $statement');
      expect(ref, isNotNull, reason: 'cannot read the report in $statement');
      stored
          .putIfAbsent(ref!.group(1)!, () => <String>[])
          .add('${head!.group(3)} ${head.group(2)}');
    }

    final corpus = <String, Rule>{for (final r in referenceRules) r.code: r};
    final settings = LintSettings.from(referenceSettings);
    var checkedAFileWithFindings = false;
    var checkedACleanFile = false;

    for (final sample in demoSamples) {
      final report =
          evaluate(sample.source, sample.filename, corpus, settings);
      final got = <String>[
        for (final f in report.findings) '${f.line} ${f.ruleCode}',
      ];
      expect(got, stored[sample.reference] ?? <String>[],
          reason: '${sample.reference} (${sample.filename})');
      if (got.isEmpty) {
        checkedACleanFile = true;
      } else {
        checkedAFileWithFindings = true;
      }
    }

    // Both halves have to have been exercised, or an empty stored list and an
    // empty produced list would agree for no reason.
    expect(checkedAFileWithFindings, isTrue);
    expect(checkedACleanFile, isTrue);
  });

  test('every sample report carries the marker that says it is made up', () {
    expect(demoSamples, isNotEmpty);
    for (final sample in demoSamples) {
      expect(sample.reference, startsWith(sampleReferencePrefix),
          reason: sample.reference);
    }
  });

  test('the sample marker is the same string on both sides', () {
    // scripts/verify.sh checks this against backend/domain as well. Here it is
    // checked against what the sample data actually uses, because a marker that
    // matches the Go constant but not the rows is still a marker that means
    // nothing.
    final sql = seedFile('demo.sql').readAsStringSync();
    expect(sql, contains("'${sampleReferencePrefix}0001'"));
  });
}
