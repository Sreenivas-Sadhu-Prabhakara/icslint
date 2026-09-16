/// Where a row's current values came from.
///
/// This is the whole of the reference-seed merge rule as the interface sees it:
/// a `seed` row still carries the rule exactly as this app shipped it and the
/// next reference seed may update it; a `user` row is somebody's own judgement
/// and the seed will never touch it again. Every screen that shows a rule has to
/// say which of the two it is looking at.
enum Source {
  seed('seed'),
  user('user');

  const Source(this.wire);

  /// The value the API sends and accepts.
  final String wire;

  /// Whether the row still carries what this app shipped.
  bool get isDefault => this == Source.seed;

  /// Parses the wire value. An unknown value is treated as the user's, which is
  /// the safe direction: a row wrongly shown as somebody's own judgement invites
  /// a second look, a row wrongly shown as a shipped default invites a shrug.
  static Source fromWire(String? s) =>
      s == Source.seed.wire ? Source.seed : Source.user;
}

/// The marker that says a saved report is made up.
///
/// db/seed/demo.sql gives every sample report this prefix and the interface
/// shows a SAMPLE banner for any report whose reference carries it. The same
/// string is declared in backend/domain, and scripts/verify.sh fails if the two
/// halves disagree, because a marker only means something while both hold.
const String sampleReferencePrefix = 'DEMO-';

/// How much a violation costs the reader, on a four-way axis the specification
/// itself can settle.
///
/// The axis is deliberately NOT "how loudly some calendar program fails". That
/// would be a claim about software this app cannot see, cannot test offline, and
/// which changes without notice. What RFC 5545 requires is written down,
/// quotable, and the same next year.
class Tier {
  const Tier(this.value);

  final int value;

  /// A MUST-violation that changes the meaning of a date or a time.
  static const Tier timeShift = Tier(1);

  /// A MUST-violation that leaves every date and time meaning what it says.
  static const Tier must = Tier(2);

  /// A SHOULD-violation.
  static const Tier should = Tier(3);

  /// Not a well-formed content line.
  static const Tier wellFormed = Tier(4);

  static const int lowest = 1;
  static const int highest = 4;

  /// The four, in the order a report sorts them.
  static const List<Tier> all = <Tier>[timeShift, must, should, wellFormed];

  bool get known => value >= lowest && value <= highest;

  /// The tier in words. A tier outside the four says so rather than rendering as
  /// a number the reader has no way to interpret.
  String get label {
    switch (value) {
      case 1:
        return 'MUST, and it moves a date or a time';
      case 2:
        return 'MUST, and no date or time moves';
      case 3:
        return 'SHOULD';
      case 4:
        return 'not a well-formed content line';
      default:
        return 'outside the four-way scale';
    }
  }

  /// The one-word form, which is what the command line prints in its left
  /// column and what the interface shows on a badge.
  String get short {
    switch (value) {
      case 1:
        return 'time';
      case 2:
        return 'must';
      case 3:
        return 'should';
      case 4:
        return 'syntax';
      default:
        return 'other';
    }
  }

  @override
  bool operator ==(Object other) => other is Tier && other.value == value;

  @override
  int get hashCode => value.hashCode;

  @override
  String toString() => 'Tier($value)';
}

/// One row of the rule corpus: what RFC 5545 requires, in plain words, with the
/// section it is drawn from and the sentence that says it.
class Rule {
  const Rule({
    required this.code,
    required this.title,
    required this.tier,
    required this.specSection,
    required this.specQuote,
    required this.ambiguity,
    required this.active,
    required this.source,
  });

  /// The stable identifier a finding reports and a script greps for.
  final String code;

  /// The requirement in plain words.
  final String title;
  final Tier tier;

  /// The RFC 5545 section the rule is drawn from, e.g. "3.3.5".
  final String specSection;

  /// The sentence in that section that says it, quoted exactly.
  final String specQuote;

  /// What a reader is left not knowing when a file breaks the rule.
  final String ambiguity;

  /// False for a retired rule, which produces no findings.
  final bool active;
  final Source source;

  bool get isDefault => source.isDefault;

  /// The citation, rendered the way every screen and the command line print it.
  String get specReference =>
      specSection.trim().isEmpty ? '' : 'RFC 5545 section $specSection';

  Rule copyWith({Tier? tier, bool? active, Source? source, String? title}) =>
      Rule(
        code: code,
        title: title ?? this.title,
        tier: tier ?? this.tier,
        specSection: specSection,
        specQuote: specQuote,
        ambiguity: ambiguity,
        active: active ?? this.active,
        source: source ?? this.source,
      );

  static Rule fromJson(Map<String, dynamic> json) => Rule(
        code: json['code'] as String? ?? '',
        title: json['title'] as String? ?? '',
        tier: Tier((json['tier'] as num?)?.toInt() ?? 0),
        specSection: json['specSection'] as String? ?? '',
        specQuote: json['specQuote'] as String? ?? '',
        ambiguity: json['ambiguity'] as String? ?? '',
        active: json['active'] as bool? ?? true,
        source: Source.fromWire(json['source'] as String?),
      );
}

