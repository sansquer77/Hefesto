# Manual de uso do Hefesto

Guia para Auditoria Interna, administradores Linux e SOC. Edição de 17 de dezembro de 2026.

O painel registra trabalhos, organiza revisões e produz documentos a partir de evidências existentes. O cadastro de uma campanha não inicia testes. A execução operacional está bloqueada nesta versão.

## 01   Como usar este manual

### Escolha seu ponto de partida

- **Administrador do servidor** — páginas 2, 3 e 11. Instale o painel, configure o endereço privado, crie as contas locais e valide o acesso.
- **Auditor responsável** — páginas 4, 5 e 12. Prepare a autorização e o manifesto, registre a versão e acompanhe a decisão do revisor.
- **Revisor e coordenador** — páginas 6 e 7. Confira os relatórios e a minuta do papel de trabalho antes da emissão.
- **Custodiante da trilha e SOC** — página 8. Verifique os registros de agentes e trate lacunas de integridade.
- **Equipe técnica** — páginas 9 e 10. Consulte o mapa das funções, os limites de cada componente e a solução de problemas.

### O que constitui um trabalho

Uma **campanha** agrupa versões de um trabalho administrativo. Cada versão liga um manifesto JSON ao resumo criptográfico SHA-256 de uma ROE, o documento que define as regras de engajamento. A revisão e a revogação ficam no histórico.

Uma **tarefa de agente** pertence ao mecanismo operacional separado. O painel não cria essa tarefa, não coleta automaticamente seus resultados e não faz a correspondência entre campanha e evidência. O auditor precisa conferir essa relação.

### Primeiro exercício

Use uma base de treinamento e os arquivos fictícios em `docs/exemplo-manual/`. O objetivo é produzir dois PDFs e um DOCX, localizar a evidência citada no Word e conferir a conclusão com a ROE. Não use dados de campanha real para praticar.

## 02   Instalação no servidor Linux

### Preparação do ambiente apartado

Separe uma máquina Linux com systemd, Bash, Python 3.11 ou superior e suporte a ambientes virtuais. Tenha disponíveis o checkout completo, as wheels aprovadas em /mnt/wheels e o arquivo de versões e hashes em /mnt/painel.lock e o certificado da rede administrativa. A instalação usa Gunicorn, python-docx e ReportLab. A interface web dispensa ambiente gráfico e autenticação corporativa.

Confira se a pasta docs contém os dois arquivos originais fornecidos pela equipe. Eles ficam fora do Git. Não os abra e salve novamente antes da instalação, pois a aplicação confere os hashes dos arquivos exatos.

- **PTx.1- PT Intermediário 5.docx** fornece as tabelas, os estilos e os campos do Word.
- **Prompt PT Intermediario VF 5.docx** é a referência das regras de preenchimento implementadas no gerador.

### Instalação inicial

Na raiz do checkout, siga o bloco de preparação em [deploy/README.md](../deploy/README.md). Ele instala os módulos administrativos e as páginas web em /opt/hefesto, cria a conta de serviço hefesto-painel e copia o arquivo de ambiente e a unidade systemd. Não reutilize uma pasta de instalação com dados desconhecidos.

Para repetir apenas a instalação das dependências, com o ambiente virtual já criado, e conferir os dois modelos, execute no servidor a partir da raiz do checkout.

```sh
/opt/hefesto/venv/bin/python -m pip --isolated install --no-index \
  --only-binary=:all: --require-hashes --find-links=/mnt/wheels \
  -r /mnt/painel.lock
/opt/hefesto/venv/bin/python -m pip check
cd /opt/hefesto/scripts
../venv/bin/python -c "import documentos; documentos.sources()"
```

### Antes de iniciar

O último comando deve terminar sem erro. Se o modelo estiver ausente, duplicado ou alterado, restaure a cópia aprovada. A troca de versão de um DOCX requer revisão do mapeamento das tabelas e das regras em scripts/documentos.py.

## 03   Endereço, contas e acesso remoto

### Configurar o endereço

Consulte `ip -brief address` no Linux. Em /etc/hefesto/painel.env, substitua o IP de exemplo pelo endereço privado atribuído à interface do servidor. A porta padrão é 8443.

