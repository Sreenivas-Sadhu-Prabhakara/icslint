/// The rule evaluator, ported from backend/domain/evaluate.go and codes.go.
///
/// Two halves, deliberately separate:
///
///  * the detectors below notice things about the file. Each one is pure, reads
///    only the parsed document, and produces a raw finding carrying a rule code
///    and a line number;
///  * the corpus decides what, if anything, is said about them. A raw finding
///    whose code is not in the corpus, or whose rule has been retired, is
///    dropped; one whose rule is present takes that rule's wording, tier,
///    section and quoted sentence.
///
/// That is why the corpus is the product rather than documentation beside the
/// code: switching a rule off stops the findings, with no code change.
library;

import 'ics.dart';
import 'models.dart';

/// The rule codes. They match backend/domain/codes.go exactly, and a parity test
/// asserts it.
class RuleCodes {
  RuleCodes._();

  static const String lineBreak = 'ICS-W-LINE-BREAK';
  static const String noSeparator = 'ICS-W-NO-SEPARATOR';
  static const String badName = 'ICS-W-BAD-NAME';
  static const String controlChar = 'ICS-W-CONTROL-CHAR';
  static const String unclosed = 'ICS-W-UNCLOSED';
  static const String notVCalendar = 'ICS-W-NOT-VCALENDAR';

  static const String prodIdMissing = 'ICS-M-PRODID-MISSING';
  static const String versionMissing = 'ICS-M-VERSION-MISSING';
  static const String noComponent = 'ICS-M-NO-COMPONENT';
  static const String uidMissing = 'ICS-M-UID-MISSING';
  static const String dtStampMissing = 'ICS-M-DTSTAMP-MISSING';
  static const String propertyRepeated = 'ICS-M-PROPERTY-REPEATED';
  static const String paramDQuote = 'ICS-M-PARAM-DQUOTE';

  static const String tzidOnUTC = 'ICS-T-TZID-ON-UTC';
  static const String tzidNoVTimezone = 'ICS-T-TZID-NO-VTIMEZONE';
  static const String utcOffset = 'ICS-T-UTC-OFFSET';
  static const String dtEndBeforeStart = 'ICS-T-DTEND-BEFORE-DTSTART';
  static const String dtEndTypeMismatch = 'ICS-T-DTEND-TYPE-MISMATCH';
  static const String dtEndAndDuration = 'ICS-T-DTEND-AND-DURATION';
  static const String dtStampNotUTC = 'ICS-T-DTSTAMP-NOT-UTC';
  static const String untilAndCount = 'ICS-T-UNTIL-AND-COUNT';
  static const String untilNotUTC = 'ICS-T-UNTIL-NOT-UTC';
  static const String untilTypeMismatch = 'ICS-T-UNTIL-TYPE-MISMATCH';
  static const String dtStartMissing = 'ICS-T-DTSTART-MISSING';
  static const String valueNotADate = 'ICS-T-VALUE-NOT-A-DATE';

  static const String lineTooLong = 'ICS-S-LINE-TOO-LONG';
  static const String floatingTime = 'ICS-S-FLOATING-TIME';
  static const String rruleRepeated = 'ICS-S-RRULE-REPEATED';
  static const String uidNoDomain = 'ICS-S-UID-NO-DOMAIN';

  /// Every code a detector here can produce, in the order the corpus ships them.
  static const List<String> all = <String>[
    lineBreak,
    noSeparator,
    badName,
    controlChar,
    unclosed,
    notVCalendar,
    prodIdMissing,
    versionMissing,
    noComponent,
    uidMissing,
    dtStampMissing,
    propertyRepeated,
    paramDQuote,
    tzidOnUTC,
    tzidNoVTimezone,
    utcOffset,
    dtEndBeforeStart,
    dtEndTypeMismatch,
    dtEndAndDuration,
    dtStampNotUTC,
    untilAndCount,
    untilNotUTC,
    untilTypeMismatch,
    dtStartMissing,
    valueNotADate,
    lineTooLong,
    floatingTime,
    rruleRepeated,
    uidNoDomain,
  ];
}

/// The length section 3.1 asks a content line to stay under.
const int maxLineOctets = 75;

