# Ledger distribuído do VaiJunto 3

## Objetivo

O ledger registra fatos que precisam ser verificáveis por todo o consórcio: identidades, emissão de créditos, bloqueio e liquidação de pagamentos, cancelamentos e reputação. Ele não substitui o estado operacional das empresas; caronas, sessões e coordenação da reserva continuam na arquitetura do V2.

## Réplicas e quórum

Cada empresa mantém `dados/<empresa>/ledger.json`. Quem recebe um comando atua como proponente e envia `prepare` às três réplicas, incluindo a local. Com três empresas, o quórum é `floor(3/2)+1 = 2`.

```mermaid
sequenceDiagram
    participant A as Empresa A
    participant B as Empresa B
    participant C as Empresa C
    A->>A: prepare + validação
    A->>B: POST /ledger/prepare
    A-xC: indisponível
    B-->>A: voto assinado
    A->>A: grava registro com certificado 2/3
    A->>B: POST /ledger/commit
    Note over A,B: quórum 2/3 atingido
    C->>A: GET /ledger/records ao retornar
    C->>C: valida e importa registros
```

O `prepare` bloqueia os recursos e produz um voto Ed25519 sobre o hash da proposta. O proponente só grava a decisão depois de reunir votos da maioria para aquele hash. Após gravar a decisão no disco, envia o certificado aos pares. Se a entrega falhar, a sincronização pode buscá-lo posteriormente. Os pares verificam certificado, comando e encadeamento antes da importação.

A rede de laboratório pressupõe que os endereços configurados dos pares são confiáveis para obter suas chaves públicas iniciais. Arquivos existentes continuam legíveis localmente. Registros de versões anteriores, sem certificado, precisam estar presentes nas réplicas que vão reutilizar aqueles dados. Para uma demonstração nova, use diretórios de dados novos para iniciar as três réplicas na mesma versão.

Esse protocolo tolera uma falha por indisponibilidade. Não é consenso bizantino: duas empresas maliciosas ainda poderiam formar maioria. Essa limitação é explícita no protótipo.

## Estrutura de um comando

```json
{
  "id": "ldg-...",
  "tipo": "bloquear_escrow",
  "autor": "wallet-...",
  "chave_publica": "base64...",
  "nonce": 2,
  "criado_em": "2026-11-14T20:00:00Z",
  "dados": {},
  "assinatura": "base64..."
}
```

A assinatura Ed25519 cobre todos os campos acima, exceto a própria assinatura. O `nonce` deve ser exatamente o anterior mais um, impedindo repetição. O ID da carteira é a impressão SHA-256 truncada da chave pública.

## Estrutura de um registro

O registro confirmado adiciona:

- `anteriores`: hash anterior de cada recurso afetado;
- `hash`: SHA-256 do comando, assinatura e predecessores ordenados;
- `confirmado_em`: instante de confirmação.

Os recursos incluem carteiras, identidades, escrows e itinerários. Uma operação que mexe em várias carteiras cria um único registro ligado a todas elas, dando atomicidade lógica à liquidação.

## Operações

| Operação | Assinante autorizado | Efeito |
|---|---|---|
| `registrar_identidade` | a própria identidade | fixa chave, perfil e empresa |
| `emitir_creditos` | nó autorizado | credita uma recarga simulada aprovada |
| `bloquear_escrow` | passageiro | move créditos de disponível para bloqueado |
| `liquidar_escrow` | nó autorizado | operação legada para escrows anteriores ao novo fluxo |
| `concluir_carona` | motorista da carona | registra a conclusão e liquida o itinerário quando todas as caronas terminarem |
| `cancelar_escrow` | nó autorizado | devolve e/ou retém valores |
| `registrar_viagem` | motorista | inicia a carona e registra quem embarcou |
| `registrar_reputacao` | participante | cria evento reputacional verificável |

Nós autorizados usam identidades `node:<empresa>`, cujas chaves ficam em `ledger-node-key.json`. A primeira declaração válida fixa a chave do nó; operações seguintes precisam usar a mesma chave.

## Regras financeiras

