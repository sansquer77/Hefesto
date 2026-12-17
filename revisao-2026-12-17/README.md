# Revisão de usabilidade e operação do Hefesto

17 de dezembro de 2026 · Auditoria Interna · GASIC|Hefesto

**Parecer — adequado para treinamento com dados sintéticos. Não recomendo homologar o painel como sistema de registro oficial de auditoria nesta versão.** A principal lacuna é a possibilidade de produzir documentos aparentemente válidos a partir de materiais de trabalhos diferentes. A segunda é a dificuldade de diferenciar uma base nova de uma base ausente ou incompleta.

A avaliação considera a árvore local sobre b1c9136e, incluindo arquivos ainda fora do Git. A versão do commit isolado não representa o painel testado. Os números de linha se referem a esta árvore. O relatório não altera a aplicação.

## Alcance e confiança na avaliação

- **Executado** — 11 testes Python, testes Go de report e audittrail sem rede, verificação de sintaxe do JavaScript e git diff --check. Todos passaram. O último comando não cobre arquivos novos fora do índice.
- **Navegador** — Edge em perfil temporário, HTTPS local, certificado sintético aceito apenas no teste, porta efêmera, banco temporário, sem requisições da página a outros destinos. Login, cadastro, listagem, dois downloads PDF, download DOCX, tentativa de autorrevisão recusada e saída. Inspeção visual em [1280 × 800](desktop.png) e [390 × 844](celular.png).
- **Casos adicionais** — chamadas diretas à camada administrativa e inspeção do texto de PDF e das tabelas Word. Foram usados os arquivos de docs/exemplo-manual e variações sintéticas. Não representam incidentes ocorridos com dados reais.
- **Inspeção de código** — instalação Linux, configurações, documentação, inicialização Go, captura de eventos, leitura de trilhas e integração contínua. O núcleo de agentes, o frontend operacional Next.js e a infraestrutura externa não foram exercitados. Nenhuma campanha operacional foi iniciada.
- **Ainda sem validação** — Gunicorn, systemd, permissões de uma instalação Linux limpa, certificado da organização, cloud, VPN, restauração em outro host, múltiplos usuários simultâneos, leitores de tela e testes com auditores humanos. O ensaio HTTPS usou wsgiref. Não há atestado de produção, de cobertura de todos os arquivos do fork ou de segurança ofensiva.

## Onde a aplicação funciona bem

O fluxo administrativo é independente do motor de agentes. Na tela de computador, os cartões e a lista de versões ficam visíveis juntos. O servidor usa o identificador da sessão para as decisões web, confere o hash do documento e rejeitou a revisão pelo próprio preparador. Os controles de versão evitam repetir a mesma ROE na campanha. O exportador preserva a tabela da estratégia preparada e o leitor de ações abre SQLite em modo de leitura. São controles úteis com limites descritos abaixo.

## Achados prioritários

P0 impede confiar no resultado documental. P1 exige correção ou controle compensatório antes de um piloto com dados reais. P2 afeta eficiência, manutenção ou crescimento. A prioridade indica impacto operacional, não uma classificação de vulnerabilidades.

### 01 · P0 · Evidências de outra campanha chegam ao PDF e ao Word

**Reproduzido.** Cadastrei TREINO-001. Em uma cópia do relatório de exemplo troquei o identificador para TREINO-002 e inseri OUTRO-TESTE no título do achado. Os dois formatos da primeira campanha incluíram o achado da segunda. O PDF não exige a ROE e o Word confere a ROE, mas não o vínculo dos suportes. O usuário pode detectar a divergência manualmente, porém o título que identifica a outra campanha pode não aparecer na extração.

**Evidência** — scripts/documentos.py:77–114, scripts/painel_web.py:89–110, scripts/painel_web/painel.js:114–120. O marcador identifica o formato esperado. O hash calculado na importação identifica os bytes recebidos. Nenhum deles comprova a associação ao trabalho.

