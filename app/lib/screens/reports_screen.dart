import 'dart:async';

import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/finding_card.dart';
import '../widgets/provenance_chip.dart';

/// Screen three: the reports that were kept.
///
/// A saved report holds the file it was made from and the words the rules had on
/// the day it was made. That is why editing a rule does not rewrite it: a report
/// somebody has already acted on must not change under them.
class ReportsScreen extends StatefulWidget {
  const ReportsScreen({
    required this.client,
    required this.reportsRevision,
    super.key,
  });

  final ApiClient client;

  /// Bumped when a report is saved, so this list reloads.
  final int reportsRevision;

  @override
  State<ReportsScreen> createState() => _ReportsScreenState();
}

class _ReportsScreenState extends State<ReportsScreen> {
  List<Scan>? _scans;
  String? _error;

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  @override
  void didUpdateWidget(ReportsScreen oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.reportsRevision != widget.reportsRevision) {
      unawaited(_load());
    }
  }

  Future<void> _load() async {
    setState(() => _error = null);
    try {
      final scans = await widget.client.listScans();
      if (!mounted) {
        return;
      }
      setState(() => _scans = scans);
    } on ApiException catch (e) {
      if (!mounted) {
        return;
      }
      setState(() => _error = e.toString());
    }
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    final scans = _scans;
    final error = _error;

    if (scans == null) {
      if (error != null) {
        return ErrorPanel(message: error, onRetry: _load);
      }
      return const Center(child: CircularProgressIndicator());
    }

    final anySample = scans.any((s) => s.isSample);

    return Column(
      children: <Widget>[
        if (anySample) const SampleDataBanner(),
        Expanded(
          child: ListView(
            padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
            children: <Widget>[
              Text(
                'Saved reports',
                style: TextStyle(
                  color: palette.onSurface,
                  fontSize: 22,
                  fontWeight: FontWeight.w700,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                scans.isEmpty
                    ? 'Nothing saved yet. Check a file and keep the report if '
                        'it is worth keeping.'
                    : '${scans.length} kept, newest first.',
                style: TextStyle(color: palette.mutedText),
              ),
              const SizedBox(height: 12),
              for (final scan in scans)
                Card(
                  key: Key('scan-${scan.reference}'),
                  child: ListTile(
                    title: Text(
                      scan.title,
                      style: TextStyle(
                        color: palette.onSurface,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    subtitle: Text(
                      '${scan.reference} · ${scan.filename} · ${scan.scanDate}'
                      '${scan.isSample ? ' · made up' : ''}',
                      style: TextStyle(color: palette.mutedText),
                    ),
                    trailing: Text(
                      '${scan.findingCount}',
                      style: figureStyle.copyWith(color: palette.onSurface),
                    ),
                    onTap: () => unawaited(_open(scan)),
                  ),
                ),
            ],
          ),
        ),
      ],
    );
  }

  Future<void> _open(Scan summary) async {
    try {
      final full = await widget.client.getScan(summary.id);
      if (!mounted) {
        return;
      }
      await Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => ReportDetailScreen(scan: full),
        ),
      );
    } on ApiException catch (e) {
      if (!mounted) {
        return;
      }
      setState(() => _error = e.toString());
    }
  }
}

/// One saved report, in full: the findings it carried and the file it was made
/// from.
class ReportDetailScreen extends StatelessWidget {
  const ReportDetailScreen({required this.scan, super.key});

  final Scan scan;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Scaffold(
      appBar: AppBar(title: Text(scan.reference)),
      body: Column(
        children: <Widget>[
          if (scan.isSample) const SampleDataBanner(),
          Expanded(
            child: ListView(
              padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
              children: <Widget>[
                Text(
                  scan.title,
                  style: TextStyle(
                    color: palette.onSurface,
                    fontSize: 20,
                    fontWeight: FontWeight.w700,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  '${scan.filename} · checked ${scan.scanDate} · '
                  '${scan.lineCount} '
                  '${scan.lineCount == 1 ? 'line' : 'lines'} · '
                  '${scan.findingCount} '
                  '${scan.findingCount == 1 ? 'finding' : 'findings'}',
                  style: TextStyle(color: palette.mutedText),
                ),
                const SizedBox(height: 16),
                if (scan.findings.isEmpty)
                  Card(
                    child: Padding(
                      padding: const EdgeInsets.all(14),
                      child: Text(
                        'This file broke none of the rules that were in use '
                        'when it was checked.',
                        style: TextStyle(color: palette.onSurface),
                      ),
                    ),
                  ),
                for (final finding in scan.findings)
                  FindingCard(finding: finding),
                const SizedBox(height: 16),
                Text(
                  'The file, as it was saved',
                  style: TextStyle(
                    color: palette.onSurface,
                    fontSize: 16,
                    fontWeight: FontWeight.w700,
                  ),
                ),
                const SizedBox(height: 8),
                for (var i = 0; i < _lines(scan.sourceText).length; i++)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 2),
                    child: QuotedLine(
                      lineNumber: i + 1,
                      text: _lines(scan.sourceText)[i],
                    ),
                  ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  /// The file split into the same physical lines the findings are anchored to,
  /// so the number beside a line here is the number a finding points at.
  static List<String> _lines(String src) {
    final out = <String>[];
    var start = 0;
    for (var i = 0; i < src.length; i++) {
      final c = src.codeUnitAt(i);
      if (c == 0x0D) {
        out.add(src.substring(start, i));
        if (i + 1 < src.length && src.codeUnitAt(i + 1) == 0x0A) {
          i++;
        }
        start = i + 1;
      } else if (c == 0x0A) {
        out.add(src.substring(start, i));
        start = i + 1;
      }
    }
    if (start < src.length) {
      out.add(src.substring(start));
    }
    return out;
  }
}
