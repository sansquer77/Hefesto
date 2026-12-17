# GASIC|Hefesto — parecer de segurança interno

17/12/2026 · **Não liberar para campanhas.** Revisão estática do checkout e testes locais selecionados. Sem ROE identificada, aceite do SOC, lista corporativa de destinos, coletor independente ou captura de pacotes. Nenhum destino de campanha foi homologado. A autorização de software local não substitui esses registros.

## Inventário

[Triagem por arquivo, linha e trecho](destinos.tsv) e [dependências](dependencias.md). A tabela abaixo consolida fluxos. O TSV registra candidatos por expressão regular em fontes e scripts, sem testes Go, com trechos limitados a 200 caracteres. Inclui exemplos, gravações em memória e respostas, portanto a contagem não representa conexões. Classes automáticas conservadoras, prevalece a análise abaixo. 1? indica função declarada com controle pendente, 2 atualização herdada, 3 investigar como crítico se alcançável fora da lista, 4 terceiros. Não abrir o TSV com avaliação de fórmulas. Não houve prova de backdoor nem exclusão de canais ocultos.

|Classe|Destino e conteúdo|Evidência|Decisão|
|---|---|---|---|
|2|GitHub Releases, versão e metadados de conexão|Antes, server/update_check.go usava api.github.com/repos/BaaRai/HEFESTO/releases/latest. Agora localHealth responde localmente|Consulta removida e update.sh interrompido|
|3/4|Resolvedores DNS públicos, nomes de ativos|enrich/enrich.go usava dnsx.DefaultResolvers|Inicialização removida. DNS do sistema e de ferramentas permanece pendente|
|3/4|Buscas DuckDuckGo, Brave, Tavily e APIs de modelos OpenAI, Anthropic ou perfil alternativo, prompts e dados da avaliação|server/manager.go, server/server_mgmt.go, agent/provider.go inclui 127.0.0.1:11434|Bloquear padrões públicos, validar inclusive destino final dos proxies e retenção|
|1? / 3|Alvos HTTP, redirecionamentos, proxy de gravação local 8788, proxies externos e resolução de nomes|agent/webfetch.go, traffic/traffic.go, intercept/target_dial.go, server/customtool.go usa PinnedDialer|Exigir ROE e filtragem externa por salto. Fora da lista é crítico|
|1? / 3|MCP e sincronização, eventos SSE, ferramentas e resultados|mcphttp/client.go usa sseURL, c.url e c.messageURL, server/sync_scopesentry.go|Validar todos os endpoints derivados e restringir IPC|
|1? / 3|SMTP, webhook, DingTalk, Feishu, WeCom, Telegram, conteúdo de alertas|notify/email.go DialContext, notify/http.go NewRequestWithContext, notify/telegram.go api.telegram.org|Desabilitar sem destino interno validado e minimização|
|3|Intérprete e processos filhos, arquivos temporários, stdin/out, rede arbitrária|server/customtool.go executa exec.CommandContext(runCtx, interp, tmp)|Isolar ou manter bloqueado. Argumentos separados não garantem segurança do script|
|1?|API local 8787, navegador, armazenamento web, extensão e ingestão de tráfego|extension/background.js, web/src/lib/api.ts, server/traffic_ingest.go|Restringir origem, sessões e acesso a capturas. Revisar links de terceiros antes de publicar|
|1?|PostgreSQL, SQLite, WAL, evidências, arquivos de tarefas, transcrições, backups, exportações, stderr|db/db.go, audittrail/ledger.go, evidence/store.go, llmrec, scripts/backup.sh, report, server/logsink.go|Segregar contas, criptografar volumes, limitar retenção e acesso|
|4|Build, CI, registries e Next.js|Dockerfile, .github, web/package.json|Scripts npm desativam telemetria Next. Validar comandos diretos e usar espelhos internos|

## Achados adicionais

- **Crítico** — o caminho de execução autônoma não prova ROE, limites de disponibilidade nem marcação universal. O main de cmd/hefesto bloqueia toda inicialização antes de run. Não é uma barreira para outros binários, scripts, chamadas diretas ou versões antigas. Manter isolados e sem credenciais. Não foi atestada proteção individual contra DoS, força bruta ou fuzzing.
- **Alto** — agent/runinfo.go ignorava o auditor. Exceção removida. Ainda pode faltar observador ou ocorrer erro apenas registrado. A cadeia SQLite com gatilhos contra UPDATE e DELETE não impede substituição ou remoção de sufixo pelo proprietário. Faltam alvo e ROE estruturados. Implementar o controle externo de agents.md. O chat auditor recebe environmentAuditTools em server/assembly.go. O leitor separado não concede permissões de banco ao modelo.
- **Alto** — db/secrets.go prevê criptografia e migração de valores legados. Verificar cobertura, custódia de chaves, backups e saídas livres. A redação por padrões no ledger não garante remoção de todo segredo.
- **Compatibilidade** — o checkout já continha o novo módulo Go, nomes de variáveis, diretórios, imagens e referências remotas. Verificar migração de segredos, volumes, consumidores e titularidade dos endereços antes de distribuir. Preservar licença e atribuição original conforme histórico Git. A lista inclui mudanças anteriores de conteúdo misto. Não houve revisão visual de imagens ou documentos binários.

## Validação restante

Não houve ciclo dinâmico, PCAP ou comparação com lista autorizada. Docker indisponível no host e nenhum laboratório sem rota externa validado. Em laboratório segregado exigir dados sintéticos, coletores simulados, captura independente em todas as interfaces inclusive loopback, IPv6 e DNS, registro de bloqueios, arquivos e IPC. Cobrir inicialização, erro, expiração, integrações simuladas, relatórios e encerramento. Comparar processo, horário, protocolo, destino e volume com a lista assinada. Preservar hashes e investigar qualquer divergência antes de liberar. A captura HTTP isolada não cobre todos os canais. CVEs, defasagem, código gerado, ofuscação e comportamento de terceiros continuam sem atestado completo.
