import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:icslint_app/data/api_client.dart';
import 'package:icslint_app/data/http_api_client.dart';
import 'package:icslint_app/domain/models.dart';

/// The HTTP client, against a stubbed transport.
///
/// What is being checked is the wire contract: the paths, the profile header
/// every request has to carry, and the `{"errors":{...}}` envelope a failure
/// arrives in. A screen can only put a message against the right input if this
/// layer keeps the field names, so that is asserted rather than assumed.

http.Response json(Object body, {int status = 200}) => http.Response(
      jsonEncode(body),
      status,
      headers: <String, String>{'content-type': 'application/json'},
    );

void main() {
  test('every request carries the profile header', () async {
    final seen = <String>[];
    final client = HttpApiClient(
      client: MockClient((request) async {
        seen.add(request.headers['X-Profile-Id'] ?? '(none)');
        return json(<String, dynamic>{'rules': <dynamic>[]});
      }),
    );
    await client.listRules();
    expect(seen, <String>['1']);
  });

  test('listing rules asks the right path and reads provenance', () async {
    late Uri asked;
    final client = HttpApiClient(
      client: MockClient((request) async {
        asked = request.url;
        return json(<String, dynamic>{
          'rules': <dynamic>[
            <String, dynamic>{
              'code': 'ICS-W-LINE-BREAK',
              'title': 'a line break is CRLF',
              'tier': 4,
              'specSection': '3.1',
              'specQuote': 'Content lines are delimited by a line break',
              'ambiguity': 'where one line stops',
              'active': true,
              'source': 'seed',
            },
          ],
        });
      }),
    );
    final rules = await client.listRules(includeRetired: true);
    expect(asked.path, '/api/rules');
    expect(asked.queryParameters['includeRetired'], 'true');
    expect(rules, hasLength(1));
    expect(rules.first.isDefault, isTrue);
    expect(rules.first.tier, Tier.wellFormed);
    expect(rules.first.specReference, 'RFC 5545 section 3.1');
  });

  test('updating a rule sends the whole row and reads the envelope', () async {
    late Map<String, dynamic> sent;
    final client = HttpApiClient(
      client: MockClient((request) async {
        sent = jsonDecode(request.body) as Map<String, dynamic>;
        return json(<String, dynamic>{
          'rule': <String, dynamic>{
            'code': 'ICS-W-LINE-BREAK',
            'title': 'mine',
            'tier': 3,
            'specSection': '3.1',
            'specQuote': 'q',
            'ambiguity': 'a',
            'active': true,
            'source': 'user',
          },
        });
      }),
    );
    final updated = await client.updateRule(
      'ICS-W-LINE-BREAK',
      const RuleUpdate(
        title: 'mine',
        tier: Tier.should,
        specSection: '3.1',
        specQuote: 'q',
        ambiguity: 'a',
      ),
    );
    expect(sent['tier'], 3);
    expect(sent['specSection'], '3.1');
    expect(updated.source, Source.user);
    expect(updated.tier, Tier.should);
  });

  test('checking a file posts to /api/checks and reads the report', () async {
    late Uri asked;
    final client = HttpApiClient(
      client: MockClient((request) async {
        asked = request.url;
        return json(<String, dynamic>{
          'report': <String, dynamic>{
            'filename': 'team.ics',
            'lineCount': 9,
            'findings': <dynamic>[
              <String, dynamic>{
                'findingNo': 1,
                'ruleCode': 'ICS-W-LINE-BREAK',
                'line': 3,
                'tier': 4,
                'excerpt': 'VERSION:2.0',
                'detail': 'the line ends with LF, not CRLF',
                'ruleTitle': 'a line break is CRLF',
                'specSection': '3.1',
                'specQuote': 'q',
                'ambiguity': 'a',
              },
            ],
            'tierCounts': <dynamic>[
              <String, dynamic>{'tier': 4, 'count': 1},
            ],
            'truncated': false,
            'tooLarge': false,
            'rulesConsidered': 29,
          },
        });
      }),
    );
    final report = await client.check(filename: 'team.ics', source: 'x');
    expect(asked.path, '/api/checks');
    expect(report.findingCount, 1);
    expect(report.findings.first.line, 3);
    expect(report.countAtTier(Tier.wellFormed), 1);
    expect(report.clean, isFalse);
  });

  test('a 400 arrives with the field errors intact', () async {
    final client = HttpApiClient(
      client: MockClient((request) async => json(
            <String, dynamic>{
              'errors': <String, dynamic>{'reference': 'that one is reserved'},
            },
            status: 400,
          )),
    );
    try {
      await client.createScan(const ScanDraft(
        reference: 'DEMO-1',
        title: 't',
        filename: 'f.ics',
        scanDate: '2026-07-14',
        source: 'x',
      ));
      fail('the refusal was not raised');
    } on ApiException catch (e) {
      expect(e.statusCode, 400);
      expect(e.forField('reference'), 'that one is reserved');
      expect(e.isUnreachable, isFalse);
    }
  });

  test('a service that is not running is reported as unreachable, not as a '
      'refusal', () async {
    final client = HttpApiClient(
      client: MockClient((request) async {
        throw http.ClientException('connection refused');
      }),
    );
    try {
      await client.listRules();
      fail('no exception');
    } on ApiException catch (e) {
      expect(e.isUnreachable, isTrue);
      expect(e.toString(), contains('connection refused'));
    }
  });

  test('a non-2xx with no envelope still produces a message', () async {
    final client = HttpApiClient(
      client: MockClient((request) async => http.Response('', 500)),
    );
    try {
      await client.listSettings();
      fail('no exception');
    } on ApiException catch (e) {
      expect(e.statusCode, 500);
      expect(e.toString(), isNotEmpty);
    }
  });
}