/// The components section 3.8.4.7 and section 3.8.7.2 both require UID and
/// DTSTAMP on.
const Set<String> _timedComponents = <String>{
  'VEVENT',
  'VTODO',
  'VJOURNAL',
  'VFREEBUSY',
};

/// One group of properties from one component definition, with the sentence in
/// that definition that says they may appear only once. Mirrors
/// `onceOnlyGroup` in backend/domain/document.go.
///
/// The citation belongs on the group and not on the rule row because ONE rule
/// covers six component definitions and no single sentence in RFC 5545 states
/// the requirement for all of them.
class _OnceOnlyGroup {
  const _OnceOnlyGroup(this.section, this.quote, this.names);

  final String section;
  final String quote;
  final List<String> names;
}

const String _onceRequired =
    '; The following are REQUIRED, ; but MUST NOT occur more than once.';
const String _onceOptional =
    '; The following are OPTIONAL, ; but MUST NOT occur more than once.';
const String _onceDTStart =
    '; The following is REQUIRED if the component ; appears in an iCalendar '
    'object that doesn\'t ; specify the "METHOD" property; otherwise, it ; is '
    'OPTIONAL; in any case, it MUST NOT occur ; more than once.';
const String _onceTZID =
    "; 'tzid' is REQUIRED, but MUST NOT occur more ; than once.";
const String _onceTZMeta =
    "; 'last-mod' and 'tzurl' are OPTIONAL, ; but MUST NOT occur more than once.";

/// Per component, the properties RFC 5545 says MUST NOT occur more than once,
/// grouped by the sentence that says so. A property that may legitimately
/// repeat is absent, so a file that repeats one of those is not reported.
///
/// DTEND and DURATION are absent from VEVENT, and DUE and DURATION from VTODO.
/// RFC 5545 puts them in a group of their own whose whole comment is about the
/// two appearing TOGETHER, not about either appearing twice, so reporting a
/// second DTEND meant telling a developer the RFC forbids something it does
/// not. The co-occurrence rule that is stated is checked as
/// ICS-T-DTEND-AND-DURATION.
const Map<String, List<_OnceOnlyGroup>> _onceOnly =
    <String, List<_OnceOnlyGroup>>{
  // Section 3.6, calprops.
  'VCALENDAR': <_OnceOnlyGroup>[
    _OnceOnlyGroup('3.6', _onceRequired, <String>['PRODID', 'VERSION']),
    _OnceOnlyGroup('3.6', _onceOptional, <String>['CALSCALE', 'METHOD']),
  ],
  // Section 3.6.1, eventprop.
  'VEVENT': <_OnceOnlyGroup>[
    _OnceOnlyGroup('3.6.1', _onceRequired, <String>['DTSTAMP', 'UID']),
    _OnceOnlyGroup('3.6.1', _onceDTStart, <String>['DTSTART']),
    _OnceOnlyGroup('3.6.1', _onceOptional, <String>[
      'CLASS', 'CREATED', 'DESCRIPTION', 'GEO', 'LAST-MODIFIED', 'LOCATION',
      'ORGANIZER', 'PRIORITY', 'SEQUENCE', 'STATUS', 'SUMMARY', 'TRANSP',
      'URL', 'RECURRENCE-ID',
    ]),
  ],
  // Section 3.6.2, todoprop.
  'VTODO': <_OnceOnlyGroup>[
    _OnceOnlyGroup('3.6.2', _onceRequired, <String>['DTSTAMP', 'UID']),
    _OnceOnlyGroup('3.6.2', _onceOptional, <String>[
      'CLASS', 'COMPLETED', 'CREATED', 'DESCRIPTION', 'DTSTART', 'GEO',
      'LAST-MODIFIED', 'LOCATION', 'ORGANIZER', 'PERCENT-COMPLETE',
      'PRIORITY', 'RECURRENCE-ID', 'SEQUENCE', 'STATUS', 'SUMMARY', 'URL',
    ]),
  ],
  // Section 3.6.3, jourprop.
  'VJOURNAL': <_OnceOnlyGroup>[
    _OnceOnlyGroup('3.6.3', _onceRequired, <String>['DTSTAMP', 'UID']),
    _OnceOnlyGroup('3.6.3', _onceOptional, <String>[
      'CLASS', 'CREATED', 'DTSTART', 'LAST-MODIFIED', 'ORGANIZER',
      'RECURRENCE-ID', 'SEQUENCE', 'STATUS', 'SUMMARY', 'URL',
    ]),
  ],
  // Section 3.6.4, freebusyprop. DTEND IS once-only here: unlike eventprop,
  // freebusyprop lists it under the OPTIONAL-but-once sentence.
  'VFREEBUSY': <_OnceOnlyGroup>[
    _OnceOnlyGroup('3.6.4', _onceRequired, <String>['DTSTAMP', 'UID']),
    _OnceOnlyGroup('3.6.4', _onceOptional, <String>[
      'CONTACT', 'DTSTART', 'DTEND', 'ORGANIZER', 'URL',
    ]),
  ],
  // Section 3.6.5, timezonec. TZID has a sentence of its own.
  'VTIMEZONE': <_OnceOnlyGroup>[
    _OnceOnlyGroup('3.6.5', _onceTZID, <String>['TZID']),
    _OnceOnlyGroup('3.6.5', _onceTZMeta, <String>['LAST-MODIFIED', 'TZURL']),
  ],
};

