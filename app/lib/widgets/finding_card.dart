import 'package:flutter/material.dart';

import '../domain/models.dart';
import '../theme.dart';
import 'provenance_chip.dart';

/// One finding, with everything a reader needs to act on it and nothing they
/// have to take on trust:
///
///   * the line in their file, and the line itself;
///   * what the checker actually found there;
///   * what RFC 5545 requires, quoted, with the section it is in;
///   * what the violation leaves undecided.
///
/// It says nothing about what any other program does with the file. That is a
/// claim this app cannot test offline and would stop being true without anyone
/// noticing.
class FindingCard extends StatelessWidget {
  const FindingCard({required this.finding, super.key});

  final Finding finding;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Wrap(
              spacing: 8,
              runSpacing: 6,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: <Widget>[
                Text(
                  'line ${finding.line}',
                  style: figureStyle.copyWith(color: palette.onSurface),
                ),
                TierBadge(tier: finding.tier),
                Text(
                  finding.ruleCode,
                  style: TextStyle(
                    color: palette.mutedText,
                    fontWeight: FontWeight.w600,
                    fontFamily: 'monospace',
                    fontFamilyFallback: const <String>['Courier New'],
                  ),
                ),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              finding.detail,
              style: TextStyle(color: palette.onSurface, fontSize: 15),
            ),
            const SizedBox(height: 10),
            QuotedLine(lineNumber: finding.line, text: finding.excerpt),
            const SizedBox(height: 10),
            if (finding.ruleTitle.isNotEmpty)
              _Labelled(
                label: 'The rule',
                value: finding.ruleTitle,
              ),
            if (finding.specQuote.isNotEmpty)
              _Labelled(
                label: finding.specReference.isEmpty
                    ? 'The specification says'
                    : finding.specReference,
                value: '“${finding.specQuote}”',
              ),
            if (finding.ambiguity.isNotEmpty)
              _Labelled(
                label: 'What this leaves undecided',
                value: finding.ambiguity,
              ),
            Text(
              'Severity: ${finding.tier.label}',
              style: TextStyle(color: palette.mutedText, fontSize: 13),
            ),
          ],
        ),
      ),
    );
  }
}

class _Labelled extends StatelessWidget {
  const _Labelled({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(
            label,
            style: TextStyle(
              color: palette.mutedText,
              fontSize: 12,
              fontWeight: FontWeight.w700,
              letterSpacing: 0.3,
            ),
          ),
          const SizedBox(height: 2),
          Text(value, style: TextStyle(color: palette.onSurface, fontSize: 14)),
        ],
      ),
    );
  }
}

/// The header above a list of findings: how many there are, over how many lines,
/// against how many rules, and how they land across the four tiers.
///
/// It also carries the two states that are not "here is the list": a file the
/// checker did not read because it was over the size limit, and a list that was
/// cut at the findings cap. Either one shown as an ordinary report would be a
/// short answer presented as the whole one.
class ReportSummary extends StatelessWidget {
  const ReportSummary({required this.report, super.key});

  final Report report;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);

    if (report.tooLarge) {
      return Card(
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Text(
                'This file was not read.',
                style: TextStyle(
                  color: palette.noticeText,
                  fontWeight: FontWeight.w700,
                  fontSize: 16,
                ),
              ),
              const SizedBox(height: 6),
              Text(
                'It is ${report.sizeBytes} bytes and the limit in the settings '
                'is ${report.limitBytes}. Nothing here says the file is clean, '
                'because nothing looked at it.',
                style: TextStyle(color: palette.onSurface),
              ),
            ],
          ),
        ),
      );
    }

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(14),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Text(
              report.clean
                  ? 'Nothing found in ${report.filename}.'
                  : '${report.findingCount} '
                      '${report.findingCount == 1 ? 'finding' : 'findings'} '
                      'in ${report.filename}.',
              style: TextStyle(
                color: palette.onSurface,
                fontSize: 17,
                fontWeight: FontWeight.w700,
              ),
            ),
            const SizedBox(height: 4),
            Text(
              '${report.lineCount} '
              '${report.lineCount == 1 ? 'line' : 'lines'}, checked against '
              '${report.rulesConsidered} active '
              '${report.rulesConsidered == 1 ? 'rule' : 'rules'}.',
              style: TextStyle(color: palette.mutedText),
            ),
            if (!report.clean) ...<Widget>[
              const SizedBox(height: 10),
              for (final count in report.tierCounts)
                if (count.count > 0)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 4),
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        SizedBox(
                          width: 32,
                          child: Text(
                            '${count.count}',
                            textAlign: TextAlign.right,
                            style:
                                figureStyle.copyWith(color: palette.onSurface),
                          ),
                        ),
                        const SizedBox(width: 10),
                        Expanded(
                          child: Text(
                            count.tier.label,
                            style: TextStyle(color: palette.onSurface),
                          ),
                        ),
                      ],
                    ),
                  ),
            ],
            if (report.truncated) ...<Widget>[
              const SizedBox(height: 8),
              Text(
                'The list stops at ${report.truncatedAt} findings, which is '
                'where the setting is. There are more.',
                style: TextStyle(
                  color: palette.noticeText,
                  fontWeight: FontWeight.w600,
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}
