# FrotaCerta

Plataforma de gestão de frota com API Go, PostgreSQL, painel Next.js e aplicativo Flutter.

A API atual oferece login, renovação e revogação de sessões, usuários, perfis, filiais e auditoria das alterações administrativas. O painel web exibe a disponibilidade dos serviços e o Flutter contém a tela inicial do aplicativo. O cadastro, o ciclo de vida e a linha do tempo de veículos estão disponíveis pela API. Consulte os guias de [veículos](docs/VEICULOS.md) e [documentos e vencimentos](docs/DOCUMENTOS_VEICULOS.md) e [manutenção](docs/MANUTENCAO.md).

## Executar localmente

Com Docker Compose ativo, execute na raiz:

```bash
python3 scripts/setup-v2-env.py
set -a
. ./backend/.env
set +a
docker compose -f compose.v2.yaml up --build -d api
curl -fsS http://127.0.0.1:8080/ready
```

Em outro terminal, execute:

```bash
cd web
npm ci
npm run dev
```

Abra o [painel local](http://127.0.0.1:3000). Para provisionar a primeira empresa e testar o login pela API, consulte o [guia de autenticação](docs/AUTENTICACAO_V2.md).

O [guia de desenvolvimento](docs/PLATAFORMA_V2.md) reúne os comandos de Go, Next.js e Flutter. O [contrato OpenAPI](api/openapi.yaml) é a referência para gerar clientes.