```ini
HEFESTO_PANEL_IP=10.20.30.40
HEFESTO_PANEL_PORT=8443
HEFESTO_PANEL_CERT=/etc/hefesto/painel.crt
HEFESTO_PANEL_KEY=/etc/hefesto/painel.key
HEFESTO_PANEL_USERS=/etc/hefesto/usuarios
HEFESTO_PANEL_DB=/var/lib/hefesto-painel/governanca.sqlite
```

127.0.0.1 restringe o painel ao próprio servidor. A configuração recusa 0.0.0.0 e ::. Use o IP configurado no navegador e no campo SAN do certificado. Instale a chave e o certificado com proprietário root, grupo hefesto-painel e modo 0640. Limite a porta no firewall e na cloud à rede administrativa autorizada.

### Criar contas locais

Como administrador, crie contas individuais com senhas de pelo menos 16 caracteres. Execute uma vez para cada identificador. A senha é solicitada pelo terminal. Todos usam o mesmo perfil e acessam todas as campanhas. Não compartilhe nem reutilize identificadores.

```sh
set -eu
umask 077
cd /opt/hefesto/scripts
../venv/bin/python painel_web.py auditor1 >> /etc/hefesto/usuarios
../venv/bin/python painel_web.py revisor1 >> /etc/hefesto/usuarios
chown root:hefesto-painel /etc/hefesto/usuarios
chmod 0640 /etc/hefesto/usuarios
# Apenas instalação nova com caminho padrão
install -d -m 0700 -o hefesto-painel -g hefesto-painel /var/lib/hefesto-painel
runuser -u hefesto-painel -- ../venv/bin/python -B banco_painel.py iniciar \
  /var/lib/hefesto-painel/governanca.sqlite
systemctl daemon-reload
systemctl enable --now hefesto-backup.timer
systemctl enable --now hefesto-painel
systemctl status hefesto-painel
```

### Validar o acesso

Pela rede autorizada, abra `https://10.20.30.40:8443/` com o IP escolhido. Confira o certificado, entre e teste **Sair**. A sessão dura 30 minutos. Entre de novo com a mesma conta para retomar a edição na aba aberta. Recarregar a página descarta o formulário. Mudanças no ambiente ou nas contas exigem reiniciar o serviço. O reinício encerra as sessões.

## 04   Preparação de um trabalho

### Reunir os documentos

1. Faça uma cópia de [ROE-Modelo.md](templates/ROE-Modelo.md) em diretório restrito fora do Git. Identifique empresa, campanha, responsáveis, vigência UTC, ativos, exclusões, limites, contatos, critérios de parada e ciência do SOC.
2. Mantenha a versão aprovada sob custódia independente. O cadastro administrativo guarda o hash e as referências; o controlador operacional também valida a assinatura Ed25519 ao instalar o ROE na tarefa.

### Assinatura offline da ROE

Quando não houver HSM/KMS corporativo, gere e use as chaves em uma estação dedicada, recém-instalada e completamente offline. Desligue Wi‑Fi e Bluetooth, remova cabos de rede, impeça sincronização em nuvem e use disco criptografado. A chave privada deve permanecer em mídia criptografada, com cópia de recuperação separada, e nunca deve entrar no Hefesto, navegador, Git, e-mail, chat, container ou variável de ambiente compartilhada. Sempre que possível, duas pessoas devem aprovar o uso da chave.

Na estação offline, gere o par Ed25519:

```sh
umask 077
openssl genpkey -algorithm ED25519 -out roe-signing-key.pem
openssl pkey -in roe-signing-key.pem -pubout -out roe-public-key.pem
chmod 600 roe-signing-key.pem
```

Transfira para o Hefesto somente `roe-public-key.pem`, pelo painel **System settings → Signed ROE verification**. Compare o fingerprint mostrado pelo painel com o fingerprint SHA-256 DER calculado offline:

```sh
openssl pkey -pubin -in roe-public-key.pem -outform DER | shasum -a 256
```

Leve `roe.json` à estação por mídia controlada e assine-o sem segredos:

```sh
go run ./cmd/roe-sign -in roe.json -key roe-signing-key.pem \
  -key-id auditoria-ed25519-2026 -signed-at 2026-12-17T15:00:00Z \
  -out roe-signed.json
```

