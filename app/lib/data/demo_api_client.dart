import '../domain/evaluate.dart';
import '../domain/models.dart';
import 'api_client.dart';
import 'demo_seed.dart';
import 'reference_seed.dart';

/// The browser demonstration's service, entirely in memory.
///
/// It carries the same corpus as db/seed/reference.sql and the same three sample
/// files as db/seed/demo.sql, and it checks a file with the Dart port of the
/// same evaluator. Nothing here reaches a network, and nothing here is stored:
/// the page forgets everything when it is closed, which is exactly what the
/// landing page says it does.
///
/// It is not a mock. It runs the real rules over the real bytes, so what the
/// demonstration says about a file is what the product says about it, and
/// test/data/seed_parity_test.dart holds the two to that.
class DemoApiClient implements ApiClient {
  DemoApiClient() {
    _rules = List<Rule>.of(referenceRules);
    _settings = List<Setting>.of(referenceSettings);
    _seedSamples();
  }

  late List<Rule> _rules;
  late List<Setting> _settings;
  final List<Scan> _scans = <Scan>[];
  int _nextId = 1;

  /// Whether any sample report is still on screen. The SAMPLE banner keys off
  /// this and stays up while it is true.
  bool get hasSampleData => _scans.any((s) => s.isSample);

  void _seedSamples() {
    for (final sample in demoSamples) {
      final report = evaluate(
        sample.source,
        sample.filename,
        _corpus(),
        LintSettings.from(_settings),
      );
      _scans.add(Scan(
        id: _nextId++,
        reference: sample.reference,
        title: sample.title,
        filename: sample.filename,
        scanDate: sample.scanDate,
        lineCount: report.lineCount,
        findingCount: report.findingCount,
        sourceText: sample.source,
        findings: report.findings,
      ));
    }
  }

  Map<String, Rule> _corpus() =>
      <String, Rule>{for (final r in _rules) r.code: r};

  @override
  Future<List<Rule>> listRules({bool includeRetired = false}) async {
    final out = _rules.where((r) => r.active || includeRetired).toList()
      ..sort((a, b) => a.code.compareTo(b.code));
    return out;
  }

  @override
  Future<Rule> updateRule(String code, RuleUpdate update) async {
    final i = _rules.indexWhere((r) => r.code == code);
    if (i < 0) {
      throw ApiException(404, <String, String>{'request': 'not found'});
    }
    if (update.title.trim().isEmpty) {
      throw ApiException(400, <String, String>{
        'title': 'the requirement must be between 1 and 200 characters',
      });
    }
    if (!update.tier.known) {
      throw ApiException(400, <String, String>{
        'tier': 'severity must be 1 (MUST, moves a time), 2 (MUST), '
            '3 (SHOULD) or 4 (not well formed)',
      });
    }
    // Any write marks the row as somebody's own, permanently. Nothing here ever
    // writes it back to a shipped default.
    _rules[i] = Rule(
      code: code,
      title: update.title,
      tier: update.tier,
      specSection: update.specSection,
      specQuote: update.specQuote,
      ambiguity: update.ambiguity,
      active: _rules[i].active,
      source: Source.user,
    );
    return _rules[i];
  }

  @override
  Future<Rule> setRuleActive(String code, {required bool active}) async {
    final i = _rules.indexWhere((r) => r.code == code);
    if (i < 0) {
      throw ApiException(404, <String, String>{'request': 'not found'});
    }
    _rules[i] = _rules[i].copyWith(active: active, source: Source.user);
    return _rules[i];
  }

  @override
  Future<List<Setting>> listSettings() async {
    final out = List<Setting>.of(_settings)
      ..sort((a, b) => a.key.compareTo(b.key));
    return out;
  }

  @override
  Future<Setting> updateSetting(String key, int valueInt) async {
    final i = _settings.indexWhere((s) => s.key == key);
    if (i < 0) {
      throw ApiException(404, <String, String>{'request': 'not found'});
    }
    if (valueInt <= 0) {
      throw ApiException(400, <String, String>{
        'valueInt': 'the value must be greater than zero',
      });
    }
    _settings[i] = _settings[i].copyWith(
      valueInt: valueInt,
      source: Source.user,
    );
    return _settings[i];
  }

  @override
  Future<Report> check({
    required String filename,
    required String source,
  }) async {
    if (source.isEmpty) {
      throw ApiException(400, <String, String>{
        'source': 'there is no file content to check',
      });
    }
    final name = filename.trim().isEmpty ? '(pasted text)' : filename.trim();
    return evaluate(source, name, _corpus(), LintSettings.from(_settings));
  }

  @override
  Future<List<Scan>> listScans({int limit = 0}) async {
    final out = List<Scan>.of(_scans)..sort((a, b) => b.id.compareTo(a.id));
    if (limit > 0 && out.length > limit) {
      return out.sublist(0, limit);
    }
    return out;
  }

  @override
  Future<Scan> getScan(int id) async {
    for (final s in _scans) {
      if (s.id == id) {
        return s;
      }
    }
    throw ApiException(404, <String, String>{'request': 'not found'});
  }

  @override
  Future<Scan> createScan(ScanDraft draft) async {
    final reference = draft.reference.trim();
    if (reference.isEmpty) {
      throw ApiException(400, <String, String>{
        'reference': 'a reference is needed so the report can be found again',
      });
    }
    if (reference.toUpperCase().startsWith(sampleReferencePrefix)) {
      // The marker only means something while a real report cannot wear it.
      throw ApiException(400, <String, String>{
        'reference': 'a reference starting with $sampleReferencePrefix is '
            'reserved for the sample reports, which are made up',
      });
    }
    if (_scans.any((s) => s.reference == reference)) {
      throw ApiException(409, <String, String>{
        'reference': 'a saved report with this reference already exists',
      });
    }
    if (draft.title.trim().isEmpty) {
      throw ApiException(400, <String, String>{
        'title': 'the title must be between 1 and 120 characters',
      });
    }
    if (draft.source.isEmpty) {
      throw ApiException(400, <String, String>{
        'source': 'there is no file content to check',
      });
    }

    final report = evaluate(
      draft.source,
      draft.filename.trim().isEmpty ? '(pasted text)' : draft.filename.trim(),
      _corpus(),
      LintSettings.from(_settings),
    );
    if (report.tooLarge) {
      throw ApiException(400, <String, String>{
        'source': 'this file is larger than the limit in the settings, so it '
            'was not read and there is no report to save',
      });
    }
    if (report.truncated) {
      throw ApiException(400, <String, String>{
        'source': 'this file produced more findings than the limit in the '
            'settings, so the list is not the whole one and saving it would be '
            'saving a part as if it were all',
      });
    }

    final saved = Scan(
      id: _nextId++,
      reference: reference,
      title: draft.title.trim(),
      filename: draft.filename.trim(),
      scanDate: draft.scanDate,
      lineCount: report.lineCount,
      findingCount: report.findingCount,
      sourceText: draft.source,
      findings: report.findings,
    );
    _scans.add(saved);
    return saved;
  }
}
