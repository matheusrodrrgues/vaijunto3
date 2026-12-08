# API REST entre servidores

Versão atual: `v1`

A API REST é usada somente na comunicação entre empresas do consórcio. Os clientes motorista e passageiro continuam conectados por TCP ao servidor da própria empresa.

## Convenções

- Corpo e respostas em `application/json; charset=utf-8`.
- Toda resposta contém o cabeçalho `X-Request-ID`.
- Se o emissor enviar `X-Request-ID`, o servidor devolve o mesmo valor.
- Se o cabeçalho estiver ausente, o servidor gera um identificador.
- `prepare`, `commit`, `abort` e `invalidate` exigem `Idempotency-Key` igual ao `transacao_id` do corpo. Chave ausente retorna `400`; chave divergente retorna `409`.
- Cada chamada entre empresas possui timeout configurável.

## Formato de erro

```json
{
  "erro": {
    "codigo": "recurso_nao_encontrado",
    "mensagem": "recurso REST não encontrado"
  }
}
```

## `GET /api/v1/health`

Informa a identidade e a disponibilidade do servidor consultado.

Resposta `200 OK`:

```json
{
  "empresa_id": "empresa-b",
  "empresa_nome": "LulaTransportes",
  "status": "online"
}
```

Outras respostas:

| Código | Situação |
| --- | --- |
| `405 Method Not Allowed` | Método diferente de `GET`; a resposta inclui `Allow: GET` |

## `GET /api/v1/consortium/health`

Solicita ao servidor local que consulte, em paralelo, todos os pares configurados. A indisponibilidade de uma empresa aparece na lista e não transforma a resposta local em erro fatal.

Resposta `200 OK`:

```json
{
  "empresa_id": "empresa-a",
  "status": "online",
  "pares": [
    {
      "empresa_id": "empresa-b",
      "url_base": "http://empresa-b:8080",
      "disponivel": true,
      "status": "online",
      "duracao_ms": 3
    },
    {
      "empresa_id": "empresa-c",
      "url_base": "http://empresa-c:8080",
      "disponivel": false,
      "duracao_ms": 2001,
      "erro": "tempo limite excedido"
    }
  ]
}
```

As consultas são paralelas. Portanto, uma empresa lenta não soma seu timeout ao timeout das outras.

## `GET /api/v1/rides/search`

Devolve os trechos com vagas que pertencem à empresa consultada. O parâmetro opcional `date` filtra a data no formato `AAAA-MM-DD`. Sem o parâmetro, todas as datas disponíveis são retornadas.

Exemplo: `GET /api/v1/rides/search?date=2026-10-20`

Resposta `200 OK`:

```json
{
  "empresa_id": "empresa-b",
  "trechos": [
    {
      "empresa_id": "empresa-b",
      "carona_id": "CAR-001",
      "indice": 0,
      "data": "2026-10-20",
      "origem": "Feira de Santana",
      "destino": "Vitória da Conquista",
      "saida": "2026-10-20T09:20:00-03:00",
      "chegada": "2026-10-20T11:20:00-03:00",
      "preco_centavos": 3500,
      "vagas": 2
    }
  ]
}
```

Somente o catálogo necessário à montagem da rota é compartilhado. Contas, tokens e reservas não são expostos. O receptor valida a identidade da empresa, datas, horários, vagas e preços antes de aceitar os trechos.

## Reserva distribuída

O servidor da empresa do passageiro coordena apenas a reserva em andamento; não existe coordenador fixo no consórcio. Os participantes são processados em ordem crescente de ID da empresa para evitar espera circular.

~~~mermaid
sequenceDiagram
    participant C as Coordenador
    participant A as CaronasGo
    participant B as LulaTransportes
    participant T as TetraCaronas
    C->>A: prepare(tx, trechos)
    A-->>C: preparada
    C->>B: prepare(tx, trechos)
    B-->>C: preparada
    C->>T: prepare(tx, trechos)
    T-->>C: preparada
    C->>A: commit(tx)
    C->>B: commit(tx)
    C->>T: commit(tx)
~~~