const Set<String> _timeBearing = <String>{
  'DTSTART',
  'DTEND',
  'DUE',
  'RECURRENCE-ID',
  'EXDATE',
  'RDATE',
};

/// The value-type citations. ICS-T-VALUE-NOT-A-DATE covers three different
/// faults and RFC 5545 states them in three different sections, so the rule row
/// cannot carry one citation that is true of all of them. Mirrors the constants
/// in backend/domain/evaluate.go.
const String _secDate = '3.3.4';
const String _quoteDate = 'date-month = 2DIGIT ;01-12 date-mday = 2DIGIT '
    ';01-28, 01-29, 01-30, 01-31 ;based on month/year';
const String _secTime = '3.3.12';
const String _quoteTime = 'time-hour = 2DIGIT ;00-23 time-minute = 2DIGIT '
    ';00-59 time-second = 2DIGIT ;00-60';
const String _secDateTime = '3.3.5';
const String _quoteDateTime =
    'date-time = date "T" time ;As specified in the DATE and TIME '
    ';value definitions';

class _Raw {
  const _Raw(this.code, this.line, this.excerpt, this.detail,
      {this.specSection = '', this.specQuote = ''});

  final String code;
  final int line;
  final String excerpt;
  final String detail;

  /// The citation for THIS finding, where the corpus row cannot carry one that
  /// is true of every finding the rule explains. Empty means the row governs,
  /// which is the case for every rule but two. Mirrors `findingCited` in
  /// backend/domain/evaluate.go.
  final String specSection;
  final String specQuote;
}