**Aceite** — associar campanha, versão, tarefa e hash do suporte a um registro de evidências conferido. Recusar divergências em ambas as saídas. Para fontes legadas sem vínculo, exigir reconciliação documentada e exibir limitação na minuta. Testar arquivos de dois trabalhos com o mesmo nome.

### 02 · P0 · Revisão administrativa pode ser confundida com validação da ROE

**Reproduzido.** Registrei um manifesto válido com um texto sem correspondência com o trabalho. Uma segunda identidade revisou os mesmos bytes com referências declaradas. O cartão passou a Revisada. A interface avisa que a execução permanece bloqueada, mas a tela de decisão não exibe uma comparação entre manifesto, autorização e versão anterior.

**Evidência** — scripts/governanca.py:124–150, scripts/campanhas.py:17–24, scripts/painel_web/painel.js:87–98. O registro é declaratório, como previsto no guia. A igualdade do arquivo não valida conteúdo, vigência externa, signatários ou ciência do SOC.

**Aceite** — distinguir revisão registrada de autorização verificada. Exibir os dados críticos lado a lado, exigir identificação do registro independente e atestar a conferência humana vinculada ao hash. Se não houver verificação independente, manter o estado explicitamente não verificado em todas as saídas. O painel não deve liberar execução.

### 03 · P1 · Primeiro cadastro inválido pode impedir o acesso à listagem

**Reproduzido.** Em pasta nova, enviei um manifesto JSON vazio e uma ROE de teste. A conexão criou o arquivo. A transação criou o esquema e depois falhou na validação. Ao fechar a conexão, a tabela foi revertida. A próxima listagem falhou com `no such table: journal`. Novo registro válido pela camada administrativa recuperou a base de teste. Em nova sessão web, o painel só aparece depois de listar com sucesso, dificultando a recuperação.

**Evidência** — scripts/painel_web.py:70–76, scripts/governanca.py:95–105 e 124–128, scripts/campanhas.py:9–16, scripts/painel_web/painel.js:53–61.

**Aceite** — separar inicialização transacional do esquema e cadastro. Testar primeira entrada inválida, recarga, novo login e cadastro válido. Preservar arquivos existentes para diagnóstico. Nunca apagar a base como recuperação automática.

### 04 · P1 · Base ausente é apresentada como painel vazio

**Reproduzido.** Uma consulta com caminho inexistente retornou sucesso e lista vazia. Se a configuração mudar ou o volume deixar de estar disponível, o operador pode concluir que não há campanhas e iniciar um histórico paralelo. Um arquivo existente sem tabela produz outro comportamento, descrito no item 03.

**Evidência** — scripts/campanhas.py:9–16 e scripts/painel_web.py:70–88,193–204. O serviço não distingue primeira instalação de perda de um banco anterior.

**Aceite** — inicialização explícita com identificador persistente da base. Validar caminho, esquema e integridade na prontidão. Se faltar uma base já provisionada, bloquear gravações e exportações e orientar a restauração. Demonstrar recuperação em cópia consistente com contagem e último hash externo conhecidos.

### 05 · P1 · Histórico revogado gera minuta sem indicação da revogação

**Reproduzido.** Após registrar, revisar e revogar uma versão, gerei o Word dessa versão. O conteúdo não indicava a revogação. O PDF individual contém a decisão no histórico, mas não destaca a situação atual. Os metadados sujeitos a mudança não são revalidados entre a prévia e a emissão. A data do Word é a data de geração em UTC.

**Evidência** — scripts/painel_web.py:89–110 usa o primeiro evento para o PT. scripts/documentos.py:113–161 e 191–207. O retorno de pendências é descartado pelo painel.

**Aceite** — permitir consulta histórica sem confundir cópias com documento vigente. Exibir situação, data de referência e pendências antes de salvar. Registrar o estado em campo permitido do modelo ou em folha de controle vinculada. Exigir reconfirmação se a versão for alterada durante a revisão.

