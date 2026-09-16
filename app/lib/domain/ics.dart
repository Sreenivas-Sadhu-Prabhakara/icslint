/// The .ics reader, ported from backend/domain/line.go, property.go,
/// document.go and value.go.
///
/// This is the one deliberate duplication in the app: the browser demo has no Go
/// binary behind it, so it needs the same reader in Dart. It is kept small,
/// pure, and parity-tested against the same fixtures the Go tests use, in
/// test/domain/ and test/data/.
library;

/// How one physical line was terminated.
enum LineBreak {
  crlf('CRLF'),
  lf('LF'),
  cr('CR'),
  none('none');

  const LineBreak(this.label);

  final String label;
}

/// One physical line exactly as it appears in the file, with the 1-based number
/// a text editor would show for it.
class SourceLine {
  const SourceLine(this.number, this.text, this.lineBreak, this.octets);

  final int number;
  final String text;
  final LineBreak lineBreak;

  /// The byte length of [text], which is what section 3.1's 75-octet limit
  /// counts. Not the character count: 40 Devanagari characters are 120 octets.
  final int octets;
}

/// The UTF-8 byte length of a string, without importing dart:convert for it.
int utf8Length(String s) {
  var n = 0;
  for (final rune in s.runes) {
    if (rune <= 0x7F) {
      n += 1;
    } else if (rune <= 0x7FF) {
      n += 2;
    } else if (rune <= 0xFFFF) {
      n += 3;
    } else {
      n += 4;
    }
  }
  return n;
}

/// Breaks [src] into physical lines, keeping the terminator each one used.
///
/// CRLF, LF and CR are all accepted so a file with the wrong terminator is still
/// read and reported on, rather than rejected as one enormous line.
List<SourceLine> splitLines(String src) {
  final out = <SourceLine>[];
  var start = 0;
  var num = 0;
  for (var i = 0; i < src.length; i++) {
    final c = src.codeUnitAt(i);
    if (c == 0x0D) {
      num++;
      var brk = LineBreak.cr;
      final text = src.substring(start, i);
      if (i + 1 < src.length && src.codeUnitAt(i + 1) == 0x0A) {
        brk = LineBreak.crlf;
        i++;
      }
      out.add(SourceLine(num, text, brk, utf8Length(text)));
      start = i + 1;
    } else if (c == 0x0A) {
      num++;
      final text = src.substring(start, i);
      out.add(SourceLine(num, text, LineBreak.lf, utf8Length(text)));
      start = i + 1;
    }
  }
  if (start < src.length) {
    num++;
    final text = src.substring(start);
    out.add(SourceLine(num, text, LineBreak.none, utf8Length(text)));
  }
  return out;
}

/// Records that the text from [start] onwards came from physical line [line],
/// up to the next segment's start. Mirrors `FoldSegment` in
/// backend/domain/line.go.
///
/// Without this, every finding about a folded property was reported against the
/// line the property STARTS on, and the excerpt shown beside it was that first
/// physical line -- so a control character on a continuation line was reported
/// at a line whose text does not contain it, quoting an excerpt with no trace
/// of it.
class FoldSegment {
  const FoldSegment(this.start, this.line);

  final int start;
  final int line;
}

/// One logical line: a physical line plus every continuation folded onto it.
class ContentLine {
  ContentLine(this.line, this.lastLine, this.text, this.folded, this.segments);

  /// The 1-based number of the FIRST physical line. This is the anchor a
  /// finding about the property AS A WHOLE reports.
  int line;
  int lastLine;
  String text;
  bool folded;

  /// Maps offsets in [text] back to the physical lines they were read from.
  List<FoldSegment> segments;

  bool get blank => text.trim().isEmpty;

  /// The physical line the code unit at [off] in [text] was read from.
  int lineAt(int off) {
    var n = line;
    for (final seg in segments) {
      if (off < seg.start) {
        break;
      }
      n = seg.line;
    }
    return n;
  }
}

bool _isContinuation(String text) =>
    text.isNotEmpty && (text[0] == ' ' || text[0] == '\t');

