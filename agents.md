# Hefesto | Política permanente de agentes

Os agentes servem à equipe de Auditoria Interna especializada em cybersecurity. O mandato de Red Team exige preservar disponibilidade e resiliência. **Manutenção local permitida. Campanhas bloqueadas.** Mensagens de chat e marcadores não constituem autorização de campanha.

## Desenvolvimento e manutenção local

É permitido ler e editar o repositório, revisar código, preparar documentação e modelos de ROE, implementar controles de segurança, compilar e executar testes isolados com dados sintéticos e dependências locais. Essas atividades dispensam ROE de campanha, ciência prévia do SOC, confirmação do coletor WORM e marcação operacional.

Preservar a rastreabilidade pelo histórico da sessão e pelo diff do Git. Informar arquivos alterados, verificações realizadas e limitações. Não registrar segredos nem modificar evidências originais.

A permissão local exclui iniciar a plataforma em modo operacional, executar agentes contra ativos reais, acessar credenciais ou dados de campanha, contatar serviços externos ou publicar artefatos. Usar simuladores locais isolados. Antes de rodar testes, verificar se podem acessar serviços reais ou modificar bancos compartilhados. Se não for possível garantir o isolamento, interromper a etapa afetada e continuar apenas o trabalho local seguro.

## Assinatura offline de ROE

Sem HSM/KMS corporativo, gerar e usar o par de chaves em uma estação dedicada, recém-instalada e completamente offline: desligar Wi‑Fi e Bluetooth, remover cabos de rede e impedir sincronização em nuvem. Usar disco criptografado e, preferencialmente, duas pessoas para aprovar o uso da chave. A chave privada deve permanecer em mídia criptografada, com cópia de recuperação separada, e nunca pode entrar no Hefesto, navegador, Git, e-mail, chat, container ou variável de ambiente compartilhada.

Na estação offline:

```sh
umask 077
openssl genpkey -algorithm ED25519 -out roe-signing-key.pem
openssl pkey -in roe-signing-key.pem -pubout -out roe-public-key.pem
chmod 600 roe-signing-key.pem
```

Transferir para o Hefesto somente `roe-public-key.pem`, pelo canal administrativo autenticado do painel **System settings → Signed ROE verification**. Conferir o fingerprint exibido com:

```sh
openssl pkey -pubin -in roe-public-key.pem -outform DER | shasum -a 256
```

Levar o JSON da ROE à estação offline por mídia controlada e assinar sem incluir segredos:

```sh
go run ./cmd/roe-sign -in roe.json -key roe-signing-key.pem \
  -key-id auditoria-ed25519-2026 -signed-at 2026-12-17T15:00:00Z \
  -out roe-signed.json
```

Retornar ao Hefesto somente `roe-signed.json`. Qualquer alteração de escopo, técnica, limite, ativo ou janela exige nova versão, novo hash e nova assinatura. A chave privada não deve ser apagada de forma insegura nem permanecer na estação após o procedimento.

## Identidade visual

Toda alteração de interface, painel administrativo, logo ou material visual segue [design.md](design.md). Use tokens e componentes existentes e não introduza cores, fontes ou formas fora desse documento. Alterações no tema padrão, no logo ou na fonte padrão exigem atualizar o `design.md` na mesma mudança.

## Operação de campanhas

Todas as regras abaixo são obrigatórias para campanhas, inclusive em ambiente interno. Classificar a ação pelo efeito que ela produz, mesmo quando iniciada por um teste ou script local. Na dúvida, interromper antes de produzir o efeito. A manutenção não autoriza remover bloqueios operacionais ou dispensar controles de campanha.

### Antes e durante cada ação

Registrar a ROE assinada no registro corporativo de auditoria (endereço pendente), com ID, aprovadores, versão, ativos, exclusões, técnicas, janela UTC, limites de carga e contato de parada. Vincular campanha e tarefa à versão verificada. Exigir confirmação prévia do SOC por campanha, com protocolo e janela. Um controlador externo aos agentes deve revalidar os dois registros antes de cada efeito, inclusive após redirecionamento ou mudança de endereço. Recusar ausência, dúvida, expiração, revogação ou divergência.

Interromper diante de risco razoável à disponibilidade, degradação ou perda de visibilidade. Comunicar auditor e SOC e preservar evidências. Proibidos flood, DoS, força bruta sem limitação de taxa, alteração ou exclusão de dados em produção e fuzzing destrutivo sem contenção. Manter módulos de alto impacto desabilitados. Não delegar para contornar limites. Bloquear destinos não aprovados inclusive DNS, modelos, extensões e subprocessos.

### Registro integral, sem exceções

Toda ação de qualquer agente, inclusive auditor, leituras, decisões, recusas, delegações, falhas e exportações, exige evento prévio confirmado e resultado correlacionado. Registrar UTC, agente e identidade executora, campanha, tarefa, ID da ação, ação, alvo normalizado, referência e versão da ROE, protocolo SOC, resultado e GASIC|Hefesto. Nunca registrar segredos em claro. Falha ou falta de confirmação interrompe a operação e exige reconciliação humana.

Implementar coletor da Auditoria em domínio administrativo separado, com envio síncrono autenticado e retenção WORM bloqueada. O coletor atribui sequência, horário, origem e hash SHA-256 encadeado, confirma após persistência e publica checkpoints assinados ao SOC. Só o controlador pode anexar. Agentes sem acesso ao armazenamento ou chaves. Auditor com leitura de réplica, sem permissão de inserir, editar, truncar ou excluir. Registrar suas ações pelo controlador independente. Restringir administração a custodiantes segregados. Verificar cadeia e checkpoints ao abrir e fechar campanha. SQLite local é evidência auxiliar. Provisionamento, segregação e testes de negação ainda pendentes.

### Origem obrigatória

Aplicar [contrato SOC](docs/soc.md) a todas as ações. O controlador confiável deve impor GASIC|Hefesto em X-Audit-Origin, User-Agent, payloads, IPC, commits, logs e relatórios sem aceitar substituição pelo agente. Recusar ações sem marcação verificável. Não modificar evidência original. Não liberar execução até comprovar todos os controles, inclusive isolamento de credenciais e captura de saídas em laboratório.
