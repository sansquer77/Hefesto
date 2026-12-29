# Administração local de campanhas

**GASIC|Hefesto · Execução bloqueada.** Esta ferramenta Python 3.10+ funciona separadamente do servidor e sem rede. Use apenas dados sintéticos durante a manutenção. O cadastro documenta decisões humanas. Não valida assinaturas, não interpreta o escopo em linguagem natural e não autoriza execução.

## Preparar e registrar

Use o [modelo de ROE](templates/ROE-Modelo.md) e o [manifesto de exemplo](templates/campanha.exemplo.json). O manifesto aceita os campos do exemplo e a lista opcional `evidencias`. Use UTC com Z, IPs individuais na infraestrutura e nomes ou IPs exatos nos ativos e exclusões. A validação identifica duplicidades literais normalizadas, sem resolver aliases. Em ia, informe os dados da homologação do intermediário e do provedor final ou use null. Não forneça credenciais. Nenhum provedor é consultado.

Exemplo local com dados fictícios, a partir da raiz do projeto.

```sh
umask 077
pasta=$(mktemp -d)
banco="$pasta/governanca.sqlite"
python3 scripts/governanca.py "$banco" registrar docs/exemplo-manual/manifesto.json docs/exemplo-manual/roe.md --autor preparador
python3 scripts/governanca.py "$banco" relatorio
```

A ferramenta armazena o manifesto em claro e o SHA-256 dos bytes da ROE (até 16 MiB). Preserve o documento separadamente. Use um diretório privado em volume protegido, fora do Git. O modelo usado acima é apenas uma amostra. A versão inicial é 1. Para retificar, incremente a versão e registre novo documento. Cada versão exige revisão própria e substitui a anterior.

## Vínculos antes da assinatura

1. No planejamento é possível omitir `evidencias`. Para documentar os resultados, declare no manifesto da versão de encerramento todos os relatórios conferidos. Use [o exemplo completo](exemplo-manual/manifesto.json). Cada item contém `tarefa` e `sha256` com 64 dígitos hexadecimais minúsculos dos bytes originais. No Linux use `sha256sum relatorio.md`. A mesma evidência não pode pertencer a duas campanhas na base.
2. Os campos de origem são linhas próprias no Markdown, como `Campanha: TREINO-001`, `Versão: 1` e `Tarefa: T-001`. Os relatórios antigos e os gerados sem esses campos pelo núcleo Go precisam de referência de conciliação humana, por exemplo `"conciliacao":"CONC-1"` no item. Documente a correspondência fora do sistema antes de referenciá-la. Não edite as evidências. Um campo explícito divergente continua impeditivo.
3. Execute `python3 scripts/governanca.py espelho manifesto.json`. Insira a saída completa na ROE em uma linha Markdown ou um único parágrafo DOCX antes da assinatura. O painel compara todos os valores estruturados, sem interpretar a narrativa. Preserve os originais assinados. Se o trabalho já existir, registre nova versão sequencial.
4. Em **Gerenciar > Revisar**, a segunda pessoa informa a ROE, decisão, protocolo SOC e referência independente. Use **Comparar ROE e manifesto**. Confronte o documento integral, a versão anterior, os hashes e as autorizações no registro independente. Só então marque o atestado e clique em **Registrar conferência humana**. Na CLI o argumento `--atestado` declara a mesma conferência e `--hash` identifica a ROE completa.
5. **Conferida** representa a declaração humana vinculada aos hashes. Não há consulta automática ao registro ou validação criptográfica de assinatura. **Legada** indica revisão antiga ou cadastro sem os novos controles. Nenhuma situação libera execução.
6. Ao anexar suportes ao PDF ou Word, inclua o conjunto completo da última versão conferida e não vencida nem revogada. A prévia também valida os vínculos. Sem anexos há apenas exportação administrativa ou minuta limitada. A conciliação legada é indicada no documento.

## Registrar decisões e conferir integridade

Substitua HASH_ROE pelo hash do documento conferido de forma independente e HASH_EVENTO pelo checkpoint administrativo conservado separadamente.

```sh
python3 scripts/governanca.py "$banco" revisar TREINO-001 1 --autor revisor --referencia DEC-001 --soc SOC-001 --hash HASH_ROE --registro EXT-001 --atestado
python3 scripts/governanca.py "$banco" revogar TREINO-001 1 --autor gestor --referencia DEC-002
python3 scripts/governanca.py "$banco" relatorio --checkpoint HASH_EVENTO > "$pasta/revisao.md"
```