/// Checks one file against one corpus and returns the report.
Report evaluate(
  String src,
  String filename,
  Map<String, Rule> corpus,
  LintSettings settings,
) {
  var considered = 0;
  for (final rule in corpus.values) {
    if (rule.active) {
      considered++;
    }
  }

  final sizeBytes = utf8Length(src);
  if (settings.maxFileBytes > 0 && sizeBytes > settings.maxFileBytes) {
    // A file over the limit is not read at all, and the report says so.
    // Reporting "no findings" for a file nothing looked at would be the worst
    // answer available.
    return Report(
      filename: filename,
      lineCount: 0,
      findings: const <Finding>[],
      tierCounts: _emptyCounts(),
      truncated: false,
      truncatedAt: 0,
      tooLarge: true,
      sizeBytes: sizeBytes,
      limitBytes: settings.maxFileBytes,
      rulesConsidered: considered,
    );
  }

  final doc = parseIcs(src);
  final raw = <_Raw>[
    ..._checkLineBreaks(doc),
    ..._checkLineLengths(doc),
    ..._checkContentLines(doc),
    ..._checkStructure(doc),
    ..._checkDelimiters(doc),
    ..._checkCalendarProperties(doc),
    ..._checkComponents(doc),
    ..._checkTimeZones(doc),
  ];

  var kept = <Finding>[];
  for (final r in raw) {
    final rule = corpus[r.code];
    if (rule == null || !rule.active) {
      continue;
    }
    kept.add(Finding(
      findingNo: 0,
      ruleCode: r.code,
      line: r.line,
      tier: rule.tier,
      excerpt: _excerpt(r.excerpt, settings.excerptChars),
      detail: r.detail,
      ruleTitle: rule.title,
      specSection: r.specSection.isEmpty ? rule.specSection : r.specSection,
      specQuote: r.specSection.isEmpty ? rule.specQuote : r.specQuote,
      ambiguity: rule.ambiguity,
    ));
  }

  kept.sort((a, b) {
    if (a.line != b.line) {
      return a.line.compareTo(b.line);
    }
    if (a.ruleCode != b.ruleCode) {
      return a.ruleCode.compareTo(b.ruleCode);
    }
    return a.detail.compareTo(b.detail);
  });
  kept = <Finding>[
    for (var i = 0; i < kept.length; i++)
      Finding(
        findingNo: i + 1,
        ruleCode: kept[i].ruleCode,
        line: kept[i].line,
        tier: kept[i].tier,
        excerpt: kept[i].excerpt,
        detail: kept[i].detail,
        ruleTitle: kept[i].ruleTitle,
        specSection: kept[i].specSection,
        specQuote: kept[i].specQuote,
        ambiguity: kept[i].ambiguity,
      ),
  ];

  var truncated = false;
  var truncatedAt = 0;
  if (settings.maxFindings > 0 && kept.length > settings.maxFindings) {
    kept = kept.sublist(0, settings.maxFindings);
    truncated = true;
    truncatedAt = settings.maxFindings;
  }

  final counts = <int, int>{0: 0, 1: 0, 2: 0, 3: 0, 4: 0};
  for (final f in kept) {
    counts[f.tier.known ? f.tier.value : 0] =
        (counts[f.tier.known ? f.tier.value : 0] ?? 0) + 1;
  }
  final tierCounts = <TierCount>[
    for (final tier in Tier.all) TierCount(tier, counts[tier.value] ?? 0),
    if ((counts[0] ?? 0) > 0) TierCount(const Tier(0), counts[0] ?? 0),
  ];

  return Report(
    filename: filename,
    lineCount: doc.lines.length,
    findings: kept,
    tierCounts: tierCounts,
    truncated: truncated,
    truncatedAt: truncatedAt,
    tooLarge: false,
    sizeBytes: sizeBytes,
    limitBytes: settings.maxFileBytes,
    rulesConsidered: considered,
  );
}

List<TierCount> _emptyCounts() =>
    <TierCount>[for (final tier in Tier.all) TierCount(tier, 0)];

/// Truncates a line for display, counting characters rather than bytes so a
/// multi-byte character is never cut in half.
String _excerpt(String text, int limit) {
  final effective = limit <= 0 ? defaultExcerptChars : limit;
  final trimmed = text.replaceAll(RegExp(r'[ \t]+$'), '');
  final runes = trimmed.runes.toList(growable: false);
  if (runes.length <= effective) {
    return trimmed;
  }
  return '${String.fromCharCodes(runes.sublist(0, effective))}…';
}

// --- well-formedness ---------------------------------------------------------

List<_Raw> _checkLineBreaks(IcsDocument doc) => <_Raw>[
      for (final ln in doc.lines)
        if (ln.lineBreak != LineBreak.crlf && ln.lineBreak != LineBreak.none)
          _Raw(RuleCodes.lineBreak, ln.number, ln.text,
              'the line ends with ${ln.lineBreak.label}, not CRLF'),
    ];

List<_Raw> _checkLineLengths(IcsDocument doc) => <_Raw>[
      for (final ln in doc.lines)
        if (ln.octets > maxLineOctets)
          _Raw(
              RuleCodes.lineTooLong,
              ln.number,
              ln.text,
              'the line is ${ln.octets} octets long, '
                  '${ln.octets - maxLineOctets} over the limit, and is not folded'),
    ];

