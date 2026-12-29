# Avaliação de notificações e destinos

17/12/2026 · revisão estática local

## Resultado da remoção

O runtime de notificações agora registra somente `email`. DingTalk, Feishu,
WeCom, Webhook genérico e Telegram não têm mais adaptadores, constantes aceitas,
rotas de envio ou campos de configuração no painel.

Como esta é uma versão green field, a migração `0006_reset_notification_data`
apaga eventos, entregas e configurações cifradas do subsistema de notificações.
Ela não toca em achados, evidências, tarefas ou outros segredos da aplicação.

## Contas, tokens e endpoints encontrados

Não foram encontrados, no código de produção ativo, contas, tokens, URLs de API
ou credenciais desses cinco canais. As ocorrências restantes são referências
históricas/documentais, listas de teste que garantem a rejeição dos tipos antigos,
ou inventário legado (`CHANGELOG.md`, `docs/destinos.tsv` e comentários de
migrações anteriores); não são caminhos de execução.

O único egress de notificação ativo é `notify/email.go`, via SMTP. Host, porta,
TLS, usuário, senha, remetente e destinatários vêm do registro de canal salvo
pelo painel. A validação exige host, porta, remetente e pelo menos um destinatário;
não existe destinatário padrão ou endereço fixo de envio no código de produção.
Os endereços `hefesto@example.com`, `a@example.com` e similares encontrados são
placeholders ou fixtures de teste, não destinos operacionais.

O SMTP mantém a proteção de egress contra loopback, link-local, multicast e
metadata; relay local exige o opt-in explícito `HEFESTO_NOTIFY_ALLOW_LOCAL=1`.

## Limite da garantia

Esta alteração restringe o subsistema de notificações. O produto continua tendo
outros egresses funcionais por desenho — provedores LLM, MCP, busca, ferramentas
HTTP/Bash, ScopeSentry e a extensão de navegador — que não são canais de
notificação. Portanto, uma garantia global de que nenhum dado identificado sai
por qualquer outro meio exige um controlador de egress central com allowlist,
classificação de dados e bloqueio independente. A política de campanhas continua
exigindo ROE, SOC, isolamento e captura independente antes de qualquer operação.