A revisão recusa versão vencida, superada, já revisada ou revogada e exige identificador diferente do preparador e do responsável. A revogação encerra a versão. Os identificadores são autodeclarados. No painel a identidade vem da conta local. Restrinja o acesso direto ao banco e à CLI a custodiantes autorizados. O relatório mostra a sequência das decisões, omite os endereços e inclui referências internas. Restrinja a circulação à Auditoria e ao SOC. Descarte saída parcial em caso de erro.

O histórico encadeia inclusões com SHA-256 e bloqueia UPDATE e DELETE por gatilhos. Um proprietário do arquivo pode substituir a base. Um checkpoint externo permite detectar a ausência daquele evento. O relatório usa SQLite somente leitura. Este cadastro registra alterações concluídas, sem WORM ou cobertura de recusas e leituras. A [trilha dos agentes](auditor.md) é independente. Permanecem obrigatórios os controles de [agents.md](../agents.md).

## Testes isolados

Execute `python3 -B scripts/governanca_test.py` e `python3 -B scripts/auditor_test.py`. Ambos criam bancos temporários com dados fictícios.

## Acesso remoto no Linux

Consulte o [guia do painel HTTPS](../deploy/README.md) para configurar IP, porta, TLS, usuários locais e serviço systemd. A versão web compartilha as regras do cadastro e o formato da base SQLite.

## Gestão pelo navegador

A base é definida por `HEFESTO_PANEL_DB` no servidor. Em **Registrar campanha ou versão**, informe os dados em três etapas ou importe um JSON. Em **Escopo e suportes**, o navegador pode calcular o SHA-256 do Markdown. Em **Conferência e ROE**, copie a linha para a ROE antes de assinar. Baixe o manifesto para retomar em outra ocasião. Confira os dados e anexe a ROE definitiva.

Use **Gerenciar > Nova versão** para reaproveitar os campos sem copiar evidências ou decisões. Em caso de expiração, entre novamente com a mesma conta na aba aberta. Os campos ficam apenas na memória da página. Recarregar ou fechar a aba descarta o preenchimento.

Os cartões mostram totais globais da última versão. Filtre a tabela por situação, texto, responsável e interseção da janela com o período UTC. Atualize após alterações externas. **Exportar painel PDF** inclui somente as versões exibidas. **Relatório PDF** usa a versão selecionada.

### Papel de trabalho

1. Mantenha os dois DOCX originais em docs. Eles são locais e ficam fora do Git. O painel verifica as versões por SHA-256. Mudanças de conteúdo ou novo salvamento exigem revisão do mapeamento e dos hashes em scripts/documentos.py.
2. No [modelo de ROE](templates/ROE-Modelo.md), preencha a linha “Conclusão do teste — texto”. Também são aceitos texto UTF-8 e DOCX com esse campo em um só parágrafo. Preserve a autorização inicial e cadastre a versão formal de encerramento com sua conclusão. O painel exige o mesmo arquivo registrado, byte por byte.
3. Selecione a versão e **Gerenciar > Papel de trabalho**. Informe a ROE e os relatórios Markdown de tarefas ou achados do Hefesto, com o marcador de origem. Confirme o vínculo com o teste. O sistema extrai contagens, títulos e resumos reconhecidos. Cada referência indica arquivo, linha e SHA-256. Inspecione os textos antes de exportar. O marcador não prova autenticidade.
4. Preencha identificação, período efetivamente analisado e os quatro campos de amostragem. O modelo original contém um espaço reservado. Informe a estratégia aprovada no formulário. A geração usa o mesmo texto do formulário e compara a tabela da estratégia antes e depois do preenchimento.
5. Clique em **Conferir e gerar minuta**. Confira a conclusão e as referências antes de confirmar o download. Ausências são indicadas na minuta. A exportação preserva o Word editável. O gerador aplica regras fixas da versão conferida do prompt. Não há avaliação semântica automática de conflitos, suficiência das evidências ou conformidade QAR+. O auditor deve revisar esses itens, o vínculo das fontes e a paginação antes da emissão.

