# Roteiro de apresentação do VaiJunto 3

## Preparação

Na raiz do projeto:

```powershell
.\scripts\validar-entrega.ps1
.\scripts\preparar-demonstracao.ps1 -Data "2026-12-05"
```

Abra quatro terminais: passageiro, motorista, logs e auditoria. Crie contas novas para a demonstração; isso gera as chaves e evita depender dos usuários legados do V2.

## Divisão sugerida da dupla

### Matheus (primeiro a apresentar) — arquitetura distribuída

1. Mostrar as três empresas no `docker compose ps`.
2. Explicar TCP para clientes e REST entre empresas.
3. Mostrar que cada empresa possui seus próprios `estado.json`, `usuarios.json` e `ledger.json`.
4. Buscar o itinerário Salvador → Montes Claros com três empresas.
5. Explicar o prepare/commit dos assentos e a coordenação temporária herdada do V2.

### Segundo integrante — blockchain/ledger e segurança

1. Cadastrar um passageiro e mostrar a carteira criada.
2. Mostrar que a carteira nova começa zerada.
3. Usar “Recarregar conta”, digitar um valor e confirmar o cartão fictício.
4. Mostrar a emissão no ledger e o novo saldo.
5. Confirmar a reserva e mostrar o valor bloqueado em escrow.
6. Explicar assinatura, nonce, hashes e quórum 2/3.
7. Abrir “Minhas reservas” no terminal do passageiro e digitar o código exibido no terminal do motorista ao iniciar a corrida.
8. Mostrar que o saldo continua bloqueado após o embarque. Concluir a corrida no menu do motorista e repetir para cada carona do itinerário.
9. Mostrar o pagamento após a última conclusão e registrar uma avaliação pelo passageiro.
10. Abrir `/api/v1/ledger/audit`, `/api/v1/ledger/settlements?month=AAAA-MM` e a reputação pública.

## Demonstração principal

1. Motorista publica ou o preparador cria os três trechos.
2. Passageiro busca uma rota com conexão.
3. Passageiro recarrega a carteira usando o cartão fictício.
4. Passageiro confirma a reserva; destacar que o pagamento é assinado no cliente.
5. Em **Meu saldo**, confira a redução do saldo disponível e o aumento do saldo reservado para viagens.
6. Cada motorista inicia sua corrida e confere os códigos de embarque.
7. Concluir cada carona. Mostrar o pagamento liberado após a última conclusão.
8. O passageiro avalia o motorista e consulta a reputação pública.

Comandos úteis:

```powershell
Invoke-RestMethod http://localhost:8081/api/v1/consortium/health
Invoke-RestMethod http://localhost:8081/api/v1/ledger/audit
Invoke-RestMethod http://localhost:8082/api/v1/ledger/audit
Invoke-RestMethod http://localhost:8083/api/v1/ledger/audit
```

## Demonstração de tolerância a falha

Repita o cenário em três computadores conforme o [roteiro de inicialização](roteiro_inicializacao.md). Para o teste de adulteração, use uma cópia do volume de demonstração de um nó com o nó parado. Preserve o volume original para recuperação. Confirme no log e na auditoria que a réplica com o histórico alterado é rejeitada e que os outros dois nós continuam processando recargas. O teste automatizado abaixo simula uma réplica atrasada recebendo histórico incorreto e, depois, uma cópia íntegra.

```powershell
go test ./servidor -run TestLedgerDistribuidoMantemQuorumComUmNoForaERecuperaReplica -v
```

1. Pare a empresa C: `docker compose stop empresa-c`.
2. Cadastre ou execute uma operação financeira pelas empresas A/B.
3. Mostre que o quórum 2/3 ainda confirma.
4. Volte C: `docker compose start empresa-c`.
5. Aguarde alguns segundos e mostre que as contagens de registros convergem.

## Perguntas prováveis

**Isso é uma blockchain pública?**  
Não. É um ledger permissionado do consórcio, replicado nas três empresas. A solução usa os conceitos necessários ao problema sem mineração ou criptomoeda externa.

**Onde está a descentralização?**  
Cada empresa mantém dados, servidor e réplica próprios. Nenhuma réplica isolada confirma uma operação quando as três estão configuradas.

**Por que manter o protocolo de reserva e o ledger separados?**  
Assentos pertencem à empresa que publica a carona; créditos e reputação precisam de uma visão compartilhada. A separação preserva a arquitetura do V2 e deixa as responsabilidades claras.

**Como evitam gasto duplo?**  
Assinatura, nonce sequencial, validação de saldo e bloqueio dos recursos durante o prepare. Duas réplicas precisam validar a mesma transição.

**Como o passageiro consegue tokens?**

Pelo menu “Recarregar conta”. O pagamento é simulado com um cartão fictício; após a aprovação, a empresa assina uma emissão com referência única e o ledger exige quórum 2/3.

**O que ocorre se uma empresa cair?**  
Com duas disponíveis, o ledger continua. Buscas podem ser parciais. A réplica atrasada sincroniza ao voltar.

**E se duas empresas caírem?**  
Operações novas do ledger são recusadas por falta de quórum; leituras locais continuam. Isso evita aceitar uma transação sem maioria.

**Como provam que ninguém alterou o arquivo?**  
Na abertura, a aplicação reproduz o histórico e recalcula assinaturas, nonces, predecessores e hashes. Qualquer diferença impede a inicialização.

## Encerramento

Enfatize três resultados: a arquitetura do V2 foi mantida; pagamentos e reputação agora são assinados e auditáveis; a aplicação continua funcional com uma empresa indisponível.