Retorne ao Hefesto somente `roe-signed.json` e instale-o na tarefa pelo controlador. O sistema verifica assinatura, hash, campanha, tarefa, janela UTC, ativos, exclusões, técnicas e limites antes das ferramentas, redirecionamentos e conexões. Para parada ou revogação imediata, use `DELETE /api/tasks/{id}/roe`. Qualquer alteração de escopo exige nova versão, novo hash e nova assinatura.
3. Use o cadastro guiado ou importe um manifesto JSON. Não inclua segredos.

### Campos do manifesto

- **campanha, empresa, responsavel e roe** identificam o trabalho, a organização, o responsável e a autorização. Mantenha o mesmo código de campanha em todas as versões.
- **versao** começa em 1 e aumenta uma unidade por revisão. **inicio** e **fim** usam UTC, por exemplo 2027-01-10T09:00:00Z. O término deve ser posterior ao início.
- **ativos** exige ao menos um IP ou nome individual. **exclusoes** lista o que fica fora. **infraestrutura** aceita IPs individuais declarados para fiscalização. Não repita endereços entre listas. O validador não resolve aliases.
- **ia** aceita null ou o bloco completo do modelo com provedor, modelo, fornecedor final, homologação, classe de dados, retenção em dias e limite em centavos de real. O cadastro não chama o OpenRouter.

### Vincular antes de assinar

Na segunda etapa, clique em **Adicionar suporte**. Informe a tarefa e escolha o Markdown original para calcular o SHA-256. Quando faltarem os campos de origem, informe a referência da conciliação. Na última etapa, use **Copiar linha da ROE** e insira a linha em um único parágrafo antes da assinatura. Use **Baixar manifesto JSON** para guardar os dados e importar depois. A opção de terminal continua disponível.

```sh
python3 scripts/governanca.py espelho manifesto.json
```

### Como registrar a conclusão

Para o Word, use uma linha própria na ROE em texto UTF-8, Markdown ou em um parágrafo DOCX. Exemplo fictício de encerramento:

```text
Conclusão do teste — A conferência identificou uma divergência
```

Não antecipe resultados no planejamento. Se a conclusão surgiu após a autorização inicial, preserve a original e registre a nova versão formal de encerramento. Essa versão possui outro hash e não herda a revisão anterior.

## 05   Cadastro, revisão e revogação

### Registrar uma versão

1. Entre com a conta do preparador. Clique em **Registrar campanha ou versão**.
2. Em **Identificação**, preencha os campos ou importe o JSON. Use **Continuar** para informar escopo, IA opcional e suportes. Em **Conferência e ROE**, anexe a ROE correspondente e clique em **Registrar**.
3. Abra **Gerenciar** para conferir o resumo, o manifesto e as decisões. **Nova versão** reaproveita o cadastro e incrementa a versão. Confira datas e informe os suportes novamente.

### Entender o dashboard

**Iniciada por** identifica a conta que registrou a primeira versão, sem possibilidade de edição pelo painel. Cada nova versão registra seu próprio autor. **Responsável na ROE** identifica a pessoa indicada no documento. Busque pelo login de quem iniciou o cadastro. A criação não representa execução de testes.

Os cartões contam a última versão por campanha. Clique em um deles para reiniciar a busca por situação. Combine texto, situação, responsável e período UTC na tabela. O intervalo inclui versões cuja janela coincida em parte ou no todo com as datas escolhidas. Escolha 10, 25, 50 ou 100 versões por página. Use **Anterior** e **Próxima** para navegar. **Limpar filtros** recupera todo o histórico.

- **Pendente** — a versão foi cadastrada e ainda não tem decisão de revisão.
- **Conferida** — atestado humano registrado. Autorização externa não verificada pelo sistema.
- **Legada** — cadastro ou revisão anterior aos controles. Emita nova versão para incluir evidências.
- **Revogada** — a decisão encerrou aquela versão. O histórico continua disponível.
- **Vencida** — o fim da janela UTC passou. A revisão dessa versão é recusada.
- **Superada** — há versão mais nova. A anterior continua disponível para consulta e documentação.

### Revisar ou revogar