Depois que todos preparam, o coordenador grava duravelmente a decisão antes de enviar o primeiro `commit`. Se cair nesse intervalo ou entre duas confirmações, a decisão e a lista de participantes são recuperadas do `estado.json`. O servidor consulta os estados e repete as operações idempotentes até concluir.

Se uma preparação for recusada antes da decisão, o coordenador envia `abort` aos participantes já contatados. Preparações abandonadas possuem prazo contado pelo relógio local de cada participante e liberam os assentos automaticamente. Se uma preparação expirar enquanto o coordenador estiver fora, a recuperação muda duravelmente para aborto e compensa os participantes que já haviam confirmado.

As operações são idempotentes pela `transacao_id` e pelo cabeçalho `Idempotency-Key`. Uma resposta perdida não implica repetição do desconto: o coordenador consulta o estado do participante e continua a partir do resultado armazenado.

### `POST /api/v1/reservations/prepare`

~~~json
{
  "transacao_id": "tx-empresa-a-req-123",
  "coordenador_id": "empresa-a",
  "duracao_bloqueio_ms": 15000,
  "trechos": [
    {"carona_id": "CAR-001", "indice": 0}
  ]
}
~~~

Resposta `200 OK`: `{"empresa_id":"empresa-b","transacao_id":"tx-empresa-a-req-123","status":"preparada"}`.

Se o assento já estiver reservado ou preparado por outra transação, responde `409 Conflict`. A precedência é definida pela ordem em que o servidor proprietário processa as preparações sob sua trava local; relógios de servidores diferentes não são comparados.

### `POST /api/v1/reservations/commit`

Confirma os assentos preparados. Repetir a mesma operação produz o mesmo resultado.

~~~json
{"transacao_id":"tx-empresa-a-req-123"}
~~~

### `POST /api/v1/reservations/abort`

Libera os assentos da transação. Também é idempotente e pode compensar uma confirmação quando o coordenador não conseguiu concluir todos os participantes.

~~~json
{"transacao_id":"tx-empresa-a-req-123"}
~~~

### `POST /api/v1/reservations/invalidate`

Usado pelo servidor proprietário quando o motorista cancela uma carona que participa de uma reserva distribuída. O coordenador persiste a decisão de cancelamento, marca a reserva como `cancelada pelo motorista` e aborta todos os participantes.

~~~json
{
  "transacao_id": "tx-empresa-a-req-123",
  "empresa_origem_id": "empresa-b",
  "carona_id": "CAR-001"
}
~~~

A operação valida se a carona realmente pertence ao itinerário. Se o coordenador estiver indisponível, o proprietário mantém a invalidação em `estado.json` e tenta novamente após a recuperação.

### `GET /api/v1/reservations/status?transaction_id=...`

Consulta o estado local da transação: `preparada`, `confirmada` ou `abortada`.

### `GET /api/v1/diagnostics/transactions`

Fornece somente contagens agregadas para a auditoria do simulador, sem expor passageiros, tokens ou trechos:

~~~json
{
  "empresa_id": "empresa-a",
  "preparadas": 0,
  "confirmadas": 4,
  "abortadas": 19,
  "coordenacoes_pendentes": 0,
  "coordenacoes_concluidas": 2,
  "coordenacoes_abortadas": 1
}
~~~

Ao final da carga, `preparadas` e `coordenacoes_pendentes` devem ser iguais a zero.

## Ledger distribuído

Os comandos do ledger são assinados e submetidos a uma maioria simples das réplicas. Com as três empresas do projeto, são necessárias duas confirmações. Os endpoints mutáveis exigem `Idempotency-Key` igual ao ID do comando.

### `POST /api/v1/ledger/prepare`

Recebe um comando completo (`id`, `tipo`, `autor`, `chave_publica`, `nonce`, `criado_em`, `dados` e `assinatura`). A réplica valida a operação e prepara os recursos. Retorna `200` com a proposta e o voto assinado sobre seu hash ou `409` se a preparação for recusada.

### `POST /api/v1/ledger/commit`

