# Prompt 2 — acesso, perfis e filiais

## Entrega

Módulo `backend/internal/identity`: handlers HTTP, service com regras, repository com transações e consultas sqlc próprias. Tabelas novas em `frotacerta_v2`, criadas pela migration `00002_identity.sql`.

Rotas versionadas e schemas estão em `api/openapi.yaml`; o cliente TypeScript deve ser regenerado antes do uso. Nesta etapa, login e administração são APIs. A interface web mantém a prévia visual e os temas; telas de login e administração não foram implementadas neste prompt.

## Autenticação

- `POST /api/v1/auth/login`: email e senha; email canônico em minúsculas, único na nova plataforma.
- `POST /api/v1/auth/refresh`: `refresh_token` para obter novo par de tokens. A rotação consome o token anterior; repetição retorna 401. Não repetir automaticamente a mesma requisição de refresh após resposta incerta.
- `POST /api/v1/auth/logout`: Bearer token; revoga a sessão atual, incluindo seus access tokens e refresh token.
- `GET /api/v1/auth/me`: identidade e permissões atuais, sem hash de senha.

Access JWT: HS256, validade de 15 minutos, issuer `frotacerta-api`, audience `frotacerta-clients`, subject UUID, identificador de sessão, expiração e algoritmo verificados. Refresh é opaco e aleatório; só o SHA-256 é armazenado. Sessão tem duração absoluta de 30 dias, sem extensão a cada rotação.

Cada requisição autenticada consulta a sessão e o usuário atual no banco. Desativação de conta, troca de senha, perfil ou filial revogam todas as sessões do usuário; logout revoga a sessão corrente. Ativar uma conta novamente não restaura sessões revogadas. Não é um JWT sem estado: esta escolha permite revogação imediata.

Senhas novas: 12 a 72 bytes, hash bcrypt com custo padrão da biblioteca. Não há senha padrão no código. Para login, falhas de email, senha ou conta inativa usam a mesma resposta 401; email inexistente também executa comparação bcrypt. Login e refresh compartilham limite de 20 tentativas/minuto por endereço remoto, em memória por processo, com mapa limitado. `X-Forwarded-For` não é aceito como fonte confiável. Antes de usar múltiplas réplicas ou proxy real, planejar limitador compartilhado e configuração explícita de proxies confiáveis.

## Perfis e escopo

| Perfil | Capacidades previstas |
| --- | --- |
| Diretoria | Usuários, filiais, frota, documentos, manutenção, financeiro, operação e relatórios |
| Financeiro | Financeiro, consulta de frota e relatórios |
| Gestor de frota | Frota, documentos, operação, consulta de manutenção e relatórios |
| Manutenção | Manutenção, consulta de frota e relatórios |
| Oficina | Ordens de serviço e consulta de frota |
| Motorista | Checklists, abastecimentos e ocorrências próprios |

As permissões dos módulos futuros são declaradas para evolução; não representam endpoints desses módulos já disponíveis. Todo usuário autenticado consulta os seis perfis via `GET /api/v1/profiles`.

- Empresa vem do usuário autenticado, nunca do corpo da requisição.
- Usuários que não são diretoria precisam de filial ativa.
- Diretoria sem filial opera a própria empresa inteira; diretoria vinculada a filial fica restrita àquela filial.
- Todos podem consultar as filiais do seu escopo. Criar/alterar filiais e administrar usuários exige diretoria.
- Diretoria de filial não cria novas filiais, não concede escopo global e não consulta/edita usuários de outras filiais.
- Filial de outra empresa não pode ser vinculada a usuário, inclusive pela FK composta no PostgreSQL.
- Acesso a um ID fora do escopo retorna 404. Perfil sem capacidade administrativa retorna 403.
- Não é possível desativar filial com usuários ativos, remover a última diretoria ativa ou alterar o próprio perfil/filial/estado ativo por esta API.
- Alterações administrativas são serializadas por empresa e revalidam o autor dentro da transação.

`GET/POST /api/v1/users`, `GET/PUT /api/v1/users/{id}`, `GET/POST /api/v1/branches`, `GET/PUT /api/v1/branches/{id}`. PUT substitui os campos previstos; senha é opcional, mas, se enviada, precisa cumprir o limite de tamanho. Exclusão operacional é desativação (`active:false`), preservando identidade e auditoria. Listas aceitam `limit` de 1 a 100 e `offset` de 0 a 1.000.000.

