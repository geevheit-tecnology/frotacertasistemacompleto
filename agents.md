
# Regras do projeto: Sistema de Gestão de Frota (transporte rodoviário)

## Stack
- Backend: Go 1.23+ (chi para rotas, pgx + sqlc para banco, goose para migrations, slog para logs).
- Banco: PostgreSQL. Fila e jobs: river (usa o próprio Postgres) ou asynq com Redis.
- Web: TypeScript + Next.js + Tailwind + TanStack Query.
- Mobile: Flutter (Riverpod, dio).
- Contrato: OpenAPI em /api/openapi.yaml. Clientes TS e Dart são GERADOS dele, nunca escritos à mão.

## Estrutura (monorepo)
- /backend     (Go)
- /web         (Next.js)
- /mobile      (Flutter)
- /api         (openapi.yaml)
- /docs

## Arquitetura do backend
- Monólito modular: backend/internal/<modulo>/ (veiculos, manutencao, garantias, aptidao, financeiro, abastecimento, integracoes...).
- Cada módulo tem: handler (HTTP), service (regra de negócio), repository (banco), models.
- Regra de negócio SÓ no service. Handler apenas valida e chama o service.
- Módulos se comunicam por interfaces e eventos internos, nunca acessando tabelas de outro módulo.
- Integrações (Bsoft, TOTVS, postos, rastreadores) ficam em internal/integracoes/<parceiro>/, cada uma implementando uma interface comum. Dado externo é convertido para o formato interno antes de entrar no sistema.
- Todo cadastro importante gera registro de auditoria (quem, quando, o que mudou).
- API versionada em /api/v1. Erros padronizados em JSON.

## Qualidade
- Migrations versionadas; nunca editar migration antiga, criar nova.
- Testes para toda regra de negócio (go test, table-driven).
- Antes de alterar, explicar o plano em poucas linhas. Mudanças pequenas. Não apagar código existente sem avisar.
- Responder sempre em português.

Passo 2: prompts, um de cada vez

Prompt 1: esqueleto do projeto

Crie o monorepo conforme o AGENTS.md: backend em Go com chi, pgx, sqlc, goose, docker-compose com Postgres, endpoint /health, configuração por variáveis de ambiente, middleware de log e erro padronizado. Crie também /web (Next.js com TypeScript) e /mobile (Flutter) apenas com o projeto base rodando. Inclua um README com os comandos para subir tudo.

Prompt 2: login e permissões

No backend, crie autenticação com JWT (login, refresh), usuários, perfis (diretoria, financeiro, gestor de frota, manutenção, oficina, motorista) e filiais, com controle de permissão por perfil e filial. Inclua migrations, testes e as rotas no openapi.yaml.

Prompt 3: veículos e ciclo de vida

Crie o módulo de Veículos: cadastro (placa, RENAVAM, chassi, prefixo, marca, modelo, ano, tipo, filial, centro de custo), status de ciclo de vida (em aquisição, em implantação, ativo, em manutenção, bloqueado, reserva, em venda, baixado) e linha do tempo que registra cada mudança, com auditoria. Inclua migrations, sqlc, handlers, testes e atualize o openapi.yaml.

Prompt 4: documentos e vencimentos

Crie o controle de documentos do veículo (CRLV, seguro, RNTRC, IPVA, licenciamento, tacógrafo) com vencimento, anexo e alerta automático 30, 15 e 7 dias antes, usando um job agendado. Inclua testes.

Prompt 5: manutenção

Crie o módulo de Manutenção: plano de revisão por KM e por tempo (o que vencer primeiro), geração automática de OS preventiva, ordem de serviço completa (abertura, peças, mão de obra, encerramento) e histórico por veículo. Inclua migrations, API, testes e openapi.

Prompt 6: garantias

Crie o controle de garantia de peças e serviços (prazo em data e KM, fornecedor, nota fiscal). Se uma peça falhar dentro da garantia, alertar e abrir processo de ressarcimento. Inclua testes.

Prompt 7: apto ou não apto

Crie o motor de aptidão: calcula APTO, APTO COM RESTRIÇÃO ou NÃO APTO por veículo considerando documento vencido, revisão vencida, OS crítica aberta e bloqueio manual. Regras configuráveis no banco. Bloqueie alocação em viagem quando NÃO APTO, com liberação por exceção justificada e auditada. Inclua testes.

Prompt 8: financeiro por veículo

Crie o módulo financeiro por veículo: meta mensal de faturamento e margem, receitas (fretes) e custos (combustível, manutenção, pneus, pedágio, seguro, IPVA, financiamento). Calcule realizado x meta, % de atingimento, custo por KM e margem. API que devolva por veículo, filial e período, com semáforo verde, amarelo e vermelho.

Prompt 9: Hub de integrações

Crie a base de integrações: interface comum para adapters, tabela de log com payload bruto, controle de duplicidade por chave de idempotência, fila com retry e fila de erros para reprocessar. Crie o webhook de entrada de abastecimento de posto: converter para o formato interno, validar placa e odômetro e publicar o evento AbastecimentoRegistrado, que atualiza consumo e custo do veículo. Inclua testes.

Prompt 10: painel web da diretoria (TypeScript)

Em /web, gere o cliente TypeScript a partir do openapi.yaml e crie o dashboard da diretoria: veículos faturando x parados, meta x realizado por veículo, ranking dos melhores e piores, vencimentos críticos e candidatos à venda, com filtro por período e filial. Inclua login.

Prompt 11: app do motorista (Flutter)

Em /mobile, gere o cliente Dart a partir do openapi.yaml e crie o app do motorista com: login, checklist de saída e retorno com fotos, registro de abastecimento e abertura de ocorrência de manutenção. Se o checklist reprovar, deve gerar pendência de manutenção no backend.
Dicas rápidas
Abra o VS Code na raiz do monorepo, para o Codex enxergar backend, web e mobile.
Faça commit no Git antes de cada prompt, para poder voltar atrás.
Se o Codex se perder: “Desfaça a última alteração e refaça de forma mais simples.”
Para integrar Bsoft, posto ou rastreador de verdade, cole a documentação oficial da API no prompt. Sem ela, ele inventa campos.
Cada módulo novo deve atualizar o openapi.yaml primeiro. Assim web e mobile nunca ficam desalinhados com o backend.
