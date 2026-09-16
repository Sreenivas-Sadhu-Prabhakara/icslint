import 'dart:async';

import 'package:flutter/material.dart';

import '../data/api_client.dart';
import '../domain/models.dart';
import '../theme.dart';
import '../widgets/error_panel.dart';
import '../widgets/provenance_chip.dart';

/// Screen two: the rule book.
///
/// This is the product. Every rule carries the sentence from RFC 5545 it is
/// drawn from, the section it is in, and what a file breaking it leaves
/// undecided. The severity is editable and the rule can be retired, and both are
/// permanent: once a row is yours, no later version of this app overwrites it.
class RuleBookScreen extends StatefulWidget {
  const RuleBookScreen({
    required this.client,
    required this.onChanged,
    super.key,
  });

  final ApiClient client;
  final VoidCallback onChanged;

  @override
  State<RuleBookScreen> createState() => _RuleBookScreenState();
}

class _RuleBookScreenState extends State<RuleBookScreen> {
  List<Rule>? _rules;
  List<Setting>? _settings;
  String? _error;

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  Future<void> _load() async {
    setState(() => _error = null);
    try {
      final rules = await widget.client.listRules(includeRetired: true);
      final settings = await widget.client.listSettings();
      if (!mounted) {
        return;
      }
      setState(() {
        _rules = rules;
        _settings = settings;
      });
    } on ApiException catch (e) {
      if (!mounted) {
        return;
      }
      setState(() => _error = e.toString());
    }
  }

  Future<void> _setTier(Rule rule, Tier tier) async {
    try {
      final updated = await widget.client.updateRule(
        rule.code,
        RuleUpdate(
          title: rule.title,
          tier: tier,
          specSection: rule.specSection,
          specQuote: rule.specQuote,
          ambiguity: rule.ambiguity,
        ),
      );
      _replace(updated);
    } on ApiException catch (e) {
      if (mounted) {
        setState(() => _error = e.toString());
      }
    }
  }

  Future<void> _setActive(Rule rule, bool active) async {
    try {
      final updated =
          await widget.client.setRuleActive(rule.code, active: active);
      _replace(updated);
    } on ApiException catch (e) {
      if (mounted) {
        setState(() => _error = e.toString());
      }
    }
  }

  void _replace(Rule updated) {
    if (!mounted) {
      return;
    }
    setState(() {
      final rules = _rules;
      if (rules == null) {
        return;
      }
      final i = rules.indexWhere((r) => r.code == updated.code);
      if (i >= 0) {
        rules[i] = updated;
      }
    });
    widget.onChanged();
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    final error = _error;
    final rules = _rules;

    if (rules == null) {
      if (error != null) {
        return ErrorPanel(message: error, onRetry: _load);
      }
      return const Center(child: CircularProgressIndicator());
    }

    final settings = _settings ?? const <Setting>[];

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 32),
      children: <Widget>[
        Text(
          'The rule book',
          style: TextStyle(
            color: palette.onSurface,
            fontSize: 22,
            fontWeight: FontWeight.w700,
          ),
        ),
        const SizedBox(height: 4),
        Text(
          '${rules.length} rules, every one of them quoted to the section of '
          'RFC 5545 it comes from. Change a severity or switch a rule off and '
          'this app will never put it back.',
          style: TextStyle(color: palette.mutedText),
        ),
        if (error != null) ...<Widget>[
          const SizedBox(height: 12),
          Text(error, style: TextStyle(color: palette.errorText)),
        ],
        const SizedBox(height: 16),
        for (final rule in rules)
          _RuleCard(
            rule: rule,
            onTier: (tier) => _setTier(rule, tier),
            onActive: (active) => _setActive(rule, active),
          ),
        const SizedBox(height: 20),
        Text(
          'Settings',
          style: TextStyle(
            color: palette.onSurface,
            fontSize: 18,
            fontWeight: FontWeight.w700,
          ),
        ),
        const SizedBox(height: 4),
        Text(
          'These three are not drawn from RFC 5545 and are not presented as if '
          'they were. They are round numbers picked so a report stays readable.',
          style: TextStyle(color: palette.mutedText),
        ),
        const SizedBox(height: 8),
        for (final setting in settings)
          Card(
            child: Padding(
              padding: const EdgeInsets.all(14),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: <Widget>[
                        Text(
                          setting.label,
                          style: TextStyle(
                            color: palette.onSurface,
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          'Editable default, uncited.',
                          style: TextStyle(
                            color: palette.mutedText,
                            fontSize: 13,
                          ),
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(width: 12),
                  Column(
                    crossAxisAlignment: CrossAxisAlignment.end,
                    children: <Widget>[
                      Text(
                        '${setting.valueInt} ${setting.unit}',
                        style: figureStyle.copyWith(color: palette.onSurface),
                      ),
                      const SizedBox(height: 6),
                      ProvenanceChip(source: setting.source),
                    ],
                  ),
                ],
              ),
            ),
          ),
      ],
    );
  }
}