O revisor entra com uma conta distinta do preparador e do responsável informado. Em **Gerenciar > Revisar**, seleciona a ROE original, informa decisão, protocolo SOC e registro independente. Clique em **Comparar ROE e manifesto**, confira assinatura, escopo, datas e evidências, marque o atestado e selecione **Registrar conferência humana**.

Para retirar a validade administrativa da versão atual, escolha **Gerenciar > Revogar**, informe a referência e confirme. A revogação é definitiva para aquela versão. Uma nova avaliação exige nova versão formal.

### Exercício

Com a conta auditor1, registre manifesto.json e roe.md da pasta de exemplo. Com revisor1, confira a mesma ROE e use referências fictícias DEC-DEMO-01, SOC-DEMO-01 e EXT-DEMO-01. Faça as exportações antes de praticar a revogação.

## 06   Exportação dos relatórios

### PDF geral do painel

Aplique os filtros e confira a contagem antes de clicar em **Exportar painel PDF**. Confira a contagem. O PDF inclui todas as páginas filtradas, inclusive versões superadas. Se os resultados mudarem, atualize antes de exportar. Os cartões permanecem globais.

### PDF de uma versão

1. Localize o trabalho e confira o número da versão. Selecione **Gerenciar > Relatório PDF**.
2. Se desejar incluir referências, selecione os relatórios Markdown do mesmo teste. Para o exercício, use relatorio.md da pasta de exemplo.
3. Clique em **Baixar PDF**. Abra o PDF identificado pela campanha, versão e data UTC. Confira empresa, responsável, período, referência e hash da ROE, contagens do escopo, decisões e hash do último evento da versão.
4. Veja as referências de suporte. Cada entrada indica arquivo, linha, trecho reconhecido e SHA-256. Sem anexos, o PDF informa que nenhum relatório foi selecionado.

### Consultar CVE e CWE sem sair da campanha

Abra **Catálogos oficiais** na tela de campanhas ou em **Gerenciar**. Escolha a aba CVE ou CWE, digite o código ou parte da descrição original e clique em **Consultar**. Abra a linha para ver os detalhes. Confira a versão e a data da cópia local. **Fechar** retorna ao trabalho.

Encontrar um código não comprova aplicabilidade. Compare produto, versão e evidência. Registre a decisão independente com o fundamento e o hash do catálogo. Uma troca da base exige nova revisão.

### Classificação dos achados

Na versão conferida vigente, use **Gerenciar > Exportar achados**, anexe os suportes e escolha Excel, CSV ou JSON. Compare a quantidade de achados com o original. Contagens isoladas não geram fichas.

**Pendente de conferência** indica ausência de validação independente. A ROE conferida não aprova referências. O PDF e o Word também distinguem a classificação do trecho original. Consulte docs/governanca.md para registrar a decisão.

### Formato aceito para evidências

Anexe todos os arquivos .md registrados na última versão conferida e vigente. Campanha, Versão e Tarefa devem coincidir com o cadastro. Arquivos sem esses campos exigem conciliação documentada. Consulte docs/governanca.md. O leitor reconhece título inicial, marcador GASIC|Hefesto em linha própria, contagens e títulos de achados em formato conhecido. Ele extrai resumos e ignora blocos de código. Guarde os suportes originais para conferir evidências que o resumo não reproduz.

O PDF administrativo e o relatório de ações do Auditor têm finalidades distintas. Não use o PDF nem o arquivo de eventos como substituto do Markdown de achados.

### Limites e custódia

- **Manifesto** até 64 KiB. **ROE** até 16 MiB. **Suportes** até 30 arquivos, cada um com no máximo 4 milhões de bytes.
- **Envio web** até 32 MiB já com a codificação Base64. O conjunto pode exceder esse total mesmo quando cada arquivo respeita seu limite.
- **Extração** até 150 referências e 4.000 caracteres por resumo. Separe trabalhos diferentes. Registre limitações se a documentação estiver incompleta.

Os arquivos baixados não ficam anexados ao cadastro. Mova-os para o repositório restrito de evidências e identifique campanha, versão e data no nome de cada cópia.

## 07   Papel de trabalho intermediário

### Gerar a minuta Word

