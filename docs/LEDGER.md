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
    A->>A: commit
    A->>B: POST /ledger/commit
    Note over A,B: quórum 2/3 atingido
    C->>A: GET /ledger/records ao retornar
    C->>C: valida e importa registros
```

O `prepare` bloqueia os recursos lógicos envolvidos por até 20 segundos. Se o quórum não for alcançado, as preparações aceitas são abortadas. A sincronização roda a cada dois segundos e só importa registros cuja assinatura, transição e encadeamento sejam válidos.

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
| `liquidar_escrow` | nó autorizado | paga todos os beneficiários atomicamente |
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
- A liquidação ocorre quando cada trecho possui registro de presença assinado pelo respectivo motorista.

## Registro de viagem

O motorista seleciona sua carona e confere individualmente os passageiros elegíveis. A lista vem dos escrows replicados, portanto funciona também quando a reserva foi coordenada por outra empresa. O comando `registrar_viagem` contém empresa, carona, motorista e as carteiras presentes.

## Recarga da carteira

O pagamento com cartão é deliberadamente simulado para a apresentação acadêmica. O cliente não coleta número, validade ou código de segurança reais. Depois da confirmação, um nó autorizado emite os tokens com `emitir_creditos`; as demais réplicas validam assinatura, carteira, valor, nonce e referência antes de formar o quórum.

O ledger valida que cada passageiro possui escrow bloqueado e que o motorista é beneficiário daquele trecho. A carona só pode ser iniciada uma vez. Quando todos os trechos de um escrow possuem presença, o nó libera o pagamento de forma atômica.

## Reputação

O ledger registra os participantes de cada itinerário a partir do escrow. Uma avaliação só passa se:

1. a assinatura pertence ao autor;
2. o itinerário existe no histórico;
3. autor e alvo participaram dele;
4. a nota está no intervalo aceito;
5. o evento ainda não foi registrado.

O servidor também exige que o escrow esteja liquidado após os registros de embarque.

## Persistência e auditoria

O arquivo é reescrito com temporário, `fsync`, backup e renomeação. Ao abrir, a réplica reproduz todos os registros e compara assinaturas, nonces, hashes e transições. Qualquer divergência impede a inicialização.

Auditoria manual:

```powershell
Invoke-RestMethod http://localhost:8081/api/v1/ledger/audit
Invoke-RestMethod "http://localhost:8081/api/v1/ledger/balance?wallet=wallet-..."
Invoke-RestMethod "http://localhost:8081/api/v1/ledger/reputation?user=wallet-..."
```

Os testes correspondentes estão em `ledger/store_test.go`, `servidor/ledger_distribuido_test.go` e `servidor/fluxo_ledger_test.go`.
