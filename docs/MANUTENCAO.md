# Manutenção preventiva e ordens de serviço

A API mantém planos, leituras de odômetro e ordens de serviço por veículo, com auditoria das alterações e autorização pela empresa e filial atuais.

| Método | Rota relativa a `/api/v1/vehicles/{id}` | Operação |
| --- | --- | --- |
| GET, POST | `/maintenance-plans` | Lista e cria planos de revisão. |
| PUT | `/maintenance-plans/{plan_id}` | Atualiza um plano, inclusive seu estado ativo. |
| GET, POST | `/maintenance-odometer` | Consulta e registra a leitura atual em quilômetros. |
| GET, POST | `/work-orders` | Lista o histórico paginado e abre uma OS manual. |
| GET | `/work-orders/{order_id}` | Consulta a OS com peças, mão de obra e total. |
| POST | `/work-orders/{order_id}/items` | Lança peça ou mão de obra em uma OS aberta. |
| POST | `/work-orders/{order_id}/close` | Encerra a OS com leitura de odômetro. |

O plano exige quilometragem e data de base da última revisão. Configure pelo menos um intervalo positivo. Com os dois intervalos definidos, a OS preventiva abre assim que um limite é atingido. Quando ambos já venceram na hora da verificação, o motivo retornado é `BOTH`. O cálculo por quilometragem começa quando há uma leitura registrada. A data segue o calendário de São Paulo.

O River verifica planos ativos na inicialização e a cada hora. Há no máximo uma OS preventiva aberta por plano. Veículos baixados ficam fora da geração automática. Ao encerrar uma OS preventiva, o plano reinicia a contagem a partir da data e do odômetro do encerramento na mesma transação. Repetir o encerramento com a mesma leitura retorna a OS já fechada. Uma OS manual não reinicia planos.

Peças e mão de obra usam quantidades inteiras e custo unitário em centavos. A listagem histórica retorna os totais, e a consulta de uma OS retorna os itens. O encerramento impede novos lançamentos. Leitura, abertura, lançamentos e encerramento são auditados. As OS automáticas têm o sistema como autor.

Diretoria e manutenção gerenciam planos e OS. Gestor de frota consulta no seu escopo. Oficina consulta planos, registra odômetro e trabalha nas ordens dentro da filial autorizada.

A migration `00008_maintenance.sql` cria o schema de manutenção, e a rota `/ready` passa a exigir a versão 8. O Compose habilita a geração preventiva por padrão com `MAINTENANCE_SYNC_ENABLED=true`. A função sob demanda do Vercel atende as rotas. A geração automática depende de um processo Go contínuo com acesso à fila PostgreSQL.

O [OpenAPI](../api/openapi.yaml) documenta os campos e as rotas.