### 06 · P1 · Direitos administrativos amplos e autoria incompleta

**Reproduzido em parte.** Uma terceira identidade obteve os dois formatos na camada administrativa. A leitura do código confirma que todas as contas usam o mesmo conjunto de operações. A separação entre preparador e revisor é pontual. O campo Elaborado por é livre. A CLI recebe a identidade declarada por argumento. Uma sessão web não equivale à identidade do autor do documento.

**Evidência** — scripts/painel_web.py:57–110 e 157–183, scripts/governanca.py:118–150, scripts/documentos.py:128–133. O manual explicita a visibilidade global.

**Aceite** — perfis locais de consulta, preparação, revisão e custódia, sem depender de diretório corporativo. Verificar permissão por campanha no servidor. Registrar separadamente autor declarado e emissor autenticado. Validar com duas equipes e uma conta somente leitura, inclusive em exportações.

### 07 · P1 · Três operações no histórico não equivalem a uma trilha completa

**Reproduzido.** Depois de registro, revisão, revogação e exportações, o histórico administrativo permaneceu com três eventos. Não há recibo de emissão com operador, hora, fontes e hash do arquivo gerado. O leitor de ações observa outra base e não preenche essa lacuna.

**Evidência** — scripts/governanca.py:95–154, scripts/painel_web.py:75–110 e 181–190. Na parte Go, server/manager.go:457–465 admite ausência de observador e agent/runinfo.go:65–79 apenas registra falha de persistência. O bloqueio atual do executável continua importante.

**Aceite** — separar eventos administrativos dos agentes e correlacioná-los por identificadores estáveis. Registrar acesso, decisão, recusa e emissão sem incluir segredos ou documentos integrais nos logs. Testar falha de gravação e reconciliação. Não considerar SQLite local prova de retenção imutável.

### 08 · P1 · Auditor verifica cadeia, mas não comprova completude ou atualidade

**Inspeção e testes unitários.** O leitor confere a cadeia inicial e o último evento lido com as novas entradas. Após a leitura inicial, não volta a verificar todo o prefixo a cada ciclo. O horário impresso pelo leitor pode avançar enquanto a réplica permanece congelada. A ausência de um checkpoint externo limita a detecção de truncamentos. A API de status Go está fora do painel administrativo.

**Evidência** — scripts/auditor.py:14,24–61 e audittrail/ledger.go:48. O arquivo contém tool_use_id, omitido no resumo. Ações simultâneas da mesma ferramenta ficam difíceis de emparelhar. O marcador impresso pelo leitor não atesta a origem de cada evento. O instalador em deploy/README.md não instala o leitor independente.

**Aceite** — mostrar última leitura, último evento persistido, último sinal do produtor, atraso de réplica e último checkpoint validado. Distinguir ociosidade de perda de observação. Exibir identificador de correlação e ações sem resultado. Ensaiar uma réplica parada, registros simultâneos e divergência de checkpoint com dados sintéticos.

### 09 · P1 · Instalação do painel ainda não é reproduzível a partir do commit

**Verificado no Git.** Os arquivos do painel, serviço e testes Python estavam fora do índice na revisão. Uma cópia baseada apenas no commit perde esses componentes. Os dois modelos DOCX são intencionalmente externos ao Git e sua ausência só impede parte das operações. Gunicorn tem apenas limite inferior de versão. A CI existente valida Go e o frontend Next.js, diferente do JavaScript servido pelo painel.

**Evidência** — git ls-files, deploy/painel-requirements.txt, deploy/README.md, scripts/documentos.py:16–29 e .github/workflows/ci.yml:45–89.

**Aceite** — listar arquivos e dependências com versões e hashes no pacote administrativo aprovado, manter os DOCX sob distribuição interna separada, testar instalação limpa e atualização com restauração. Incluir a suíte do painel na CI com documentos sintéticos compatíveis. Verificar a indisponibilidade do PT sem tornar o restante do painel inutilizável.