/// An edit to one rule. Every editable field is replaced, so there is no partial
/// update to reason about. The code is not here: a rule's code is its identity.
class RuleUpdate {
  const RuleUpdate({
    required this.title,
    required this.tier,
    required this.specSection,
    required this.specQuote,
    required this.ambiguity,
  });

  final String title;
  final Tier tier;
  final String specSection;
  final String specQuote;
  final String ambiguity;

  Map<String, dynamic> toJson() => <String, dynamic>{
        'title': title,
        'tier': tier.value,
        'specSection': specSection,
        'specQuote': specQuote,
        'ambiguity': ambiguity,
      };
}

/// Setting keys, matching backend/domain/rule.go.
const String settingMaxFindings = 'max_findings_per_report';
const String settingMaxFileBytes = 'max_file_bytes';
const String settingExcerptChars = 'excerpt_chars';

/// The longest file this app will save, matching
/// `domain.MaxSourceChars` and the `scan_report.source_text` column's CHECK in
/// db/migrations/0001_init.sql. All three have to name the same figure.
const int maxSourceChars = 2000000;

/// Fallback values, used only when a row is missing.
const int defaultMaxFindings = 500;

/// [maxSourceChars], deliberately, and the two must stay equal. This is the
/// size of a file the app will READ, and [maxSourceChars] the length of one it
/// will SAVE. When this was the larger of the two, a file between the two
/// figures was read, reported on in full, and then refused at the save with a
/// limit the settings screen and the published explainer had both said was
/// 4000000 bytes. A limit a user is shown has to be one the app can honour.
const int defaultMaxFileBytes = maxSourceChars;
const int defaultExcerptChars = 120;

/// One operational default. Like [Rule] it is reference-seeded, so it carries
/// provenance.
class Setting {
  const Setting({
    required this.key,
    required this.label,
    required this.unit,
    required this.valueInt,
    required this.source,
  });

  final String key;
  final String label;
  final String unit;
  final int valueInt;
  final Source source;

  bool get isDefault => source.isDefault;

  Setting copyWith({int? valueInt, Source? source}) => Setting(
        key: key,
        label: label,
        unit: unit,
        valueInt: valueInt ?? this.valueInt,
        source: source ?? this.source,
      );

  static Setting fromJson(Map<String, dynamic> json) => Setting(
        key: json['key'] as String? ?? '',
        label: json['label'] as String? ?? '',
        unit: json['unit'] as String? ?? '',
        valueInt: (json['valueInt'] as num?)?.toInt() ?? 0,
        source: Source.fromWire(json['source'] as String?),
      );
}

/// The three figures the checker uses, resolved from the stored rows.
class LintSettings {
  const LintSettings({
    this.maxFindings = defaultMaxFindings,
    this.maxFileBytes = defaultMaxFileBytes,
    this.excerptChars = defaultExcerptChars,
  });

  final int maxFindings;
  final int maxFileBytes;
  final int excerptChars;

  /// Resolves stored rows. A missing or non-positive value falls back to the
  /// constant above, so an unseeded database still produces a report rather than
  /// an error.
  factory LintSettings.from(List<Setting> settings) {
    var findings = defaultMaxFindings;
    var bytes = defaultMaxFileBytes;
    var excerpt = defaultExcerptChars;
    for (final s in settings) {
      if (s.valueInt <= 0) {
        continue;
      }
      switch (s.key) {
        case settingMaxFindings:
          findings = s.valueInt;
        case settingMaxFileBytes:
          bytes = s.valueInt;
        case settingExcerptChars:
          excerpt = s.valueInt;
      }
    }
    return LintSettings(
      maxFindings: findings,
      maxFileBytes: bytes,
      excerptChars: excerpt,
    );
  }
}

/// One rule broken at one place in the file.
///
/// [line] is the 1-based physical line number in the file the reader opened, not
/// a position in some unfolded intermediate form.
class Finding {
  const Finding({
    required this.findingNo,
    required this.ruleCode,
    required this.line,
    required this.tier,
    required this.excerpt,
    required this.detail,
    required this.ruleTitle,
    required this.specSection,
    required this.specQuote,
    required this.ambiguity,
  });

  final int findingNo;
  final String ruleCode;
  final int line;
  final Tier tier;

  /// The offending line as it was written.
  final String excerpt;

  /// What was found in this file, in this place. [ruleTitle] says what the
  /// specification requires; this says what the file did instead.
  final String detail;

  final String ruleTitle;
  final String specSection;
  final String specQuote;
  final String ambiguity;

  String get specReference =>
      specSection.trim().isEmpty ? '' : 'RFC 5545 section $specSection';