O JSON rejeita campos desconhecidos, corpo acima de 16 KiB, tipos inválidos e múltiplos objetos. Erros seguem o envelope comum da API. Auditoria registra autor, empresa, ação, entidade, antes/depois e data, na mesma transação da gravação. Não inclui senhas, hashes de senha ou tokens.

## Ambiente e primeiro administrador

Na raiz:

```bash
python3 scripts/setup-v2-env.py
set -a
. ./backend/.env
set +a
docker compose -f compose.v2.yaml up -d postgres
cd backend
go run ./cmd/migrate up
```

O script só prepara `backend/.env`, gera `JWT_SECRET` aleatório quando ausente/vazio e preserva configurações existentes. O script opera localmente e mantém o segredo no arquivo de ambiente. A API agora exige `JWT_SECRET` com pelo menos 32 bytes; não usar um valor fixo conhecido em produção.

Para criar a primeira empresa e diretoria, informe senha forte por variável de ambiente, sem argumento de linha de comando:

```bash
read -s BOOTSTRAP_PASSWORD
export BOOTSTRAP_PASSWORD
go run ./cmd/bootstrap -email=admin@suaempresa.com -company='Sua Empresa' -branch=Matriz -name=Administrador
unset BOOTSTRAP_PASSWORD
go run ./cmd/api
```

O bootstrap é transacional: email já existente retorna conflito sem criar empresa parcial. Não redefine senha, não promove nem modifica contas existentes. Ele cria diretoria com escopo da empresa e uma filial Matriz.

Com Docker completo, após carregar o ambiente:

```bash
docker compose -f compose.v2.yaml up --build -d api
```

Migration permanece explícita no serviço `migrate`, sem DDL no boot da API. `GET /ready` agora exige versão de schema >= 2. Versões posteriores podem elevar o requisito de schema. O binário `bootstrap` também é incluído na imagem; aplicação do contêiner ainda requer validação própria.

## Testes

```bash
cd backend
TEST_DATABASE_URL='postgres://fleet:local_only@127.0.0.1:25432/frotacerta_v2_test?sslmode=disable' go test -race -v ./...
go vet ./...
go build ./...
```

O teste de identidade exige host local e URL de origem com nome terminado em `_test`. Cria um banco temporário exclusivo, aplica migrations e o remove ao terminar; o usuário de testes precisa de `CREATEDB`. Não apontar para o banco local operacional ou o Neon. O teste da plataforma usa o banco descartável de origem, valida upgrade e rollback completo até versão zero. Sem `TEST_DATABASE_URL`, testes de integração são ignorados; testes de JWT, validação, perfis e limite de tentativas continuam executando.

Cobertura inclui perfis, isolamento de empresas e filiais, FK composta, injeção de tenant rejeitada, auditoria sem segredos, rotação concorrente com um único vencedor, logout, conta inativa/reativada, mudança de perfil/senha, sessão expirada, algoritmo/assinatura/issuer/audience/expiração JWT e limites HTTP.

Referências: [validação golang-jwt](https://golang-jwt.github.io/jwt/usage/parse/) e [bcrypt](https://pkg.go.dev/golang.org/x/crypto/bcrypt).

## Primeiro acesso pelo painel

Em uma instalação vazia, configure `INSTALLATION_SETUP_CODE` na API com um segredo aleatório de pelo menos 32 caracteres. A página `/setup` recebe esse código, a empresa, a filial inicial e os dados do primeiro usuário. A senha é escolhida no formulário. O código deve permanecer no arquivo de ambiente local e no gerenciador de segredos da hospedagem.

O banco registra o administrador inicial em `installation_owner` na mesma transação que cria a empresa, a filial e o usuário. Depois da primeira conclusão, o formulário fecha e a API bloqueia tanto a criação quanto a promoção de outros usuários para `DIRETORIA`. O comando `bootstrap` também fecha após a configuração pela tela. A migration `00005_installation_owner.sql` cria o registro do primeiro administrador. A migration `00006_guard_installation_admin.sql` reforça o bloqueio de novas promoções no PostgreSQL.
