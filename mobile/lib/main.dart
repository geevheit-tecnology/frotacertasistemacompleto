import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

void main() => runApp(const ProviderScope(child: FrotaCertaApp()));

class FrotaCertaApp extends StatelessWidget {
  const FrotaCertaApp({super.key});

  @override
  Widget build(BuildContext context) => MaterialApp(
    title: 'FrotaCerta',
    debugShowCheckedModeBanner: false,
    theme: ThemeData(
      colorScheme: ColorScheme.fromSeed(seedColor: const Color(0xFF1D4E89)),
      scaffoldBackgroundColor: const Color(0xFFF5F7FB),
      useMaterial3: true,
    ),
    darkTheme: ThemeData(
      colorScheme: ColorScheme.fromSeed(
        seedColor: const Color(0xFF1D4E89),
        brightness: Brightness.dark,
      ),
      scaffoldBackgroundColor: const Color(0xFF0E1726),
      useMaterial3: true,
    ),
    themeMode: ThemeMode.system,
    home: const FoundationScreen(),
  );
}

class FoundationScreen extends ConsumerWidget {
  const FoundationScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) => Scaffold(
    appBar: AppBar(title: const Text('FrotaCerta')),
    body: SafeArea(
      child: ListView(
        padding: const EdgeInsets.all(24),
        children: [
          Icon(Icons.local_shipping_outlined, size: 64, color: Theme.of(context).colorScheme.primary),
          const SizedBox(height: 24),
          Text('Sua operação, sempre por perto.', style: Theme.of(context).textTheme.headlineMedium),
          const SizedBox(height: 16),
          const Text('O novo aplicativo FrotaCerta está em preparação. As funções serão liberadas após a migração e validação de cada etapa.'),
          const SizedBox(height: 32),
          for (final item in const [
            (Icons.lock_outline, 'Acesso do motorista', 'Login e permissões por filial.'),
            (Icons.checklist, 'Checklist de saída e retorno', 'Inspeções e fotos do veículo.'),
            (Icons.local_gas_station_outlined, 'Abastecimentos', 'Registro de combustível e quilometragem.'),
            (Icons.build_outlined, 'Ocorrências de manutenção', 'Comunicação de problemas da frota.'),
          ])
            Card(child: ListTile(
              contentPadding: const EdgeInsets.all(16),
              leading: Icon(item.$1),
              title: Text(item.$2),
              subtitle: Text('${item.$3}\nEm preparação'),
              isThreeLine: true,
            )),
          const SizedBox(height: 24),
          const Text('Estrutura inicial • Etapa 1\nEste aplicativo ainda não acessa os dados do sistema atual.'),
        ],
      ),
    ),
  );
}
