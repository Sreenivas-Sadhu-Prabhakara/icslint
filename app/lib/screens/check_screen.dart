import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/finding_card.dart';

/// Screen one: put a .ics file in, get the report out.
///
/// The file goes in as text because this is a page in a browser as well as a
/// window on a machine, and pasting an export is the one thing that works in
/// both. Nothing here uploads anything: in the browser build the whole checker
/// is in the page, and against the real binary the text goes to localhost.
class CheckScreen extends StatefulWidget {
  const CheckScreen({
    required this.client,
    required this.rulesRevision,
    required this.onReportSaved,
    super.key,
  });

  final ApiClient client;

  /// Bumped when the corpus is edited, so a report is never left on screen from
  /// rules that have since changed.
  final int rulesRevision;

  final VoidCallback onReportSaved;

  @override
  State<CheckScreen> createState() => _CheckScreenState();
}

class _CheckScreenState extends State<CheckScreen> {
  final TextEditingController _source = TextEditingController();
  final TextEditingController _filename =
      TextEditingController(text: 'calendar.ics');
  final TextEditingController _reference = TextEditingController();
  final TextEditingController _title = TextEditingController();

  Report? _report;
  bool _checking = false;
  bool _saving = false;
  String? _error;
  Map<String, String> _fieldErrors = <String, String>{};
  String? _saved;

  @override
  void didUpdateWidget(CheckScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.rulesRevision != widget.rulesRevision && _report != null) {
      // The rules changed under the report, so the report is no longer what
      // this app would say about the file. Clear it rather than leave it.
      setState(() {
        _report = null;
        _saved = null;
      });
    }
  }

  @override
  void dispose() {
    _source.dispose();
    _filename.dispose();
    _reference.dispose();
    _title.dispose();
    super.dispose();
  }

  Future<void> _check() async {
    setState(() {
      _checking = true;
      _error = null;
      _fieldErrors = <String, String>{};
      _saved = null;
    });
    try {
      final report = await widget.client.check(
        filename: _filename.text,
        source: _source.text,
      );
      if (!mounted) {
        return;
      }
      setState(() {
        _report = report;
        _checking = false;
      });
    } on ApiException catch (e) {
      if (!mounted) {
        return;
      }
      setState(() {
        _checking = false;
        _fieldErrors = e.fieldErrors;
        _error = e.toString();
      });
    }
  }

  Future<void> _save() async {
    setState(() {
      _saving = true;
      _error = null;
      _fieldErrors = <String, String>{};
    });
    final today = DateTime.now();
    final date = '${today.year.toString().padLeft(4, '0')}-'
        '${today.month.toString().padLeft(2, '0')}-'
        '${today.day.toString().padLeft(2, '0')}';
    try {
      final scan = await widget.client.createScan(ScanDraft(
        reference: _reference.text,
        title: _title.text,
        filename: _filename.text,
        scanDate: date,
        source: _source.text,
      ));
      if (!mounted) {
        return;
      }
      setState(() {
        _saving = false;
        _saved = scan.reference;
        _reference.clear();
        _title.clear();
      });
      widget.onReportSaved();
    } on ApiException catch (e) {
      if (!mounted) {
        return;
      }
      setState(() {
        _saving = false;
        _fieldErrors = e.fieldErrors;
        _error = e.toString();
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    final report = _report;

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      children: <Widget>[
        Text(
          'Check a calendar file',
          style: TextStyle(
            color: palette.onSurface,
            fontSize: 22,
            fontWeight: FontWeight.w700,
          ),
        ),
        const SizedBox(height: 4),
        Text(
          'Paste the contents of a .ics file. Every finding is quoted to the '
          'section of RFC 5545 it comes from and points at the line in your '
          'file.',
          style: TextStyle(color: palette.mutedText),
        ),
        const SizedBox(height: 16),
        TextField(
          key: const Key('filename-field'),
          controller: _filename,
          decoration: InputDecoration(
            labelText: 'File name',
            helperText: 'A label for the report. Nothing is opened from disk.',
            errorText: _fieldErrors['filename'],
          ),
        ),
        const SizedBox(height: 12),
        TextField(
          key: const Key('source-field'),
          controller: _source,
          minLines: 8,
          maxLines: 18,
          style: quotedLineStyle.copyWith(color: palette.codeText),
          decoration: InputDecoration(
            labelText: 'The file',
            alignLabelWithHint: true,
            errorText: _fieldErrors['source'],
          ),
        ),
        const SizedBox(height: 12),
        Row(
          children: <Widget>[
            FilledButton(
              key: const Key('check-button'),
              onPressed: _checking ? null : _check,
              child: Text(_checking ? 'Checking…' : 'Check it'),
            ),
          ],
        ),
        if (_error != null && report == null) ...<Widget>[
          const SizedBox(height: 12),
          ErrorPanel(message: _error!, onRetry: _check),
        ],
        if (report != null) ...<Widget>[
          const SizedBox(height: 20),
          ReportSummary(report: report),
          const SizedBox(height: 8),
          for (final finding in report.findings) FindingCard(finding: finding),
          if (!report.tooLarge && !report.truncated) ...<Widget>[
            const SizedBox(height: 16),
            _SaveBox(
              reference: _reference,
              title: _title,
              fieldErrors: _fieldErrors,
              saving: _saving,
              savedReference: _saved,
              onSave: _save,
            ),
          ],
        ],
      ],
    );
  }
}

/// The form that keeps a report. It is deliberately below the report: a reader
/// looks at what was found first and decides afterwards whether it is worth
/// keeping.
class _SaveBox extends StatelessWidget {
  const _SaveBox({
    required this.reference,
    required this.title,
    required this.fieldErrors,
    required this.saving,
    required this.savedReference,
    required this.onSave,
  });

  final TextEditingController reference;
  final TextEditingController title;
  final Map<String, String> fieldErrors;
  final bool saving;
  final String? savedReference;
  final VoidCallback onSave;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              'Keep this report',
              style: TextStyle(
                color: palette.onSurface,
                fontSize: 16,
                fontWeight: FontWeight.w700,
              ),
            ),
            const SizedBox(height: 4),
            Text(
              'A saved report keeps the file it was made from and the wording '
              'the rules had on the day. Editing a rule afterwards changes what '
              'the next report says, never this one.',
              style: TextStyle(color: palette.mutedText),
            ),
            const SizedBox(height: 12),
            TextField(
              key: const Key('reference-field'),
              controller: reference,
              decoration: InputDecoration(
                labelText: 'Reference',
                helperText: 'Your own name for it, so you can find it again.',
                errorText: fieldErrors['reference'],
              ),
            ),
            const SizedBox(height: 12),
            TextField(
              key: const Key('title-field'),
              controller: title,
              decoration: InputDecoration(
                labelText: 'Title',
                errorText: fieldErrors['title'],
              ),
            ),
            const SizedBox(height: 12),
            Row(
              children: <Widget>[
                FilledButton(
                  key: const Key('save-button'),
                  onPressed: saving ? null : onSave,
                  child: Text(saving ? 'Saving…' : 'Save the report'),
                ),
                const SizedBox(width: 12),
                if (savedReference != null)
                  Expanded(
                    child: Text(
                      'Saved as $savedReference.',
                      style: TextStyle(
                        color: palette.ownChipText,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