### 10 · P1 · Caminhos de inicialização contraditórios

**Inspeção.** cmd/hefesto/main.go:40–43 encerra deliberadamente com código 1. start.sh:58–68 repete a chamada quando o processo sai com erro. O Dockerfile usa esse lançador. O README contém aviso inicial, mas ainda orienta a abrir a porta 8787 em seções históricas. O serviço administrativo usa outro processo e porta padrão 8443. O problema não foi observado no serviço Python.

**Aceite** — separar as instruções históricas da documentação vigente e tratar o bloqueio como condição terminal sem repetição. Manter o bloqueio. O pacote administrativo deve exibir apenas um caminho de inicialização e um estado de saúde que reflita a disponibilidade do banco, dos modelos e do TLS.

### 11 · P1 · Falhas diferentes levam à mesma orientação e o formulário pode ser perdido

**Reproduzido no Edge.** O próprio preparador viu a opção Revisar. A tentativa foi corretamente recusada, mas a mensagem sugeriu conferir campos, versão, hash e arquivos. Nenhum desses era o problema. A camada HTTP converte até falhas internas em 400. A sessão expira em 30 minutos e um 401 fecha o diálogo e remove os campos. Essa perda de formulário foi identificada no código, sem espera real de 30 minutos.

**Evidência** — scripts/painel_web.py:119–134,161–190 e scripts/painel_web/painel.js:15–28,87–123,131–151. Outro botão de ação recria o formulário sem avisar. O JSON bruto de detalhes desaparece ao selecionar uma ação.

**Aceite** — devolver códigos de erro estáveis e mensagens específicas sem expor detalhes internos. Para autorrevisão, indicar “Solicite a revisão a outra pessoa”. Para indisponibilidade, exibir incidente e nova tentativa. Avisar antes da expiração, confirmar descarte de edição e preservar dados não sensíveis durante recuperação, sem persistir evidências no navegador.

### 12 · P2 · Navegação e acessibilidade em telas menores

**Medição no navegador.** A 390 × 844 px, a tabela tinha 844 px de largura para 349 px visíveis. O botão Gerenciar começava em x=750. Há rolagem horizontal, mas o comando principal fica fora da primeira vista. Em 1280 × 800 px, o texto de ajuda da busca foi cortado. Não houve teste com tecnologia assistiva.

**Evidência** — capturas nesta pasta, scripts/painel_web/index.html e painel.css. O diálogo carece de nome acessível explícito associado ao título. A busca depende de placeholder visível. O nome de cada botão Gerenciar não identifica a campanha.

**Aceite** — testar a 360, 390, 768 e 1280 px e com zoom de 200%. Manter identificação e ação juntas em cartões ou coluna fixa, usar rótulo persistente, foco previsível e nome do diálogo. Permitir conferência de várias referências em área navegável no lugar de uma confirmação extensa.

### 13 · P2 · Ciclo administrativo depende de arquivos e controles paralelos

**Inspeção e uso.** O botão de registro exige manifesto JSON pronto. Não há editor de manifesto, tela de diferenças ou estado de encerramento normal. A busca afeta a tabela, mas os cartões e a exportação geral continuam globais. Arquivos exportados recebem nomes fixos. Um auditor pode enviar um relatório mais amplo do que pretendia ou confundir versões baixadas.

**Evidência** — scripts/painel_web/painel.js:29–34,39–69,87–101 e scripts/campanhas.py:17–24. O manual informa essas limitações. A interface não as comunica no momento da decisão.

**Aceite** — oferecer preenchimento guiado com importação opcional, comparação entre versões e encerramento distinto de revogação. Exibir o número de campanhas incluídas antes de exportar, identificar o escopo global e usar nome com campanha, versão e data UTC.

