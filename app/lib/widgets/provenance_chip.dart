import 'package:flutter/material.dart';

import '../domain/models.dart';
import '../theme.dart';

/// Says, on screen, whether a rule is still exactly as this app shipped it or a
/// judgement somebody here has made.
///
/// This is the reference-seed provenance rule surfacing in the interface. A
/// severity somebody changed and one that arrived in the box are different
/// things, and showing them side by side with no way to tell them apart would
/// let one be read as the other.
class ProvenanceChip extends StatelessWidget {
  const ProvenanceChip({required this.source, super.key});

  final Source source;

  /// The words on the chip. They are also what the tests look for, so the
  /// wording cannot drift without a test noticing.
  static const String defaultLabel = 'As shipped';
  static const String ownLabel = 'Your grading';

  /// The sentence under a shipped rule, spelled out rather than implied.
  static const String defaultExplanation =
      'Shipped severity — change it and this app will never overwrite it.';

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    final isDefault = source.isDefault;
    final background =
        isDefault ? palette.defaultChipBackground : palette.ownChipBackground;
    final foreground =
        isDefault ? palette.defaultChipText : palette.ownChipText;

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
      decoration: BoxDecoration(
        color: background,
        borderRadius: BorderRadius.circular(999),
        border: Border.all(color: foreground),
      ),
      child: Text(
        isDefault ? defaultLabel : ownLabel,
        style: TextStyle(
          color: foreground,
          fontSize: 12,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

/// The banner that stays up while made-up reports are on screen.
///
/// It goes away when the sample rows do, and not before: a demonstration that
/// looks like somebody's real files is a false claim, whatever the copy
/// underneath says.
class SampleDataBanner extends StatelessWidget {
  const SampleDataBanner({super.key});

  /// What the banner says, and only what the app can actually do.
  static const String message =
      'SAMPLE DATA — the reports marked $sampleReferencePrefix are made up, and '
      'so are the .ics files they were produced from. They are here because '
      'this copy was started with --seed=demo.';

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
      color: palette.sampleBannerBackground,
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Icon(Icons.info_outline, size: 18, color: palette.sampleBannerText),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              message,
              style: TextStyle(
                color: palette.sampleBannerText,
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// A tier, rendered as a badge with its one-word name and its full wording
/// underneath wherever there is room.
///
/// The badge is never colour alone: the word is the label. A reader who cannot
/// tell the fills apart still reads "time", "must", "should" or "syntax".
class TierBadge extends StatelessWidget {
  const TierBadge({required this.tier, super.key});

  final Tier tier;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
      decoration: BoxDecoration(
        color: palette.codeBackground,
        borderRadius: BorderRadius.circular(4),
        border: Border.all(color: palette.border),
      ),
      child: Text(
        tier.short,
        style: TextStyle(
          color: palette.onSurface,
          fontSize: 12,
          fontWeight: FontWeight.w700,
          letterSpacing: 0.4,
        ),
      ),
    );
  }
}

/// One line quoted out of the file, with its number in the gutter.
///
/// The number is the whole point of the widget: a finding that does not say
/// which line it is about is a finding the reader has to go looking for, and a
/// number that points at the wrong line is worse than none.
class QuotedLine extends StatelessWidget {
  const QuotedLine({required this.lineNumber, required this.text, super.key});

  final int lineNumber;
  final String text;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Container(
      width: double.infinity,
      decoration: BoxDecoration(
        color: palette.codeBackground,
        borderRadius: BorderRadius.circular(6),
        border: Border.all(color: palette.border),
      ),
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          SizedBox(
            width: 44,
            child: Text(
              '$lineNumber',
              textAlign: TextAlign.right,
              style: quotedLineStyle.copyWith(
                color: palette.gutterText,
                fontFeatures: const <FontFeature>[FontFeature.tabularFigures()],
              ),
            ),
          ),
          const SizedBox(width: 10),
          Expanded(
            child: SelectableText(
              text.isEmpty ? '(the line is empty)' : text,
              style: quotedLineStyle.copyWith(color: palette.codeText),
            ),
          ),
        ],
      ),
    );
  }
}