1. Selecione a versão que contém a conclusão. Em **Gerenciar > Papel de trabalho**, carregue a mesma ROE registrada e os relatórios Markdown do teste.
2. Em **Estratégia de teste aprovada**, transcreva fielmente o texto aprovado. O PTx.1 fornecido contém apenas um espaço reservado. O gerador cria uma cópia com a estratégia informada e compara essa tabela com a do Word final.
3. Informe ordem de serviço, título do teste, período efetivamente analisado e elaborador. Não confunda o período analisado com a janela da autorização.
4. Preencha o UFC-A com base nos suportes. Não deduza a quantidade de itens analisados pela contagem de achados.
5. Clique em **Conferir e gerar minuta**. Leia a conclusão da ROE e compare as referências com as fontes. Cancele em caso de divergência. Use **Confirmar e baixar Word** para salvar a minuta.

### Exemplo de preenchimento do UFC-A

- **Universo** — três registros fictícios de revisão documental.
- **Fonte** — relatorio.md, seção Summary, e registro de conferência indicado no resumo.
- **Critério** — conferência integral dos três registros disponíveis.
- **Amostra** — três de três registros, correspondentes a 100% do universo.

### Conferência do coordenador

Na minuta, localize a referência E01 e a linha indicada por L. Abra a página de evidências e compare nome e hash do arquivo. Confira a linha no Markdown original, a estratégia, a conclusão e a paginação. Uma referência pode designar uma contagem em vez de um achado.

Sem suporte, o documento sinaliza limitação. Sem conclusão ou campos suficientes, sinaliza pendências. Mais de uma conclusão reconhecida interrompe a geração. Não aprove uma minuta que dependa de dados ausentes.

O gerador aplica regras fixas da versão conferida do prompt. Não executa o prompt em IA nem avalia sozinho a suficiência das evidências. A revisão QAR+ permanece humana. Documente as pendências fora do Word e preserve os originais.

## 08   Auditor e monitoramento de agentes

### Qual registro consultar

**Histórico administrativo** registra cadastro, revisão e revogação em governanca.sqlite. **Trilha dos agentes** registra solicitações e resultados observados em audit/actions.sqlite. O leitor scripts/auditor.py consulta essa segunda base. O painel lê uma réplica dessa trilha.

**Auditor de Ambiente** é outro componente do núcleo operacional. Consolida achados e cronologia com um perfil de IA. Não substitui a verificação da cadeia de eventos. O núcleo permanece bloqueado. Um painel vazio ou uma base administrativa nova não demonstram ausência de ações anteriores.

### Monitor no painel

Em **Campanhas**, abra **Auditor · Monitor de agentes**. A seção aberta consulta a réplica a cada dez segundos com a aba visível. Use **Pausar**, **Retomar** ou **Atualizar agora**. O horário exibido indica a leitura, não a atualidade da réplica.

Busque por agente, tarefa, ferramenta, chamada ou status. A tabela mostra os 50 eventos mais recentes. **Exportar eventos PDF** inclui até 1.000 eventos filtrados. Refine a busca para volumes maiores.

### Acompanhar uma réplica autorizada

O custodiante deve disponibilizar acesso somente leitura à réplica, incluindo WAL e SHM quando ativos. Use conta distinta do escritor e o checkout que contém scripts/auditor.py. Configure HEFESTO_AUDIT_DB no ambiente do painel e reinicie o serviço. Ajuste o caminho de exemplo e mantenha o relatório fora da pasta da trilha.

```sh
TRILHA=/replica/audit/actions.sqlite
python3 -B scripts/auditor.py "$TRILHA" --watch
```

O leitor mostra o histórico e consulta novidades a cada dois segundos. Ctrl+C encerra o acompanhamento. Leia recorded_at em UTC, agent_key, task_id, tool, phase, status e is_error. Uma linha requested indica solicitação. Uma linha result indica retorno observado. Não conte duas fases como duas ações. Compare tool_use_id quando disponível.

### Emitir o relatório e agir em caso de alerta

```sh
umask 077
python3 -B scripts/auditor.py "$TRILHA" \
  --checkpoint "$HASH_EXTERNO" > acoes.md
```