List<_Raw> _checkContentLines(IcsDocument doc) {
  final out = <_Raw>[];
  for (final p in doc.props) {
    if (p.noSeparator) {
      out.add(_Raw(RuleCodes.noSeparator, p.line, doc.lineText(p.line),
          'the line carries no colon, so it has no property value'));
      continue;
    }
    // The two faults below are faults of ONE CHARACTER, so each is anchored to
    // the physical line that character is on, not to the line the property
    // starts on. For an unfolded property those are the same line; for a folded
    // one they are not, and reporting the first line meant naming a line whose
    // text does not contain what was reported, and printing it as the excerpt.
    final badName = firstInvalidNameByte(p.rawName);
    if (badName >= 0) {
      final at = p.lineAt(badName);
      out.add(_Raw(
          RuleCodes.badName,
          at,
          doc.lineText(at),
          'the property name "${p.rawName}" is not made only of letters, '
              'digits and hyphens'));
    }
    for (var i = 0; i < p.raw.length; i++) {
      final c = p.raw.codeUnitAt(i);
      if (isControlChar(c)) {
        final at = p.lineAt(i);
        out.add(_Raw(
            RuleCodes.controlChar,
            at,
            doc.lineText(at),
            'the line carries the control character '
                '0x${c.toRadixString(16).toUpperCase().padLeft(2, '0')}'));
        break;
      }
    }
  }
  return out;
}

List<_Raw> _checkStructure(IcsDocument doc) {
  final out = <_Raw>[];
  for (final s in doc.structure) {
    switch (s.kind) {
      case StructureKind.unclosed:
        out.add(_Raw(RuleCodes.unclosed, s.line, doc.lineText(s.line),
            'BEGIN:${s.name} is never closed by a matching END:${s.name}'));
      case StructureKind.unopened:
        out.add(_Raw(RuleCodes.unclosed, s.line, doc.lineText(s.line),
            'END:${s.name} closes a component that was never begun'));
      case StructureKind.mismatched:
        out.add(_Raw(
            RuleCodes.unclosed,
            s.line,
            doc.lineText(s.line),
            'END:${s.name} closes the wrong component: '
                'BEGIN:${s.expected} is the one still open'));
    }
  }

  final first = doc.firstContentLine;
  final last = doc.lastContentLine;
  if (first == null || last == null) {
    out.add(const _Raw(RuleCodes.notVCalendar, 1, '',
        'the file carries no content line at all'));
    return out;
  }
  if (first.text.trim().toUpperCase() != 'BEGIN:VCALENDAR') {
    out.add(_Raw(RuleCodes.notVCalendar, first.line, doc.lineText(first.line),
        'the first content line is not BEGIN:VCALENDAR'));
  }
  if (last.text.trim().toUpperCase() != 'END:VCALENDAR') {
    out.add(_Raw(RuleCodes.notVCalendar, last.line, doc.lineText(last.line),
        'the last content line is not END:VCALENDAR'));
  }
  return out;
}

List<_Raw> _checkDelimiters(IcsDocument doc) {
  final out = <_Raw>[];
  for (final p in doc.props) {
    for (final param in p.params) {
      for (final v in param.values) {
        final at = p.lineAt(v.offset);
        if (v.unterminatedQuote) {
          out.add(_Raw(
              RuleCodes.paramDQuote,
              at,
              doc.lineText(at),
              'the ${param.name} parameter opens a quoted value that the line '
                  'never closes'));
        } else if (v.innerQuote) {
          out.add(_Raw(RuleCodes.paramDQuote, at, doc.lineText(at),
              "the ${param.name} parameter's value carries a double-quote character"));
        }
      }
    }
  }
  return out;
}

// --- the calendar object -----------------------------------------------------

List<_Raw> _checkCalendarProperties(IcsDocument doc) {
  final out = <_Raw>[];
  for (final cal in doc.calendars) {
    if (cal.prop('PRODID') == null) {
      out.add(_Raw(RuleCodes.prodIdMissing, cal.beginLine,
          doc.lineText(cal.beginLine), 'this VCALENDAR carries no PRODID property'));
    }
    if (cal.prop('VERSION') == null) {
      out.add(_Raw(RuleCodes.versionMissing, cal.beginLine,
          doc.lineText(cal.beginLine), 'this VCALENDAR carries no VERSION property'));
    }
    if (cal.children.isEmpty) {
      out.add(_Raw(RuleCodes.noComponent, cal.beginLine,
          doc.lineText(cal.beginLine), 'this VCALENDAR carries no calendar component'));
    }
  }
  return out;
}