/// Joins folded lines, keeping the first physical line's number as the anchor.
///
/// Exactly one leading SPACE or HTAB is removed from each continuation line, not
/// all of the leading whitespace: section 3.1 says "Any sequence of CRLF
/// followed immediately by a single linear white-space character is ignored".
List<ContentLine> unfold(List<SourceLine> lines) {
  final out = <ContentLine>[];
  for (final ln in lines) {
    if (_isContinuation(ln.text) && out.isNotEmpty) {
      final last = out.last;
      // The offset the continuation's text lands at is the length of what has
      // been joined so far, recorded before it is appended.
      last.segments.add(FoldSegment(last.text.length, ln.number));
      last.text += ln.text.substring(1);
      last.lastLine = ln.number;
      last.folded = true;
      continue;
    }
    out.add(ContentLine(ln.number, ln.number, ln.text, false,
        <FoldSegment>[FoldSegment(0, ln.number)]));
  }
  return out;
}

/// One value of one parameter.
class ParamValue {
  ParamValue(this.text, this.quoted, this.unterminatedQuote, this.innerQuote,
      this.offset);

  /// Where the value begins in the unfolded content line, which is what anchors
  /// a finding about it to the physical line it is written on.
  final int offset;

  final String text;
  final bool quoted;

  /// A quoted-string the line ended inside.
  final bool unterminatedQuote;

  /// A DQUOTE where a value character belongs. Section 3.2: "Property parameter
  /// values MUST NOT contain the DQUOTE character."
  final bool innerQuote;
}

/// One property parameter.
class Param {
  Param(this.name, this.values);

  final String name;
  final List<ParamValue> values;

  String get first => values.isEmpty ? '' : values.first.text;
}

/// One parsed content line.
class IcsProperty {
  IcsProperty({
    required this.line,
    required this.lastLine,
    required this.name,
    required this.rawName,
    required this.params,
    required this.value,
    required this.raw,
    required this.noSeparator,
    required this.folded,
    required this.segments,
  });

  final int line;
  final int lastLine;

  /// The property name, upper-cased: section 3.5 makes names case-insensitive.
  final String name;

  /// The name exactly as written, for quoting back at the reader.
  final String rawName;
  final List<Param> params;
  final String value;
  final String raw;

  /// True when the line carried no unquoted colon at all.
  final bool noSeparator;
  final bool folded;

  /// Maps offsets in [raw] back to physical lines. See [lineAt].
  final List<FoldSegment> segments;

  /// The physical line the code unit at [off] in [raw] was read from.
  ///
  /// For a property written on one line this is always [line]. For a folded one
  /// it is the continuation line the code unit is actually on, which is what a
  /// finding about a single character has to report.
  int lineAt(int off) {
    var n = line;
    for (final seg in segments) {
      if (off < seg.start) {
        break;
      }
      n = seg.line;
    }
    return n;
  }

  Param? param(String name) {
    final want = name.toUpperCase();
    for (final p in params) {
      if (p.name == want) {
        return p;
      }
    }
    return null;
  }

  String paramValue(String name) => param(name)?.first ?? '';
}

/// Reads one unfolded content line.
///
/// A single left-to-right pass, because the delimiters are context-sensitive: a
/// colon inside a quoted parameter value does not end the parameter list, which
/// is exactly the case a split-on-the-first-colon parser gets wrong.
IcsProperty parseProperty(ContentLine c) {
  final s = c.text;
  var i = 0;
  while (i < s.length && s[i] != ';' && s[i] != ':') {
    i++;
  }
  final rawName = s.substring(0, i);
  final params = <Param>[];

  while (i < s.length && s[i] == ';') {
    i++;
    final start = i;
    while (i < s.length && s[i] != '=' && s[i] != ';' && s[i] != ':') {
      i++;
    }
    final paramName = s.substring(start, i).toUpperCase();
    final values = <ParamValue>[];
    if (i < s.length && s[i] == '=') {
      i++;
      while (true) {
        final parsed = _parseParamValue(s, i);
        values.add(parsed.value);
        i = parsed.next;
        if (i < s.length && s[i] == ',') {
          i++;
          continue;
        }
        break;
      }
    }
    params.add(Param(paramName, values));
  }

  if (i < s.length && s[i] == ':') {
    return IcsProperty(
      line: c.line,
      lastLine: c.lastLine,
      name: rawName.toUpperCase(),
      rawName: rawName,
      params: params,
      value: s.substring(i + 1),
      raw: s,
      noSeparator: false,
      folded: c.folded,
      segments: c.segments,
    );
  }
  return IcsProperty(
    line: c.line,
    lastLine: c.lastLine,
    name: rawName.toUpperCase(),
    rawName: rawName,
    params: params,
    value: '',
    raw: s,
    noSeparator: true,
    folded: c.folded,
    segments: c.segments,
  );
}