class _RuleCard extends StatelessWidget {
  const _RuleCard({
    required this.rule,
    required this.onTier,
    required this.onActive,
  });

  final Rule rule;
  final ValueChanged<Tier> onTier;
  final ValueChanged<bool> onActive;

  @override
  Widget build(BuildContext context) {
    final palette = AppTheme.of(context);
    return Card(
      key: Key('rule-${rule.code}'),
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
                  rule.code,
                  style: TextStyle(
                    color: palette.onSurface,
                    fontWeight: FontWeight.w700,
                    fontFamily: 'monospace',
                    fontFamilyFallback: const <String>['Courier New'],
                  ),
                ),
                ProvenanceChip(source: rule.source),
                if (!rule.active)
                  Text(
                    'retired',
                    style: TextStyle(
                      color: palette.noticeText,
                      fontWeight: FontWeight.w600,
                    ),
                  ),
              ],
            ),
            const SizedBox(height: 8),
            Text(
              rule.title,
              style: TextStyle(color: palette.onSurface, fontSize: 15),
            ),
            const SizedBox(height: 10),
            Text(
              rule.specReference,
              style: TextStyle(
                color: palette.mutedText,
                fontSize: 12,
                fontWeight: FontWeight.w700,
              ),
            ),
            const SizedBox(height: 2),
            Text(
              '“${rule.specQuote}”',
              style: TextStyle(color: palette.onSurface, fontSize: 14),
            ),
            const SizedBox(height: 10),
            Text(
              'What a file breaking it leaves undecided',
              style: TextStyle(
                color: palette.mutedText,
                fontSize: 12,
                fontWeight: FontWeight.w700,
              ),
            ),
            const SizedBox(height: 2),
            Text(
              rule.ambiguity,
              style: TextStyle(color: palette.onSurface, fontSize: 14),
            ),
            const SizedBox(height: 12),
            Row(
              children: <Widget>[
                Expanded(
                  child: DropdownButtonFormField<int>(
                    key: Key('tier-${rule.code}'),
                    initialValue: rule.tier.known ? rule.tier.value : null,
                    decoration: const InputDecoration(
                      labelText: 'Severity',
                      isDense: true,
                    ),
                    items: <DropdownMenuItem<int>>[
                      for (final tier in Tier.all)
                        DropdownMenuItem<int>(
                          value: tier.value,
                          child: Text('${tier.short} — ${tier.label}'),
                        ),
                    ],
                    onChanged: (value) {
                      if (value != null) {
                        onTier(Tier(value));
                      }
                    },
                  ),
                ),
                const SizedBox(width: 12),
                Column(
                  children: <Widget>[
                    Text(
                      'In use',
                      style:
                          TextStyle(color: palette.mutedText, fontSize: 12),
                    ),
                    Switch(
                      key: Key('active-${rule.code}'),
                      value: rule.active,
                      onChanged: onActive,
                    ),
                  ],
                ),
              ],
            ),
            if (rule.isDefault) ...<Widget>[
              const SizedBox(height: 6),
              Text(
                ProvenanceChip.defaultExplanation,
                style: TextStyle(color: palette.mutedText, fontSize: 12),
              ),
            ],
          ],
        ),
      ),
    );
  }
}