As exportações ficam no destino escolhido e não são anexadas ao banco. Use pastas restritas. O painel administrativo não altera o estado da execução operacional.

## Conferência das classificações

Em uma versão vigente conferida, selecione **Gerenciar → Exportar achados → JSON** e anexe os suportes vinculados. O arquivo é uma lista de achados reconhecidos, sem linhas de contagem. Compare a quantidade com a fonte. O trecho de evidência pode conter afirmações incorretas. O sistema não assume que identificadores escritos no texto sejam válidos. A conferência da ROE não aprova classificações.

1. O custodiante usa a lista como base para um registro separado. Preserve campanha, versao, sha256 do suporte e linha do título do achado. Use números inteiros para versão e linha. Remova trecho_nao_validado e situacao da cópia de trabalho. Esses campos não autorizam classificações.
2. Um revisor diferente do autor da versão e do responsável na ROE compara cada referência com a fonte oficial e a evidência, confirma aplicabilidade e verifica pontuação e vetor. Registre a decisão no processo independente da Auditoria. Não aprove hipóteses, valores aproximados ou resultados de IA sem verificação.
3. Preencha os campos abaixo na cópia de trabalho. Apenas após a revisão, acrescente o booleano `"conferido": true`. Preserve os registros anteriores relevantes na lista. Não altere o Markdown original.

| Campos | Conteúdo |
| --- | --- |
| cwe e cve | Identificadores separados por espaço. Para cada categoria ausente, preencha justificativa_cwe ou justificativa_cve e deixe vazio o identificador correspondente. |
| cvss e vetor | Pontuação como texto decimal com ponto e vetor completo CVSS 3.0, 3.1 ou 4.0. A versão é extraída do vetor. Sem esses dados o achado permanece pendente. |
| owasp | Classificação e edição quando aplicável. Inclua fonte de https://owasp.org/ em referencias. |
| ativo e recomendacao | Ativo afetado e orientação de correção. |
| referencias | URLs HTTPS separadas por espaços. Para cada CWE use https://cwe.mitre.org/data/definitions/NUMERO.html e para cada CVE use https://www.cve.org/CVERecord?id=IDENTIFICADOR com o código completo. |
| revisor e protocolo | Login individual e identificador da decisão independente. |

4. Publique o JSON UTF-8 de até 4 MB, sem duplicatas, em /etc/hefesto/classificacoes.json. Permita leitura ao painel e reserve escrita ao custodiante. Preserve o registro aprovado e o hash em local independente. Configure HEFESTO_CLASSIFICACOES com o caminho e HEFESTO_CLASSIFICACOES_SHA256 com o valor hexadecimal de sha256sum no ambiente protegido do serviço. Reinicie o painel e confira novamente a exportação.
5. Sem configuração ou com ficha incompleta, a classificação fica **Pendente de conferência**. Se o arquivo configurado divergir do hash, o painel recusa a emissão com suportes. A interface não recebe aprovações do navegador. A validação é documental, sem consulta a catálogos externos, autenticação do revisor pelo arquivo ou recálculo da pontuação. A confiança depende da custódia do registro e do ambiente.

### Existência e aplicabilidade

A conferência requer também o [catálogo local](../deploy/README.md#catálogos-offline-cve-e-cwe). Em **Campanhas → Catálogos oficiais** ou em **Gerenciar**, pesquise o código nas abas CVE e CWE e abra o registro. Confira a descrição, produto, versões afetadas, configuração, escopo e evidências. A ausência na cópia instalada não prova inexistência. As abas usam a descrição original e apresentam até 20 resultados por página.

Exporte o JSON do achado para obter catalogo_sha256. No registro de decisões, preserve esse valor e acrescente fundamento com a justificativa técnica de cada vínculo ou ausência. Marque aplicabilidade_conferida como booleano true somente depois da verificação independente. O campo conferido também continua obrigatório. Uma troca do catálogo faz as decisões antigas voltarem à pendência até nova análise. Não copie o novo hash para decisões antigas sem revisão.

Menções no resumo servem apenas como sugestões de consulta. A confirmação exige os campos estruturados. Registros rejeitados ou descontinuados e códigos não localizados bloqueiam a confirmação. A validação local cobre identificadores CVE e fraquezas CWE. Pontuação CVSS e referências OWASP continuam sob revisão documental.