class _ParsedValue {
  const _ParsedValue(this.value, this.next);

  final ParamValue value;
  final int next;
}

_ParsedValue _parseParamValue(String s, int i) {
  final offset = i;
  if (i < s.length && s[i] == '"') {
    i++;
    final buf = StringBuffer();
    var closed = false;
    while (i < s.length) {
      if (s[i] == '"') {
        i++;
        closed = true;
        break;
      }
      buf.write(s[i]);
      i++;
    }
    var text = buf.toString();
    var innerQuote = false;
    if (closed && i < s.length && s[i] != ',' && s[i] != ';' && s[i] != ':') {
      innerQuote = true;
      final start = i;
      while (i < s.length && s[i] != ',' && s[i] != ';' && s[i] != ':') {
        i++;
      }
      text = '$text"${s.substring(start, i)}';
    }
    return _ParsedValue(
        ParamValue(text, true, !closed, innerQuote, offset), i);
  }
  final start = i;
  var innerQuote = false;
  while (i < s.length && s[i] != ',' && s[i] != ';' && s[i] != ':') {
    if (s[i] == '"') {
      innerQuote = true;
    }
    i++;
  }
  return _ParsedValue(
      ParamValue(s.substring(start, i), false, false, innerQuote, offset), i);
}

/// Whether a property name is made only of the characters section 3.1 allows:
/// "iana-token = 1*(ALPHA / DIGIT / "-")".
bool validName(String name) => firstInvalidNameByte(name) < 0;

/// The index of the first code unit of [name] that a property name may not
/// carry, or -1 when every one is allowed. An empty name answers 0.
///
/// The index is what lets a finding about a name be anchored to the physical
/// line the offending character is on, which for a folded property is not
/// necessarily the line the name starts on.
int firstInvalidNameByte(String name) {
  if (name.isEmpty) {
    return 0;
  }
  for (var i = 0; i < name.length; i++) {
    final c = name.codeUnitAt(i);
    final ok = (c >= 0x41 && c <= 0x5A) ||
        (c >= 0x61 && c <= 0x7A) ||
        (c >= 0x30 && c <= 0x39) ||
        c == 0x2D;
    if (!ok) {
      return i;
    }
  }
  return -1;
}

/// Whether [c] is one of the characters section 3.1 excludes from every value:
/// "CONTROL = %x00-08 / %x0A-1F / %x7F ; All the controls except HTAB".
bool isControlChar(int c) =>
    c <= 0x08 || (c >= 0x0A && c <= 0x1F) || c == 0x7F;

/// The three ways BEGIN and END can fail to pair up.
enum StructureKind { unclosed, unopened, mismatched }

class StructureProblem {
  const StructureProblem(this.kind, this.line, this.name, this.expected);

  final StructureKind kind;
  final int line;
  final String name;
  final String expected;
}

/// One BEGIN/END block.
class Component {
  Component(this.name, this.beginLine, this.parent);

  final String name;
  final int beginLine;

  /// The line the matching END is on, or 0 when there is none.
  int endLine = 0;
  final Component? parent;
  final List<IcsProperty> props = <IcsProperty>[];
  final List<Component> children = <Component>[];

  IcsProperty? prop(String name) {
    final want = name.toUpperCase();
    for (final p in props) {
      if (p.name == want) {
        return p;
      }
    }
    return null;
  }

