# Etapas do FrotaCerta

Siga a ordem de implementação em `agents.md`.

- `V2-001` — Prompt 1: monorepo Go/Next.js/Flutter, health/readiness, ambiente isolado, OpenAPI e testes. **Status**: DONE — testes Go com race/PostgreSQL real, vet/build, Next.js typecheck/build/audit e Flutter analyze/test/build web passaram. Web HTTP 200; API e banco conectados.
- `V2-002` — Prompt 2: JWT, refresh, usuários, perfis e filiais. **Status**: DONE
- `V2-003` — Prompt 3: veículos e linha do tempo auditada. **Status**: DONE — validação em PostgreSQL local descartável, contrato OpenAPI e build Go/Next.js.
- `V2-004` — Prompt 4: documentos, anexos privados e alertas de vencimento. **Status**: DONE — API e worker River validados em PostgreSQL local descartável.
- `V2-005` — Prompt 5: manutenção preventiva, odômetro e ordens de serviço. **Status**: DONE — API e worker River validados em PostgreSQL local descartável.
- `V2-006` — Prompt 6: garantias e ressarcimento. **Status**: TODO
- `V2-007` — Prompt 7: motor de aptidão e exceções auditadas. **Status**: TODO
- `V2-008` — Prompt 8: financeiro por veículo, metas e margem. **Status**: TODO
- `V2-009` — Prompt 9: integrações, idempotência, filas e webhook. **Status**: TODO
- `V2-010` — Prompt 10: painel da diretoria com cliente TS gerado. **Status**: TODO
- `V2-011` — Prompt 11: app do motorista com cliente Dart gerado. **Status**: TODO
- `V2-012` — Planejar transferência de dados/usuários e equivalência dos módulos de frota (incluindo pneus, estoque e workflows), backup, ensaio, rollback e troca definitiva. **Status**: TODO
