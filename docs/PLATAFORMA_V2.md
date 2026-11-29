# FrotaCerta — nova plataforma

## Escopo

A plataforma usa Go, Next.js e Flutter. A API inclui autenticação, perfis, filiais, [veículos](VEICULOS.md) e [documentos e vencimentos](DOCUMENTOS_VEICULOS.md) e [manutenção](MANUTENCAO.md).

## Estrutura

- `backend/`: Go 1.26 (atende 1.23+), chi, pgxpool, sqlc e goose.
- `backend/internal/platform/`: configuração, HTTP e infraestrutura de banco; módulos de negócio serão criados em `internal/<modulo>` nos próximos prompts.
- `api/openapi.yaml`: contrato da API Go.
- `web/`: Next.js App Router, TypeScript 5.9, Tailwind, TanStack Query. Tipos API gerados com openapi-typescript e transporte openapi-fetch. Não editar `web/lib/api.generated.ts` manualmente.
- `mobile/`: Flutter 3.38.9, Riverpod e Dio. Sem acesso à API neste prompt; cliente Dart deverá ser gerado do contrato antes da primeira integração.
- `compose.v2.yaml`: projeto Compose, banco, volume e porta exclusivos da nova plataforma.

Não há fila ou processamento de negócio neste esqueleto. A escolha River/asynq será feita quando existir o primeiro job, sem infraestrutura adicional prematura.

## Subir banco e API com Docker

Na raiz:

```bash
python3 scripts/setup-v2-env.py
set -a
. ./backend/.env
set +a
docker compose -f compose.v2.yaml up --build -d api
curl http://127.0.0.1:8080/health
curl http://127.0.0.1:8080/ready
```

O serviço `migrate` roda explicitamente antes da API pelo Compose. PostgreSQL fica em `127.0.0.1:25432`, banco `frotacerta_v2`; credenciais `fleet` / `local_only` são exclusivas de desenvolvimento. A configuração usa um volume PostgreSQL local dedicado.

Parar sem apagar dados:

```bash
docker compose -f compose.v2.yaml stop
```

## Executar API com Go local

```bash
python3 scripts/setup-v2-env.py
set -a
. ./backend/.env
set +a
docker compose -f compose.v2.yaml up -d postgres
cd backend
go mod download
go run ./cmd/migrate up
go run ./cmd/api
```

A aplicação lê variáveis do processo; não lê automaticamente `.env`. Carregue `backend/.env` como mostrado acima. A URL de migração deve apontar ao banco novo e isolado; conexão direta quando houver futura homologação no Neon.

- `GET /health`: processo ativo, HTTP 200, independente do banco.
- `GET /ready`: HTTP 200 somente com consulta real ao banco e schema na versão exigida acessível; HTTP 503 se banco cair ou migration faltar.
- Erros: `{ "error": { "code": "...", "message": "...", "request_id": "..." } }`.
- Logs JSON via slog: método, path, status, duração e request ID; sem corpo, token, senha ou URL de banco.
- Configuração inválida falha no início. Encerramento por SIGINT/SIGTERM é gracioso.

## Executar interface web

Em outro terminal:

```bash
cd web
npm ci
cp .env.example .env.local
npm run generate:api
npm run dev
```

Abra **http://127.0.0.1:3000**. A tela da fundação não exige login nem mostra números de frota simulados. A rota Next `/api/status` consulta a API Go no servidor; não é necessário CORS no navegador. `API_BASE_URL` fica no servidor, sem prefixo `NEXT_PUBLIC_`.

## Executar aplicativo base

```bash
cd mobile
flutter pub get
flutter run -d chrome
```

Para emulador/dispositivo disponível: `flutter devices` e `flutter run -d <id>`. Configurações nativas Android/iOS foram geradas; permissões de câmera, login, formulários e sincronização pertencem às etapas seguintes. Build web não comprova execução Android/iOS real.

## Verificações

```bash
cd backend
go tool sqlc generate
go vet ./...
go test -race ./...
go build ./...
```