  List<IcsProperty> propsNamed(String name) {
    final want = name.toUpperCase();
    return props.where((p) => p.name == want).toList(growable: false);
  }

  Component? child(String name) {
    final want = name.toUpperCase();
    for (final c in children) {
      if (c.name == want) {
        return c;
      }
    }
    return null;
  }

  void walk(void Function(Component) fn) {
    fn(this);
    for (final c in children) {
      c.walk(fn);
    }
  }
}

/// A whole .ics file after parsing.
class IcsDocument {
  IcsDocument(this.lines, this.content);

  final List<SourceLine> lines;
  final List<ContentLine> content;
  final List<IcsProperty> props = <IcsProperty>[];
  final List<Component> roots = <Component>[];
  final List<StructureProblem> structure = <StructureProblem>[];
  final List<IcsProperty> stray = <IcsProperty>[];

  List<Component> get calendars =>
      roots.where((r) => r.name == 'VCALENDAR').toList(growable: false);

  ContentLine? get firstContentLine {
    for (final c in content) {
      if (!c.blank) {
        return c;
      }
    }
    return null;
  }

  ContentLine? get lastContentLine {
    for (var i = content.length - 1; i >= 0; i--) {
      if (!content[i].blank) {
        return content[i];
      }
    }
    return null;
  }

  String lineText(int number) {
    if (number < 1 || number > lines.length) {
      return '';
    }
    return lines[number - 1].text;
  }
}

/// Reads a whole .ics file.
IcsDocument parseIcs(String src) {
  final lines = splitLines(src);
  final doc = IcsDocument(lines, unfold(lines));
  final stack = <Component>[];

  for (final c in doc.content) {
    if (c.blank) {
      continue;
    }
    final p = parseProperty(c);
    doc.props.add(p);

    if (p.name == 'BEGIN' && !p.noSeparator) {
      final comp = Component(
        p.value.trim().toUpperCase(),
        p.line,
        stack.isEmpty ? null : stack.last,
      );
      if (stack.isEmpty) {
        doc.roots.add(comp);
      } else {
        stack.last.children.add(comp);
      }
      stack.add(comp);
      continue;
    }
    if (p.name == 'END' && !p.noSeparator) {
      final name = p.value.trim().toUpperCase();
      if (stack.isEmpty) {
        doc.structure
            .add(StructureProblem(StructureKind.unopened, p.line, name, ''));
        continue;
      }
      final open = stack.last;
      if (open.name != name) {
        doc.structure.add(
            StructureProblem(StructureKind.mismatched, p.line, name, open.name));
        continue;
      }
      open.endLine = p.line;
      stack.removeLast();
      continue;
    }
    if (stack.isEmpty) {
      doc.stray.add(p);
      continue;
    }
    stack.last.props.add(p);
  }

  // Innermost first, which is the order a reader fixes them in.
  for (var i = stack.length - 1; i >= 0; i--) {
    doc.structure.add(
        StructureProblem(StructureKind.unclosed, stack[i].beginLine, stack[i].name, ''));
  }
  return doc;
}

/// Which of section 3.3.5's three DATE-TIME forms a value is written in, plus
/// the two forms that are not valid there.
enum TimeForm {
  unknown('not a date or date-time'),
  date('DATE'),
  floating('DATE-TIME, local time with no time zone'),
  utc('DATE-TIME in UTC'),
  offset('DATE-TIME with a UTC offset');

  const TimeForm(this.label);

  final String label;

  bool get isDateTime =>
      this == TimeForm.floating || this == TimeForm.utc || this == TimeForm.offset;
}

bool _allDigits(String s) {
  if (s.isEmpty) {
    return false;
  }
  for (var i = 0; i < s.length; i++) {
    final c = s.codeUnitAt(i);
    if (c < 0x30 || c > 0x39) {
      return false;
    }
  }
  return true;
}

