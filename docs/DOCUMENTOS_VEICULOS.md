# Documentos e vencimentos

O módulo permite cadastrar um documento vigente por tipo e veículo. Os tipos disponíveis são CRLV, seguro, RNTRC, IPVA, licenciamento e tacógrafo. O vencimento usa o formato `AAAA-MM-DD`.

| Método | Rota relativa a `/api/v1/vehicles/{id}` | Operação |
| --- | --- | --- |
| GET | `/documents` | Lista documentos e metadados de anexos. |
| POST | `/documents` | Cadastra um documento. |
| PUT | `/documents/{document_id}` | Atualiza o vencimento. O tipo permanece o mesmo. |
| PUT | `/documents/{document_id}/attachment` | Recebe PDF, JPEG ou PNG como corpo binário, até 2 MiB. |
| GET | `/documents/{document_id}/attachment` | Baixa o anexo privado. |
| GET | `/document-alerts` | Lista alertas gerados para os vencimentos vigentes. |

Toda operação exige autenticação e a permissão `documents.manage`. A autorização usa a empresa e a filial atuais do veículo. O documento nasce sem anexo, e a renovação da data mantém o último arquivo até que outro seja enviado. Os binários ficam no PostgreSQL e só são fornecidos pela rota autenticada de download. Criação, renovação e envio de anexo registram autor, data e metadados na mesma transação.

O worker River verifica vencimentos na inicialização e a cada hora, conforme o calendário de São Paulo. Gera os alertas de 30, 15 e 7 dias, uma vez por faixa, documento e vencimento. Se o worker ficar offline, ao voltar ele registra a faixa mais urgente aplicável à data atual. A renovação oculta alertas da data anterior da listagem operacional. Os alertas ficam disponíveis pela API do sistema.

A migration `00007_vehicle_documents.sql` cria as tabelas, e a rota `/ready` exige a versão 7. O Compose usa `DOCUMENT_ALERTS_ENABLED=true` por padrão. Na hospedagem, a função do Vercel atende as rotas e o worker precisa de um processo contínuo conectado ao PostgreSQL.

O [OpenAPI](../api/openapi.yaml) documenta tipos, rotas e formatos dos anexos.