Defina HASH_EXTERNO com o último hash de evento preservado pelo custodiante. Sem referência externa, omita a opção e registre a limitação. Só aceite saída com código zero e resumo final. Em caso de falha, descarte a saída parcial, preserve a réplica, suspenda a atividade afetada e comunique Auditoria e SOC. Uma cadeia local válida não prova cobertura integral nem armazenamento WORM.

## 09   Mapa de ferramentas e funções

### Módulos administrativos disponíveis

- **Painel web** — scripts/painel_web.py e scripts/painel_web/. Login local, dashboard, gerenciamento de versões, decisões e downloads por HTTPS.
- **Cadastro por terminal** — scripts/governanca.py. Registra, revisa, revoga e emite histórico administrativo Markdown. Pode conferir um checkpoint dessa base.
- **Documentos** — scripts/documentos.py. Leitura de ROE, referências dos relatórios, composição de PDF e Word sobre o PTx.1.
- **Leitor do Auditor** — scripts/auditor.py. Acompanhamento de eventos, conferência de hashes e relatório Markdown.

### Recursos do núcleo operacional bloqueado

O repositório contém componentes adicionais. Este inventário descreve suas responsabilidades. A presença do código não indica que o serviço esteja ativo, instalado ou autorizado pelo painel.

- **Agentes e planejamento** — organização de objetivos e tarefas, distribuição entre agentes, memória, acompanhamento de cobertura e orçamento de uso dos modelos.
- **Ativos e achados** — inventário, relações entre ativos, evidências, classificação, estado de verificação, histórico de correções e reavaliações.
- **Controles** — políticas de escopo, revisão de solicitações, decisões humanas e registros. Ainda existem lacunas de fiscalização e de registro integral.
- **Tráfego e evidências** — proxy de registro, extensão de navegador, associação de requisições e respostas aos achados e armazenamento de artefatos sensíveis.
- **Integrações** — provedores de IA, busca, conectores MCP, notificações, correio e webhooks. Cada destino exige homologação própria.
- **Análise especializada** — módulos de análise de código, APIs, mudanças de software, reconhecimento, automação de navegador e engenharia reversa.
- **Relatórios e custódia** — exportações de achados, arquivos de tarefas, trilha local e consolidação de resultados. O monitor consulta apenas a réplica da trilha de eventos.

## 10   Diagnóstico e encerramento

### Se algo não funcionar

- **Painel inacessível** — confira serviço, IP atribuído, porta, rota da VPN, certificado e permissão de rede. A configuração atual valida o IP e a origem exatos. Não desative a verificação TLS.
- **Login recusado** — confirme a conta. Seis falhas em um minuto limitam novas tentativas daquele IP até o fim da janela. Identificadores duplicados impedem a inicialização.
- **Revisar não aparece** — confira se a linha é a versão atual e está pendente. Verifique o relógio UTC e a segregação entre autor, responsável e revisor.
- **Operação recusada** — confira campos obrigatórios, versão sequencial, arquivos e limites. Compare o hash do original com roe_sha256 no histórico. Não altere o banco para forçar a aceitação.
- **DOCX indisponível** — confirme os dois arquivos originais, o texto da estratégia e a existência de uma única conclusão. Verifique o formato do Markdown e o marcador.
- **Alerta do Auditor** — diferencie falta de permissão, réplica incompleta e inconsistência de hash. Nunca preencha registros ausentes manualmente.

### Comandos de diagnóstico do administrador

```sh
systemctl status hefesto-painel
journalctl -u hefesto-painel -n 50 --no-pager
sha256sum roe.md relatorio.md
```

O último comando deve ser usado na pasta dos arquivos da campanha. Logs técnicos do serviço são sensíveis. Não os publique junto aos relatórios.

### Encerrar e preservar

1. Confronte os arquivos finais com campanha, versão, referências e decisões. Registre exceções e obtenha a revisão do coordenador.
2. Guarde ROE, manifesto, documentos, suportes e hashes em local restrito. Separe o checkpoint da trilha dos agentes daquele do cadastro.
3. Registre o termo de encerramento no controle formal. O painel não possui estado Encerrada. Revogar uma versão é uma decisão distinta da conclusão normal do trabalho.
4. Remova acessos temporários conforme o procedimento interno, saia do painel e confira a pasta de downloads.

