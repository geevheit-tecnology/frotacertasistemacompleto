import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:frotacerta_mobile/main.dart';

void main() {
  testWidgets('acompanha troca do tema do dispositivo', (tester) async {
    final dispatcher = tester.binding.platformDispatcher;
    addTearDown(dispatcher.clearPlatformBrightnessTestValue);
    dispatcher.platformBrightnessTestValue = Brightness.light;
    await tester.pumpWidget(const ProviderScope(child: FrotaCertaApp()));
    expect(Theme.of(tester.element(find.byType(Scaffold))).brightness, Brightness.light);
    dispatcher.platformBrightnessTestValue = Brightness.dark;
    await tester.pumpAndSettle();
    expect(Theme.of(tester.element(find.byType(Scaffold))).brightness, Brightness.dark);
  });

  testWidgets('identifica aplicativo e recursos ainda em preparação', (tester) async {
    await tester.pumpWidget(const ProviderScope(child: FrotaCertaApp()));
    expect(find.text('FrotaCerta'), findsOneWidget);
    expect(find.text('Sua operação, sempre por perto.'), findsOneWidget);
    expect(find.text('Acesso do motorista'), findsOneWidget);
    await tester.scrollUntilVisible(find.textContaining('Etapa 1'), 250);
    expect(find.textContaining('Etapa 1'), findsOneWidget);
  });
}