O teste `TestFoundationMigration` é ignorado sem `TEST_DATABASE_URL`. Para executá-lo, criar **um banco vazio e descartável**, diferente do banco usado pela API; o teste aplica e reverte a migration de fundação. Ele recusa banco que já possui `frotacerta_v2`, mas não substitui a responsabilidade de selecionar um banco descartável.

```bash
cd web
npm run generate:api
npm run typecheck
npm run build
npm audit --audit-level=high
```

```bash
cd mobile
flutter analyze
flutter test
flutter build web
```

CI da nova plataforma: `.github/workflows/platform-v2.yml`, com PostgreSQL descartável, verificação de código gerado, testes e builds. Configuração do CI não comprova execução no GitHub.

## Próximo passo

Garantias de peças e serviços, conforme o Prompt 6 em `agents.md`.

## Evidências locais — 2026-11-07

- `go tool sqlc generate`: código gerado pelo sqlc 1.31.1.
- `TEST_DATABASE_URL=... go test -race -v ./...`: PASS em configuração (7 cenários), rotas/erros (7 cenários) e integração PostgreSQL. Banco de teste `frotacerta_v2_test` no contêiner local: migration aplicada, reaplicação sem mudanças, rollback e readiness antes/depois verificados.
- `go vet ./...`, `go build ./...` e build do binário da API: passaram.
- `go run ./cmd/migrate up`: migration 00001 aplicada ao banco local `frotacerta_v2`.
- API Go servida localmente: `/health` retornou `{"service":"frotacerta-api","status":"ok"}`; `/ready` retornou `{"service":"frotacerta-api","status":"ready"}`.
- `npm run generate:api`, `npm run typecheck`, `npm run build`: passaram. `npm audit --audit-level=high`: `found 0 vulnerabilities`.
- Next.js em `http://127.0.0.1:3000`: página respondeu HTTP 200. Conferência HTTP não equivale a inspeção visual em navegador.
- `flutter analyze`: `No issues found!`; `flutter test --reporter expanded`: `All tests passed!` (1 teste); `flutter build web`: `Built build/web`.
- `docker compose -f compose.v2.yaml config --quiet`: passou; PostgreSQL iniciou pelo Compose. Os testes da API utilizaram binário Go local; a imagem Docker da API não foi construída nesta rodada.

Os primeiros testes Flutter falharam porque o rodapé não era construído antes da rolagem; o teste passou após incluir a rolagem. O primeiro gerador TS falhou com TypeScript 7; a fixação em 5.9 resolveu a incompatibilidade. Erros de cache/rede do sandbox foram resolvidos executando as verificações autorizadas fora dele.


## Referências técnicas

- [Instalação e scripts Next.js](https://nextjs.org/docs/app/getting-started/installation).
- [sqlc com PostgreSQL](https://docs.sqlc.dev/en/latest/tutorials/getting-started-postgresql.html).
- [Migrations SQL com goose](https://pressly.github.io/goose/blog/2022/overview-sql-file/).

## Publicação no Vercel

A API usa o projeto `frotacerta-api` com raiz em `backend`. O adaptador Go em `backend/api/index.go` reutiliza o roteador da API e preserva as rotas do OpenAPI. Configure `DATABASE_URL` e `JWT_SECRET` como variáveis sensíveis nesse projeto. Para o Supabase, use uma conta própria da aplicação, com acesso às tabelas necessárias, via Session pooler. Execute as migrations separadamente com a credencial de administração.

O painel usa o projeto `frotacerta` com raiz em `web`. Configure `API_BASE_URL` no ambiente do painel com a URL pública da API. A rota `/api/status` consulta a API no servidor.

A função Go responde sob demanda. Os workers River da FIPE, de vencimentos e de manutenção precisam de um processo Go contínuo com acesso à fila PostgreSQL. Habilite `FIPE_SYNC_ENABLED`, `DOCUMENT_ALERTS_ENABLED` e `MAINTENANCE_SYNC_ENABLED` conforme os jobs a executar.