  static Finding fromJson(Map<String, dynamic> json) => Finding(
        findingNo: (json['findingNo'] as num?)?.toInt() ?? 0,
        ruleCode: json['ruleCode'] as String? ?? '',
        line: (json['line'] as num?)?.toInt() ?? 0,
        tier: Tier((json['tier'] as num?)?.toInt() ?? 0),
        excerpt: json['excerpt'] as String? ?? '',
        detail: json['detail'] as String? ?? '',
        ruleTitle: json['ruleTitle'] as String? ?? '',
        specSection: json['specSection'] as String? ?? '',
        specQuote: json['specQuote'] as String? ?? '',
        ambiguity: json['ambiguity'] as String? ?? '',
      );
}

/// How many findings landed in one tier.
class TierCount {
  const TierCount(this.tier, this.count);

  final Tier tier;
  final int count;
}

/// Everything one run of the checker found.
class Report {
  const Report({
    required this.filename,
    required this.lineCount,
    required this.findings,
    required this.tierCounts,
    required this.truncated,
    required this.truncatedAt,
    required this.tooLarge,
    required this.sizeBytes,
    required this.limitBytes,
    required this.rulesConsidered,
  });

  final String filename;
  final int lineCount;
  final List<Finding> findings;
  final List<TierCount> tierCounts;

  /// True when the list was cut at the max-findings setting, so a reader is
  /// never shown a short list as if it were the whole one.
  final bool truncated;
  final int truncatedAt;

  /// True when the file was over the size limit and was not read at all.
  final bool tooLarge;
  final int sizeBytes;
  final int limitBytes;
  final int rulesConsidered;

  int get findingCount => findings.length;

  /// False for a file that was too large to read: nothing was checked, so
  /// nothing is clean.
  bool get clean => !tooLarge && findings.isEmpty;

  int countAtTier(Tier tier) {
    for (final c in tierCounts) {
      if (c.tier == tier) {
        return c.count;
      }
    }
    return 0;
  }

  /// How many findings landed in each tier that has any, in words.
  String get tierSummary {
    final parts = <String>[];
    for (final c in tierCounts) {
      if (c.count > 0) {
        parts.add('${c.count} ${c.tier.label}');
      }
    }
    return parts.isEmpty ? 'nothing' : parts.join('; ');
  }

  static Report fromJson(Map<String, dynamic> json) {
    final findings = (json['findings'] as List<dynamic>? ?? <dynamic>[])
        .map((f) => Finding.fromJson(f as Map<String, dynamic>))
        .toList(growable: false);
    final counts = (json['tierCounts'] as List<dynamic>? ?? <dynamic>[])
        .map((c) => TierCount(
              Tier(((c as Map<String, dynamic>)['tier'] as num?)?.toInt() ?? 0),
              (c['count'] as num?)?.toInt() ?? 0,
            ))
        .toList(growable: false);
    return Report(
      filename: json['filename'] as String? ?? '',
      lineCount: (json['lineCount'] as num?)?.toInt() ?? 0,
      findings: findings,
      tierCounts: counts,
      truncated: json['truncated'] as bool? ?? false,
      truncatedAt: (json['truncatedAt'] as num?)?.toInt() ?? 0,
      tooLarge: json['tooLarge'] as bool? ?? false,
      sizeBytes: (json['sizeBytes'] as num?)?.toInt() ?? 0,
      limitBytes: (json['limitBytes'] as num?)?.toInt() ?? 0,
      rulesConsidered: (json['rulesConsidered'] as num?)?.toInt() ?? 0,
    );
  }
}

/// A saved report: the file it was produced from, and the findings that came
/// out.
class Scan {
  const Scan({
    required this.id,
    required this.reference,
    required this.title,
    required this.filename,
    required this.scanDate,
    required this.lineCount,
    required this.findingCount,
    required this.sourceText,
    required this.findings,
  });

  final int id;
  final String reference;
  final String title;
  final String filename;
  final String scanDate;
  final int lineCount;
  final int findingCount;
  final String sourceText;
  final List<Finding> findings;

  /// Whether this report is one of the made-up ones.
  bool get isSample =>
      reference.toUpperCase().startsWith(sampleReferencePrefix);

  static Scan fromJson(Map<String, dynamic> json) => Scan(
        id: (json['id'] as num?)?.toInt() ?? 0,
        reference: json['reference'] as String? ?? '',
        title: json['title'] as String? ?? '',
        filename: json['filename'] as String? ?? '',
        scanDate: json['scanDate'] as String? ?? '',
        lineCount: (json['lineCount'] as num?)?.toInt() ?? 0,
        findingCount: (json['findingCount'] as num?)?.toInt() ?? 0,
        sourceText: json['sourceText'] as String? ?? '',
        findings: (json['findings'] as List<dynamic>? ?? <dynamic>[])
            .map((f) => Finding.fromJson(f as Map<String, dynamic>))
            .toList(growable: false),
      );
}

/// A request to save a report.
class ScanDraft {
  const ScanDraft({
    required this.reference,
    required this.title,
    required this.filename,
    required this.scanDate,
    required this.source,
  });

  final String reference;
  final String title;
  final String filename;
  final String scanDate;
  final String source;

  Map<String, dynamic> toJson() => <String, dynamic>{
        'reference': reference,
        'title': title,
        'filename': filename,
        'scanDate': scanDate,
        'source': source,
      };
}