List<_Raw> _checkComponents(IcsDocument doc) {
  final out = <_Raw>[];
  for (final root in doc.roots) {
    final hasMethod =
        root.name == 'VCALENDAR' && root.prop('METHOD') != null;
    root.walk((c) {
      out
        ..addAll(_checkRequiredProperties(doc, c, hasMethod))
        ..addAll(_checkRepeatedProperties(doc, c))
        ..addAll(_checkEventTimes(doc, c))
        ..addAll(_checkRecurrence(doc, c));
    });
  }
  return out;
}

List<_Raw> _checkRequiredProperties(
    IcsDocument doc, Component c, bool calendarHasMethod) {
  final out = <_Raw>[];
  if (!_timedComponents.contains(c.name)) {
    return out;
  }
  final uid = c.prop('UID');
  if (uid == null) {
    out.add(_Raw(RuleCodes.uidMissing, c.beginLine, doc.lineText(c.beginLine),
        'this ${c.name} carries no UID property'));
  } else if (!uid.value.contains('@')) {
    out.add(_Raw(RuleCodes.uidNoDomain, uid.line, doc.lineText(uid.line),
        'the UID carries no @ and so no domain identifier on its right-hand side'));
  }
  if (c.prop('DTSTAMP') == null) {
    out.add(_Raw(RuleCodes.dtStampMissing, c.beginLine,
        doc.lineText(c.beginLine), 'this ${c.name} carries no DTSTAMP property'));
  }
  if (c.name == 'VEVENT' && !calendarHasMethod && c.prop('DTSTART') == null) {
    out.add(_Raw(
        RuleCodes.dtStartMissing,
        c.beginLine,
        doc.lineText(c.beginLine),
        'this VEVENT carries no DTSTART, and the calendar specifies no METHOD '
            'that would make it optional'));
  }
  return out;
}

List<_Raw> _checkRepeatedProperties(IcsDocument doc, Component c) {
  final out = <_Raw>[];
  final groups = _onceOnly[c.name];
  if (groups != null) {
    final counts = <String, List<IcsProperty>>{};
    for (final p in c.props) {
      counts.putIfAbsent(p.name, () => <IcsProperty>[]).add(p);
    }
    // Each finding cites the section that defines THIS component and quotes the
    // sentence in it that governs THIS property.
    final repeats = <MapEntry<String, _OnceOnlyGroup>>[];
    for (final g in groups) {
      for (final name in g.names) {
        if ((counts[name] ?? const <IcsProperty>[]).length > 1) {
          repeats.add(MapEntry<String, _OnceOnlyGroup>(name, g));
        }
      }
    }
    repeats.sort((a, b) => a.key.compareTo(b.key));
    for (final r in repeats) {
      final props = counts[r.key]!;
      for (final p in props.skip(1)) {
        out.add(_Raw(
            RuleCodes.propertyRepeated,
            p.line,
            doc.lineText(p.line),
            '${r.key} appears ${props.length} times in this ${c.name}; '
                'the first is on line ${props.first.line}',
            specSection: r.value.section,
            specQuote: r.value.quote));
      }
    }
  }

  // RRULE is not in the once-only list because repeating it is a SHOULD NOT,
  // not a MUST NOT, so it is counted separately under its own rule.
  final rrules = c.propsNamed('RRULE');
  if (rrules.length > 1 &&
      (c.name == 'VEVENT' || c.name == 'VTODO' || c.name == 'VJOURNAL')) {
    for (final p in rrules.skip(1)) {
      out.add(_Raw(
          RuleCodes.rruleRepeated,
          p.line,
          doc.lineText(p.line),
          'RRULE appears ${rrules.length} times in this ${c.name}; '
              'the first is on line ${rrules.first.line}'));
    }
  }
  return out;
}

