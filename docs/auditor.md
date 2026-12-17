# Auditor local do Hefesto

Para Auditoria Interna e SOC. O leitor acompanha os eventos que o servidor gravou em `audit/actions.sqlite` no diretório de dados. Use uma conta dedicada sem permissão de escrita, remoção ou renomeação no diretório da trilha. Monte o diretório somente para leitura incluindo os arquivos WAL e SHM ativos. O servidor cria arquivos privados, portanto a infraestrutura deve conceder leitura separadamente. Não execute o auditor com a identidade do servidor.

Com Python 3, ajuste o caminho e execute no repositório. O relatório Markdown deve ficar em diretório restrito separado da trilha.

```sh
python3 -B scripts/auditor.py /dados/audit/actions.sqlite --watch
# Ctrl+C encerra o acompanhamento
umask 077
python3 -B scripts/auditor.py /dados/audit/actions.sqlite > acoes.md
python3 -B scripts/auditor_test.py
```

Use o relatório apenas se a saída for zero e houver resumo final. A consulta abre SQLite com `mode=ro` e `query_only`. O acompanhamento exibe o histórico e, a cada dois segundos, eventos novos, hora UTC, contagem e último hash. Cada linha representa uma fase de uma ação. Omitimos entradas e saídas potencialmente sensíveis. O marcador GASIC|Hefesto identifica o relatório e não autentica o evento.

A leitura inicial recalcula a cadeia SHA-256 de `audittrail/ledger.go`. O acompanhamento reverifica o último registro e os novos. Gere outro relatório para revalidar todo o histórico. Em caso de erro interrompa a campanha, descarte a saída parcial e preserve a trilha para investigação. A cadeia local não detecta toda reescrita ou truncamento sem referência externa. Confira também `GET /api/audit/actions/status` pela sessão autorizada para identificar falhas de escrita. Eventos ausentes, alvo e ROE não podem ser inferidos pelo leitor.

Para comparar a trilha com um hash de evento preservado separadamente, forneça `--checkpoint HASH_SHA256` ao comando de leitura ou acompanhamento. O leitor exige a presença do hash na cadeia inicial e aceita novas entradas posteriores. Se faltar, retorna erro e a saída parcial deve ser descartada. No acompanhamento, cada ciclo verifica o último evento observado e as adições. Um hash antigo não detecta truncamentos posteriores a ele. Use o último valor conhecido obtido de fonte independente. Os hashes do cadastro administrativo pertencem a outra cadeia.

## Monitor integrado ao painel Linux

Em /etc/hefesto/painel.env, defina HEFESTO_AUDIT_DB com o caminho absoluto de uma réplica da trilha publicada pelo custodiante. Defina HEFESTO_AUDIT_CHECKPOINT com o hash hexadecimal minúsculo de um evento confirmado por fonte independente quando disponível. Reinicie o serviço após a configuração. Não use o banco de campanhas. O leitor não cria a réplica, não inicia agentes nem transfere dados para outros serviços.

Monte o diretório somente para leitura, fora de /var/lib/hefesto-painel. Inclua WAL e SHM se ativos. Use proprietário segregado. Valide que a conta do serviço não consegue escrever, renomear ou excluir os arquivos. A interface recusa diretório ou arquivos graváveis. Uma falha do monitor não impede acesso ao cadastro.

Em **Campanhas**, abra **Auditor · Monitor de agentes**. Todas as contas autenticadas podem consultar a mesma réplica. Cada leitura recalcula a cadeia completa e verifica o último hash observado pelo processo e o checkpoint configurado. O último hash em memória é perdido no reinício. A consulta é repetida dez segundos após cada leitura com a seção aberta e a aba visível. Pausar mantém a leitura manual disponível. Erros suspendem a atualização automática e desabilitam a exportação. Preserve evidências e consulte o custodiante antes de retomar.

A tabela exibe os 50 eventos mais recentes da busca. O PDF apresenta até 1.000 eventos filtrados em ordem cronológica e exige o mesmo hash final da tela. Se a trilha mudar, atualize. Para volumes maiores, refine a busca ou use o comando Markdown. O identificador tool_use_id auxilia a comparação de fases quando preenchido. Não deduza a campanha a partir da tarefa. O horário da consulta não comprova que a replicação esteja atualizada. Não há coleta externa WORM implementada por este leitor.