- O total dos beneficiários precisa ser positivo e caber no saldo disponível.
- Uma carteira nova começa com saldo zero.
- Cada recarga possui referência única; repeti-la não duplica tokens.
- Um escrow só pode ser bloqueado uma vez.
- Escrow liquidado ou cancelado não pode mudar novamente.
- Liquidação credita todos os beneficiários no mesmo comando.
- Cancelamento exige que `devolução + retenções = valor total`.
- Cancelamento antecipado devolve 100%.
- Cancelamento tardio devolve 80% e retém 20% por trecho.
- Cancelamento do motorista devolve 100%.
- Depois que um embarque é confirmado, o escrow não pode mais ser cancelado.
- A liquidação exige presença e conclusão de cada carona do itinerário.
- Cada réplica calcula a retenção usando a hora assinada e a primeira saída do escrow. Valores menores que uma unidade de crédito são arredondados para baixo.
- Nesta versão, ausência confirmada cancela o escrow e devolve todo o valor, pois o enunciado não define multa por ausência e a liquidação parcial não é permitida.

## Repasse e acerto mensal

A conclusão final debita o escrow, credita a empresa pagadora e repassa o valor por trecho aos motoristas na mesma transição do ledger. A empresa pagadora é a empresa da reserva e cada repasse registra também a empresa do motorista. Consulte `GET /api/v1/ledger/settlements?month=AAAA-MM` em qualquer réplica. A resposta usa mês UTC e informa os repasses e o saldo líquido a compensar. Saldo negativo indica valor a pagar e positivo indica valor a receber. O endpoint gera o demonstrativo de compensação e a transferência de acerto entre empresas continua sendo operacional.

## Registro de viagem

O passageiro consulta o código em “Minhas reservas” e o informa ao motorista no embarque. O terminal do passageiro deriva um código de 16 caracteres por reserva e carona usando a chave privada local. A reserva assinada guarda o hash do código no escrow. O motorista digita o código recebido e cada réplica confere o hash ao validar `registrar_viagem`. O código apresentado integra o registro confirmado e só vale para aquela reserva e carona. A lista de passageiros vem dos escrows replicados e funciona também com reservas coordenadas por outra empresa.

Reservas confirmadas antes da implantação do código preservam o histórico registrado. Para usar a confirmação de presença em uma reserva antiga ainda ativa, cancele e faça uma nova reserva.

## Recarga da carteira

O pagamento com cartão é deliberadamente simulado para a apresentação acadêmica. O cliente não coleta número, validade ou código de segurança reais. Depois da confirmação, um nó autorizado emite os tokens com `emitir_creditos`; as demais réplicas validam assinatura, carteira, valor, nonce e referência antes de formar o quórum.

O ledger valida o escrow bloqueado e a carteira do motorista. Cada carona pode ser iniciada e concluída uma vez. O pagamento ocorre na transição que conclui a última carona com presença registrada no itinerário.

## Reputação

O ledger registra os participantes de cada itinerário a partir do escrow. Uma avaliação só passa se:

1. a assinatura pertence ao autor;
2. o itinerário existe no histórico;
3. autor e alvo participaram dele;
4. a nota está no intervalo aceito;
5. o evento ainda não foi registrado.

Avaliações exigem escrow liquidado. O passageiro pode denunciar um motorista da própria reserva, identificando a ocorrência no terminal. A rede registra cancelamento tardio na reputação do passageiro. O motorista registra ausências junto com a lista de presença no início da carona.

## Persistência e auditoria

O arquivo é reescrito com temporário, `fsync`, backup e renomeação. Ao abrir, a réplica reproduz todos os registros e compara assinaturas, nonces, hashes e transições. Qualquer divergência impede a inicialização.

Auditoria manual:

```powershell
Invoke-RestMethod http://localhost:8081/api/v1/ledger/audit
Invoke-RestMethod "http://localhost:8081/api/v1/ledger/balance?wallet=wallet-..."
Invoke-RestMethod "http://localhost:8081/api/v1/ledger/reputation?user=wallet-..."
```

Os testes correspondentes estão em `ledger/store_test.go`, `servidor/ledger_distribuido_test.go` e `servidor/fluxo_ledger_test.go`.