List<_Raw> _checkEventTimes(IcsDocument doc, Component c) {
  final out = <_Raw>[];
  if (c.name != 'VEVENT') {
    return out;
  }
  final start = c.prop('DTSTART');
  final end = c.prop('DTEND');
  final dur = c.prop('DURATION');

  if (end != null && dur != null) {
    final line = dur.line > end.line ? dur.line : end.line;
    out.add(_Raw(
        RuleCodes.dtEndAndDuration,
        line,
        doc.lineText(line),
        'this VEVENT carries both DTEND (line ${end.line}) and '
            'DURATION (line ${dur.line})'));
  }
  if (start == null || end == null) {
    return out;
  }

  final startForm = classifyTime(start.value);
  final endForm = classifyTime(end.value);
  if (startForm == TimeForm.unknown || endForm == TimeForm.unknown) {
    return out;
  }
  if ((startForm == TimeForm.date) != (endForm == TimeForm.date)) {
    out.add(_Raw(
        RuleCodes.dtEndTypeMismatch,
        end.line,
        doc.lineText(end.line),
        'DTSTART on line ${start.line} is a ${startForm.label} and DTEND here '
            'is a ${endForm.label}'));
    return out;
  }

  final startTZ = start.paramValue('TZID');
  final endTZ = end.paramValue('TZID');
  if (!comparable(startForm, endForm, startTZ, endTZ)) {
    return out;
  }
  if (sortKey(end.value).compareTo(sortKey(start.value)) > 0) {
    return out;
  }
  final relation = sortKey(end.value) == sortKey(start.value)
      ? 'is the same instant as'
      : 'is before';
  out.add(_Raw(
      RuleCodes.dtEndBeforeStart,
      end.line,
      doc.lineText(end.line),
      'DTEND ${end.value} $relation DTSTART ${start.value} '
          'on line ${start.line}'));
  return out;
}

List<_Raw> _checkRecurrence(IcsDocument doc, Component c) {
  final out = <_Raw>[];
  final start = c.prop('DTSTART');
  for (final rr in c.propsNamed('RRULE')) {
    final parts = recurParts(rr.value);
    final until = parts['UNTIL'];
    final hasCount = parts.containsKey('COUNT');
    if (until != null && hasCount) {
      out.add(_Raw(RuleCodes.untilAndCount, rr.line, doc.lineText(rr.line),
          'this RRULE carries both UNTIL and COUNT'));
    }
    if (until == null || start == null) {
      continue;
    }
    final untilForm = classifyTime(until);
    final startForm = classifyTime(start.value);
    if (untilForm == TimeForm.unknown || startForm == TimeForm.unknown) {
      continue;
    }
    if ((untilForm == TimeForm.date) != (startForm == TimeForm.date)) {
      out.add(_Raw(
          RuleCodes.untilTypeMismatch,
          rr.line,
          doc.lineText(rr.line),
          'UNTIL is a ${untilForm.label} and DTSTART on line ${start.line} '
              'is a ${startForm.label}'));
      continue;
    }
    if (untilForm == TimeForm.date) {
      continue;
    }
    final startTZ = start.paramValue('TZID');
    final needsUTC = startForm == TimeForm.utc || startTZ.isNotEmpty;
    if (needsUTC && untilForm != TimeForm.utc) {
      final description = startTZ.isNotEmpty
          ? 'a local time under TZID=$startTZ'
          : startForm.label;
      out.add(_Raw(
          RuleCodes.untilNotUTC,
          rr.line,
          doc.lineText(rr.line),
          'DTSTART on line ${start.line} is $description, so UNTIL must be a '
              'UTC time, and it is ${untilForm.label}'));
    }
  }
  return out;
}

// --- time zones and value forms ---------------------------------------------

List<_Raw> _checkTimeZones(IcsDocument doc) {
  final out = <_Raw>[];
  for (final root in doc.roots) {
    final known = <String>{};
    root.walk((c) {
      if (c.name != 'VTIMEZONE') {
        return;
      }
      final tz = c.prop('TZID');
      if (tz != null) {
        known.add(tz.value.trim().toUpperCase());
      }
    });
    root.walk((c) {
      // STANDARD and DAYLIGHT are where a time zone is DEFINED, so their DTSTART
      // is required to be a local time with no zone reference (section 3.6.5).
      final inZoneDefinition = c.name == 'STANDARD' || c.name == 'DAYLIGHT';
      for (final p in c.props) {
        if (!_timeBearing.contains(p.name) && p.name != 'DTSTAMP') {
          continue;
        }
        out.addAll(_checkTimeValue(doc, p, known, inZoneDefinition));
      }
    });
  }
  return out;
}

