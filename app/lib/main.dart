import 'package:flutter/material.dart';

import 'data/api_client.dart';
import 'data/demo_api_client.dart';
import 'data/http_api_client.dart';
import 'screens/check_screen.dart';
import 'screens/reports_screen.dart';
import 'screens/rule_book_screen.dart';
import 'theme.dart';

/// Whether this build is the browser demonstration.
///
/// The published page is compiled with `--dart-define=DEMO=true` and runs
/// against [DemoApiClient]; every other build talks to the Go service. The
/// screens above this line are identical either way.
const bool isDemoBuild = bool.fromEnvironment('DEMO');

/// The client this build uses.
ApiClient defaultApiClient() => isDemoBuild ? DemoApiClient() : HttpApiClient();

void main() => runApp(IcsLintApp(client: defaultApiClient()));

/// The app: a file to check, the rule book it is checked against, and the
/// reports that were kept.
class IcsLintApp extends StatelessWidget {
  const IcsLintApp({required this.client, super.key});

  final ApiClient client;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'icslint',
      debugShowCheckedModeBanner: false,
      theme: buildTheme(lightPalette),
      darkTheme: buildTheme(darkPalette),
      builder: (context, child) {
        final palette = Theme.of(context).brightness == Brightness.dark
            ? darkPalette
            : lightPalette;
        return AppTheme(
          palette: palette,
          child: child ?? const SizedBox.shrink(),
        );
      },
      home: HomePage(client: client),
    );
  }
}

/// The three screens, kept alive side by side so switching away from a
/// half-pasted file does not throw it away.
class HomePage extends StatefulWidget {
  const HomePage({required this.client, super.key});

  final ApiClient client;

  @override
  State<HomePage> createState() => _HomePageState();
}

class _HomePageState extends State<HomePage> {
  int _tab = 0;

  /// Bumped whenever a rule or a setting is written. The check screen watches it
  /// and clears any report on screen, so a report is never left standing under
  /// rules that have since changed.
  int _rulesRevision = 0;

  /// Bumped whenever a report is saved, so the list reloads.
  int _reportsRevision = 0;

  @override
  Widget build(BuildContext context) {
    final screens = <Widget>[
      CheckScreen(
        client: widget.client,
        rulesRevision: _rulesRevision,
        onReportSaved: () => setState(() => _reportsRevision++),
      ),
      RuleBookScreen(
        client: widget.client,
        onChanged: () => setState(() => _rulesRevision++),
      ),
      ReportsScreen(
        client: widget.client,
        reportsRevision: _reportsRevision,
      ),
    ];

    return Scaffold(
      body: SafeArea(
        child: IndexedStack(index: _tab, children: screens),
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tab,
        onDestinationSelected: (i) => setState(() => _tab = i),
        destinations: const <NavigationDestination>[
          NavigationDestination(
            icon: Icon(Icons.fact_check_outlined),
            selectedIcon: Icon(Icons.fact_check),
            label: 'Check a file',
          ),
          NavigationDestination(
            icon: Icon(Icons.menu_book_outlined),
            selectedIcon: Icon(Icons.menu_book),
            label: 'Rule book',
          ),
          NavigationDestination(
            icon: Icon(Icons.inventory_2_outlined),
            selectedIcon: Icon(Icons.inventory_2),
            label: 'Saved reports',
          ),
        ],
      ),
    );
  }
}