Recebe o registro completo e o mapa `votos` assinado por uma maioria de nós configurados sobre o mesmo hash. O nó verifica o certificado antes de gravar o registro e aplicar seus efeitos. A repetição do mesmo registro é idempotente.

### `GET /api/v1/ledger/key`

Fornece o ID da empresa e a chave pública usada para verificar seus votos.

### `POST /api/v1/ledger/abort`

```json
{"id":"ldg-..."}
```

Libera os recursos de uma preparação que não alcançou quórum.

### `GET /api/v1/ledger/records`

Retorna os registros confirmados da réplica em ordem. É usado pela sincronização de uma empresa que retornou após uma falha. Cada registro é revalidado antes da importação.

### `GET /api/v1/ledger/audit`

Retorna a empresa, o número de registros, o resultado da auditoria e o estado materializado de saldos e escrows. O campo `auditoria` deve ser `válida`.

### `GET /api/v1/ledger/balance?wallet=<id>`

Retorna o saldo disponível e bloqueado de uma carteira.

### `GET /api/v1/ledger/reputation?user=<id>`

Retorna os eventos reputacionais verificáveis de uma identidade.

O formato dos comandos e todas as regras estão em [LEDGER.md](LEDGER.md).

## Códigos gerais

| Código | Significado |
| --- | --- |
| `200 OK` | Requisição concluída |
| `400 Bad Request` | Dados inválidos ou `Idempotency-Key` ausente |
| `409 Conflict` | Preparação ou transição recusada |
| `404 Not Found` | Recurso inexistente |
| `405 Method Not Allowed` | Método não aceito pelo recurso |

## Configuração

| Variável | Exemplo | Finalidade |
| --- | --- | --- |
| `VAIJUNTO_REST_ADDR` | `:8080` | Endereço da API REST local |
| `VAIJUNTO_REST_TIMEOUT` | `2s` | Limite de cada chamada para outra empresa |
| `VAIJUNTO_PARES` | `empresa-b=http://empresa-b:8080,empresa-c=http://empresa-c:8080` | IDs e URLs dos pares |
| `VAIJUNTO_LEDGER` | `dados/<id>/ledger.json` | Arquivo da réplica local |
| `VAIJUNTO_LEDGER_KEY` | `dados/<id>/ledger-node-key.json` | Chave Ed25519 do nó |

O ID local não pode aparecer na lista de pares. IDs repetidos e URLs sem `http` ou `https` são recusados durante a inicialização.

## Comportamento diante de falhas

- Falha de conexão: o par é marcado como indisponível.
- Timeout: a chamada é interrompida e o par recebe o erro `tempo limite excedido`.
- JSON inválido ou identidade diferente da esperada: o par é tratado como resposta inválida.
- Os demais pares e as operações locais continuam funcionando.
- Na busca, os pares são consultados em paralelo. Os trechos válidos das empresas disponíveis ainda formam itinerários e o cliente recebe a indicação de busca parcial e os IDs dos pares indisponíveis.
- Uma decisão pendente do coordenador é retomada após reinicialização. Falhas temporárias permanecem registradas e são tentadas novamente a cada segundo.
- Invalidações causadas pelo cancelamento de uma carona também são persistidas e repetidas até o coordenador cancelar a reserva completa.
- Se todos os participantes ainda estiverem preparados ou confirmados, a recuperação conclui o `commit`.
- Se algum participante já tiver abortado por expiração, a recuperação compensa os demais e termina sem reserva parcial.

## Acertos mensais e auditoria externa

`GET /api/v1/ledger/settlements?month=AAAA-MM` retorna `mes_utc`, os `repasses` com carteira e trecho beneficiários e `saldo_a_compensar` por par de empresas. A consulta rejeita meses inválidos.

`/api/v1/ledger/audit` verifica a cópia que o próprio servidor mantém. O comando `go run ./cmd/auditar` consulta `/api/v1/ledger/key` e `/api/v1/ledger/records`, verifica os certificados e reconstrói o estado em outra máquina. Consulte o [roteiro de validação](VALIDACAO_BAREMA.md) para os comandos de itinerário, carteira e consulta com nós desligados.