## 11   Backup e recuperação do painel

### Antes de atualizar

Guarde a versão do código, o ambiente Linux, as versões de Python e pip e as wheels com o painel.lock aprovado. O guia deploy/README.md descreve a preparação da release. A instalação offline exige os hashes das dependências diretas e transitivas. Se um pacote divergir, recupere o conjunto aprovado.

### Monitorar as cópias

O timer executa diariamente às 02h UTC. Faça uma primeira cópia manual e confira os resultados. Os comandos abaixo exigem administração do Linux.

```sh
systemctl start hefesto-backup.service
systemctl list-timers hefesto-backup.timer
journalctl -u hefesto-backup.service -n 20
```

A pasta /var/lib/hefesto-backups recebe uma cópia SQLite validada por execução. Registre fora do servidor o SHA-256 do arquivo, a quantidade de eventos e o checkpoint. Providencie cópia externa cifrada e acompanhe espaço livre e idade da última cópia. A retenção é manual. Guarde separadamente ROEs, evidências, modelos, contas, certificados, configuração e trilha do Auditor.

### Recuperar sem sobrescrever

- **Interrompa as gravações.** Suspenda o acesso, o timer, o backup e o painel. Preserve o banco original e seus arquivos auxiliares. Nunca execute iniciar para contornar uma falha.
- **Restaure em outro arquivo.** Siga os comandos da seção Continuidade e restauração em deploy/README.md. Informe o hash guardado pelo custodiante. Compare a quantidade de eventos e o checkpoint retornados com os da cópia selecionada.
- **Reconcilie as diferenças.** Uma cópia diária pode deixar de fora até 24 horas de alterações, ou mais se houver falhas. Obtenha aprovação antes de alterar HEFESTO_PANEL_DB em /etc/hefesto/painel.env.
- **Valide o retorno.** Reinicie o painel, teste acesso, histórico e exportação. Faça novo backup e reative o timer. Libere os usuários somente após a conferência. Registre o tempo de recuperação e as lacunas identificadas.

## 12   Exportar para calculadora

### Preparar os testes

1. Na versão vigente e conferida da campanha, escolha **Gerenciar > Exportar para calculadora**. O painel emite um JSON por versão. Não misture suportes de campanhas diferentes.
2. Selecione todos os relatórios Markdown vinculados à versão, inclusive os que registram zero achados. Clique em **Preparar testes**. O painel verifica os hashes e compara as contagens declaradas com os títulos de achados reconhecidos.
3. Confira a ordem de serviço, o objetivo, a data e a aplicação. Informe sigla, nome, Tier e BIA. Para trabalhos com mais de uma aplicação, adicione as demais e confira a sigla de cada teste.

### Conferir a cobertura

O painel inclui cada achado individual e cria uma linha por relatório que declara zero achados. A contagem do resumo não vira uma linha adicional. Um relatório pode reunir vários procedimentos sem detalhar quais terminaram sem falha.

Compare a lista com o plano do trabalho. Use **Adicionar teste sem registro individual** para incluir cada teste executado que ficou fora da lista. Se houver vários testes em um relatório sem achados, descreva o primeiro na linha sugerida e acrescente os demais. Não atribua efetividade a um procedimento inconclusivo.

Escolha **Sim**, **Não** ou **Oportunidade de Melhoria** para a efetividade de cada controle. O campo CWE fica vazio quando não há classificação conferida. Consulte o relatório da versão para ver as pendências. A régua dos exemplos não possui campo específico para CVE ou situação da conferência.

### Conferir a régua e baixar

Abra **Parâmetros da régua e mitigação** em cada item. Confira sobretudo os indicadores binários iniciados em Não. Os valores iniciais mImp Moderado, mViab Limitada e mRisk Baixo reproduzem o modelo V7.0. Recalcule na calculadora antes de utilizar o resultado.

Confirme a cobertura e clique em **Baixar JSON da calculadora**. Importe o arquivo na calculadora e confira a quantidade de linhas e as aplicações. Os ajustes feitos para a exportação não alteram os suportes e não são salvos no cadastro.

O arquivo docs/exemplo-manual/calculadora-v7.json contém dois itens fictícios, um com falha e um sem falha.
