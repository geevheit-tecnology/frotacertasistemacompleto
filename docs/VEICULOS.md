# Veículos e ciclo de vida

O módulo expõe as seguintes operações autenticadas em `/api/v1`.

| Método | Rota | Operação |
| --- | --- | --- |
| GET | `/vehicles` | Lista veículos no escopo do usuário. |
| POST | `/vehicles` | Cadastra um veículo em `EM_AQUISICAO`. |
| GET | `/vehicles/{id}` | Consulta um veículo. |
| PUT | `/vehicles/{id}` | Atualiza os dados cadastrais e preserva o status. |
| PATCH | `/vehicles/{id}/status` | Altera o status com justificativa obrigatória. |
| GET | `/vehicles/{id}/timeline` | Lista as mudanças mais recentes primeiro. |

Placa, RENAVAM e chassi são únicos dentro de cada empresa. A API aceita placas brasileiras antigas e Mercosul, normaliza placa e chassi em maiúsculas e preserva zeros iniciais de RENAVAM. O centro de custo é um campo textual até a entrega do módulo financeiro.

Diretoria e gestor de frota podem gravar dados de veículos no seu escopo. Financeiro, manutenção e oficina têm permissão de consulta no seu escopo. Diretoria com escopo de empresa pode transferir veículos para outra filial ativa da mesma empresa. O histórico completo da transferência fica disponível à diretoria com escopo de empresa. Usuários vinculados a uma filial consultam os eventos da sua própria filial enquanto o veículo estiver vinculado a ela.

Cada criação ou alteração grava um evento na mesma transação, com autor, data, ação e dados antes e depois. Repetir um estado ou cadastro idêntico via atualização preserva o histórico. A classificação `BAIXADO` mantém o registro e seu histórico disponível.

A migration `00003_vehicles.sql` deve ser aplicada com `go run ./cmd/migrate up` no diretório `backend` antes de iniciar a API atualizada. O serviço de migration do Compose também aplica essa versão. Consulte o [contrato OpenAPI](../api/openapi.yaml) e o [guia de execução](PLATAFORMA_V2.md).

## Cotação FIPE

O cadastro aceita um objeto opcional `fipe` com `category`, `code` e `year_id`. O ano identifica também o combustível. Por exemplo, `2025-3` identifica a seleção de 2025 e diesel no catálogo do provedor. A API oferece estas operações adicionais:

| Método | Rota | Operação |
| --- | --- | --- |
| GET | `/api/v1/fipe/years?category=trucks&code=123456-7` | Pesquisa opções de ano-modelo e combustível. |
| GET | `/api/v1/vehicles/{id}/fipe` | Retorna a referência cadastrada e, quando disponível, a última cotação em centavos, mês de referência e data da consulta. |
| DELETE | `/api/v1/vehicles/{id}/fipe` | Remove a referência e grava a mudança na linha do tempo. |

Editar o cadastro sem informar `fipe` mantém a seleção anterior. O vínculo é opcional para veículos que não possuem referência. A integração usa a [Parallelum](https://fipe.api.br/docs/comece-aqui), um serviço de terceiros. O provedor recebe somente categoria, código FIPE e ano-modelo/combustível.

O worker River roda junto com a API quando `FIPE_SYNC_ENABLED=true`. O Compose habilita por padrão. Ele procura referências novas ou fora do mês atual a cada seis horas e ao iniciar, consulta cada combinação compartilhada por vários veículos uma vez por dia e reserva até 100 tentativas diárias para a sincronização. Uma falha do provedor mantém o último valor gravado e seu mês de referência. Veículos baixados consultam o valor em cache, quando disponível. O token `FIPE_TOKEN` é opcional e fica no backend.

A migration `00004_vehicle_fipe.sql` adiciona a referência e o cache de cotações. `go run ./cmd/migrate up` também instala as tabelas do River. A API exige schema 4 ou superior. A publicação do worker depende de um processo Go ativo com PostgreSQL.