/// Reads one property value and says which form it is written in. Shape only:
/// whether 20261301 is a real date is [dateValid]'s question.
TimeForm classifyTime(String value) {
  final v = value.trim();
  final head = v.length < 8 ? v : v.substring(0, 8);
  if (!_allDigits(head) || v.length < 8) {
    return TimeForm.unknown;
  }
  if (v.length == 8) {
    return TimeForm.date;
  }
  if (v[8] != 'T' || v.length < 15 || !_allDigits(v.substring(9, 15))) {
    return TimeForm.unknown;
  }
  if (v.length == 15) {
    return TimeForm.floating;
  }
  if (v.length == 16 && v[15] == 'Z') {
    return TimeForm.utc;
  }
  if (v.length == 20 &&
      (v[15] == '+' || v[15] == '-') &&
      _allDigits(v.substring(16, 20))) {
    return TimeForm.offset;
  }
  return TimeForm.unknown;
}

int _daysInMonth(int year, int month) {
  switch (month) {
    case 1:
    case 3:
    case 5:
    case 7:
    case 8:
    case 10:
    case 12:
      return 31;
    case 4:
    case 6:
    case 9:
    case 11:
      return 30;
    case 2:
      final leap = year % 4 == 0 && (year % 100 != 0 || year % 400 == 0);
      return leap ? 29 : 28;
    default:
      return 0;
  }
}

/// Whether the leading date part names a real calendar date, and the time part a
/// real time of day. This is the semantic check the shape check cannot make.
///
/// It is the conjunction of the two halves below, which are separate because
/// the two halves are separate in RFC 5545 as well: the date part is section
/// 3.3.4's and the time of day is section 3.3.12's, and a finding has to say
/// which of them the value broke and quote that one.
bool dateValid(String value) =>
    dateValidDatePart(value) && dateValidTimePart(value);

/// Whether the leading eight digits name a real calendar date. Section 3.3.4.
bool dateValidDatePart(String value) {
  final v = value.trim();
  if (classifyTime(v) == TimeForm.unknown) {
    return false;
  }
  final year = int.parse(v.substring(0, 4));
  final month = int.parse(v.substring(4, 6));
  final day = int.parse(v.substring(6, 8));
  if (year < 1900 || year > 2999) {
    return false;
  }
  if (month < 1 || month > 12) {
    return false;
  }
  return day >= 1 && day <= _daysInMonth(year, month);
}

/// Whether the time of day is a real one. A DATE has no time part, so it
/// passes. Section 3.3.12.
bool dateValidTimePart(String value) {
  final v = value.trim();
  final form = classifyTime(v);
  if (form == TimeForm.unknown) {
    return false;
  }
  if (!form.isDateTime) {
    return true;
  }
  final hour = int.parse(v.substring(9, 11));
  final minute = int.parse(v.substring(11, 13));
  final second = int.parse(v.substring(13, 15));
  // Second 60 is a leap second and is a real value in this format.
  return hour <= 23 && minute <= 59 && second <= 60;
}

/// Renders a DATE or DATE-TIME value as a string that sorts in calendar order
/// within one form.
String sortKey(String value) {
  final v = value.trim();
  if (classifyTime(v) == TimeForm.date) {
    return '${v}T000000';
  }
  return v.length >= 15 ? v.substring(0, 15) : v;
}

/// Whether two time-bearing values can be ordered offline.
///
/// Two values under DIFFERENT time zone references cannot: ordering them needs
/// the offset rules for both zones on those dates, and this app has no time zone
/// database and makes no network call, so it says nothing rather than guessing.
bool comparable(TimeForm a, TimeForm b, String aTZID, String bTZID) {
  if (a != b) {
    return false;
  }
  switch (a) {
    case TimeForm.utc:
    case TimeForm.date:
      return true;
    case TimeForm.floating:
      return aTZID.toLowerCase() == bTZID.toLowerCase();
    default:
      return false;
  }
}

/// Splits an RRULE value into its rule parts, upper-casing the part names.
Map<String, String> recurParts(String value) {
  final out = <String, String>{};
  for (final part in value.split(';')) {
    if (part.isEmpty) {
      continue;
    }
    final i = part.indexOf('=');
    if (i < 0) {
      continue;
    }
    out[part.substring(0, i).trim().toUpperCase()] =
        part.substring(i + 1).trim();
  }
  return out;
}