### 14 · P2 · Custos crescentes e concorrência

**Medição exploratória.** Quatro listagens locais por tamanho, com um evento sintético pequeno por campanha, SQLite temporário e serialização JSON, sem rede e sem renderização do navegador. Mediana de 1,1 ms para 100 registros, 9,7 ms para 1.000 e 56,3 ms para 5.000. O último JSON tinha 693.920 bytes. Não é uma previsão de capacidade da cloud. A relação observada é compatível com leitura integral do histórico.

**Inspeção** — scripts/campanhas.py:9–16 e scripts/governanca.py:86–105 percorrem todo o histórico inclusive para detalhes e escrita. A pesquisa recompõe a tabela a cada tecla. O cálculo de senha ocorre dentro do bloqueio compartilhado com a consulta de sessões. O PT envia anexos duas vezes, na conferência e na geração. O navegador só valida um limite individual genérico antes da leitura.

**Aceite** — medir tempo e memória no Linux com a distribuição real de versões e tamanhos fictícios equivalentes. Paginar as consultas, separar projeção de leitura e verificação de integridade, reduzir a seção crítica do login e conferir limites totais antes de carregar arquivos. Não eliminar a validação da cadeia como atalho de desempenho.

### 15 · P2 · Continuidade e observabilidade insuficientes para suporte

**Inspeção.** Um worker mantém sessões e tentativas em memória. Reiniciar encerra as sessões. A limitação por IP pode afetar colegas da mesma saída VPN. O serviço não oferece diagnóstico específico de prontidão. Falhas de requisição registram apenas classe da exceção. O guia prevê migração de base, mas não apresenta um ensaio periódico de restauração com objetivos de tempo e perda de dados.

**Evidência** — deploy/painel_gunicorn.py, deploy/hefesto-painel.service e scripts/painel_web.py:114–135,188–204.

**Aceite** — distinguir processo vivo de serviço pronto. Monitorar espaço, última cópia verificada, vencimento do certificado e disponibilidade dos modelos. Simular reinício, sessão expirada e recuperação em host limpo. Registrar duração e conferir número de versões, decisões, hashes e exportações. Manter segredos e conteúdo das ROEs fora dos logs técnicos.

## Plano de homologação

1. **Confiabilidade dos documentos** — corrigir 01, 02 e 05. O revisor deve conseguir demonstrar autoria, vínculo entre suporte e trabalho e estado da versão usando somente registros preservados.
2. **Continuidade da operação administrativa** — corrigir 03, 04, 09 e 10. Restaurar uma instalação em Linux sem depender da máquina de desenvolvimento e distinguir claramente indisponibilidade de ausência de dados.
3. **Controle e rastreabilidade** — tratar 06, 07 e 08. Verificar as permissões locais, os recibos de emissão e o comportamento diante de perda de observação. Uma tela administrativa funcional não substitui o controle externo exigido por agents.md.
4. **Teste de uso com pessoas** — validar 11 a 15 com preparador, revisor e custodiante. Pedir que cada um conclua o fluxo sem ajuda. Registrar tempo, intervenções, erros, recuperação de formulário, pesquisa em tela estreita e capacidade de localizar o suporte correto. Não usar apenas a taxa de testes unitários como critério de aceite.

## Repetição local

Na raiz do repositório, em ambiente com dependências locais, execute a suíte administrativa e as sondagens da revisão. A suíte usa HTTPS em loopback e OpenSSL. O script adicional usa documentos fictícios, SQLite temporário e pypdf para leitura. Ele imprime observações do comportamento atual e não altera a aplicação. O teste de navegador foi um ensaio separado.

```sh
python3 -B -m unittest discover -s scripts -p '*_test.py'
python3 -B revisao-2026-12-17/verificar.py
node --check scripts/painel_web/painel.js
GOTOOLCHAIN=local GOPROXY=off go test -count=1 ./report ./audittrail
```
