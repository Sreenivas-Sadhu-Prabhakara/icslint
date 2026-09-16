import '../domain/models.dart';

/// Everything the screens need from the service, declared once.
///
/// There are two implementations behind this one interface: [HttpApiClient],
/// which talks to the Go binary on localhost, and [DemoApiClient], which is an
/// in-memory Dart implementation carrying the same corpus as
/// db/seed/reference.sql and the same sample files as db/seed/demo.sql. The
/// screens are identical in both; nothing above this line knows which one it
/// has.
abstract class ApiClient {
  /// The rule corpus, ordered by code. Retired rules are included only when
  /// [includeRetired] is true.
  Future<List<Rule>> listRules({bool includeRetired = false});

  /// Replaces the editable fields of one rule. The write marks the row as
  /// somebody's own, permanently: the next reference seed will not touch it
  /// again, and nothing anywhere sets a row back to a shipped default.
  Future<Rule> updateRule(String code, RuleUpdate update);

  /// Retires or restores one rule. Retiring is how a corpus row is taken out of
  /// use; deleting it would only invite the next reference seed to put it back.
  Future<Rule> setRuleActive(String code, {required bool active});

  /// The checker's operational settings, ordered by key.
  Future<List<Setting>> listSettings();

  /// Replaces one setting's value and marks the row as somebody's own.
  Future<Setting> updateSetting(String key, int valueInt);

  /// Checks a file and returns the report. Nothing is saved.
  Future<Report> check({required String filename, required String source});

  /// Saved reports, newest first, without their findings. A [limit] of zero
  /// means the service's own default.
  Future<List<Scan>> listScans({int limit = 0});

  /// One saved report with its findings.
  Future<Scan> getScan(int id);

  /// Saves a report of a file.
  Future<Scan> createScan(ScanDraft draft);
}

/// A request the service refused.
///
/// [fieldErrors] is the service's own `{"errors":{"field":"message"}}` body, so
/// a form can put each message against the input that caused it instead of
/// showing one lump of text. [statusCode] is 0 when the request never reached
/// the service at all.
class ApiException implements Exception {
  ApiException(this.statusCode, this.fieldErrors);

  /// A failure that is nobody's field: the service could not be reached.
  ApiException.unreachable(String message)
      : statusCode = 0,
        fieldErrors = <String, String>{'request': message};

  final int statusCode;
  final Map<String, String> fieldErrors;

  /// Whether the service could not be reached at all.
  bool get isUnreachable => statusCode == 0;

  /// The message for [field], or null if that field was not the problem.
  String? forField(String field) => fieldErrors[field];

  /// Every message, in a stable order, for a summary line.
  @override
  String toString() {
    final keys = fieldErrors.keys.toList()..sort();
    return keys.map((k) => '${fieldErrors[k]}').join(' ');
  }
}