List<_Raw> _checkTimeValue(
    IcsDocument doc, IcsProperty p, Set<String> knownZones, bool inZoneDefinition) {
  final out = <_Raw>[];
  // A multi-valued property carries a comma-separated list; the first value is
  // enough to settle the form, and reporting once per value would bury the
  // reader.
  var value = p.value;
  final comma = value.indexOf(',');
  if (comma >= 0) {
    value = value.substring(0, comma);
  }
  final form = classifyTime(value);
  final tzid = p.paramValue('TZID');
  final hasTZID = p.param('TZID') != null;

  if (form == TimeForm.offset) {
    out.add(_Raw(RuleCodes.utcOffset, p.line, doc.lineText(p.line),
        '${p.name} is written with a UTC offset: $value'));
  } else if (form == TimeForm.unknown) {
    if (p.paramValue('VALUE').isEmpty &&
        (p.name == 'DTSTART' ||
            p.name == 'DTEND' ||
            p.name == 'DUE' ||
            p.name == 'DTSTAMP')) {
      out.add(_Raw(RuleCodes.valueNotADate, p.line, doc.lineText(p.line),
          '${p.name} is "$value", which is not a DATE or a DATE-TIME',
          specSection: _secDateTime, specQuote: _quoteDateTime));
    }
    return out;
  } else if (!dateValidDatePart(value)) {
    // Which half is wrong decides both the wording and the citation. A value of
    // 20260201T250000Z names a date that exists; it is the hour that does not,
    // and the hour is section 3.3.12's business.
    out.add(_Raw(
        RuleCodes.valueNotADate,
        p.line,
        doc.lineText(p.line),
        '${p.name} is "$value", whose date part ${value.substring(0, 8)} is '
            'not a date on any calendar',
        specSection: _secDate,
        specQuote: _quoteDate));
  } else if (!dateValidTimePart(value)) {
    out.add(_Raw(
        RuleCodes.valueNotADate,
        p.line,
        doc.lineText(p.line),
        '${p.name} is "$value", whose time of day ${value.substring(9, 15)} is '
            'not a time on any clock',
        specSection: _secTime,
        specQuote: _quoteTime));
  }

  if (p.name == 'DTSTAMP') {
    if (form != TimeForm.utc && form != TimeForm.unknown) {
      out.add(_Raw(
          RuleCodes.dtStampNotUTC,
          p.line,
          doc.lineText(p.line),
          'DTSTAMP is ${form.label}; section 3.8.7.2 requires the UTC form'));
    }
    return out;
  }

  if (hasTZID) {
    if (form == TimeForm.utc || form == TimeForm.date) {
      out.add(_Raw(RuleCodes.tzidOnUTC, p.line, doc.lineText(p.line),
          '${p.name} carries TZID=$tzid and its value is a ${form.label}'));
    }
    // A TZID beginning with a solidus names a globally defined registry rather
    // than a VTIMEZONE in this file, so it is not looked up here.
    if (!tzid.startsWith('/') && !knownZones.contains(tzid.trim().toUpperCase())) {
      out.add(_Raw(RuleCodes.tzidNoVTimezone, p.line, doc.lineText(p.line),
          'TZID=$tzid, and this file carries no VTIMEZONE with that TZID'));
    }
    return out;
  }

  if (form == TimeForm.floating &&
      !inZoneDefinition &&
      (p.name == 'DTSTART' ||
          p.name == 'DTEND' ||
          p.name == 'DUE' ||
          p.name == 'RECURRENCE-ID' ||
          p.name == 'EXDATE' ||
          p.name == 'RDATE')) {
    out.add(_Raw(RuleCodes.floatingTime, p.line, doc.lineText(p.line),
        '${p.name} is $value with no TZID, so it is floating time'));
  }
  return out;
}
