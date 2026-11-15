# Segurança e modelo de ameaças

## Propriedades implementadas

| Risco | Controle |
|---|---|
| Comando forjado | assinatura Ed25519 |
| Troca de chave | identidade fixa no primeiro registro |
| Repetição de comando | nonce crescente e ID idempotente |
| Recarga duplicada | referência única registrada no ledger |
| Gasto duplo | saldo validado e recursos bloqueados no prepare |
| Mudança de preço ou beneficiário | escrow comparado ao itinerário do servidor |
| Histórico adulterado | hash encadeado e reprodução integral na abertura |
| Pagamento parcial | liquidação multi-beneficiário em um registro |
| Motorista declarar passageiro alheio | presença limitada aos escrows de sua própria carona |
| Avaliação falsa | participação e viagem concluída obrigatórias |
| Senha exposta no arquivo | bcrypt com migração do legado SHA-256 |
| Arquivo parcialmente escrito | temporário, fsync, backup e renomeação |
| Réplica indisponível | quórum 2/3 e sincronização posterior |

As chaves privadas dos clientes ficam somente em `identidades/`. O diretório está no `.gitignore`. As chaves dos nós ficam no diretório de dados de cada empresa e devem ser protegidas como segredo.

A recarga usa apenas um cartão fictício exibido pelo programa. Nenhum número de cartão real é solicitado, transmitido ou persistido.

## Fronteiras de confiança

- O terminal do usuário é responsável por proteger sua chave privada.
- Cada empresa controla sua réplica e seu estado operacional.
- O consórcio aceita uma operação quando a maioria simples das réplicas concorda.
- Os endpoints públicos de saldo e reputação revelam somente dados do ledger.
- Tokens de sessão e senhas não são compartilhados entre empresas.

## O que o protótipo não promete

- O tráfego REST/TCP não está criptografado. Em produção, usar TLS e mTLS.
- Não há HSM ou cofre externo para as chaves.
- O consenso não é tolerante a participantes bizantinos.
- Os endpoints entre empresas não possuem firewall/autorização de aplicação.
- JSON em arquivo não substitui banco transacional com WAL e snapshots.
- Privacidade e direito ao apagamento exigiriam desenho jurídico e criptográfico adicional.

## Procedimento diante de adulteração

1. Não edite `ledger.json` manualmente.
2. Preserve o arquivo e os logs para análise.
3. Compare a réplica com as outras duas pelo endpoint `/api/v1/ledger/records`.
4. Restaure a cópia íntegra somente com os servidores parados.
5. Reinicie e confirme `/api/v1/ledger/audit`.

O servidor falha de forma segura: se o histórico local não for reproduzível, ele não começa a atender.

## Recomendações para uma evolução real

1. TLS/mTLS e rotação de certificados entre empresas.
2. Autorização por endpoint e limitação de requisições.
3. Chaves em vault/HSM e recuperação segura da carteira.
4. Banco com log antecipado e backups assinados.
5. Consenso BFT ou serviço de ordenação formal.
6. Monitoramento, métricas e alertas de divergência.
7. Testes de invasão e revisão criptográfica independente.
