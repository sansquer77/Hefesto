# Regras de engajamento (ROE) — Auditoria Interna

**GASIC|Hefesto · Rascunho sem autorização · Confidencial após preenchimento**

Preencher todos os campos ou justificar itens inaplicáveis. Manter documentos preenchidos fora do Git. Não incluir segredos.

## Identificação e mandato

- Empresa, unidade e objetivos —
- ID e título da campanha, registro corporativo da ROE, versão e histórico de mudanças —
- Auditor responsável, substituto e critérios de conclusão —
- Início e término UTC, janelas permitidas e períodos de exclusão —

Preservar disponibilidade, resiliência, integridade e confidencialidade. Somente ativos e atividades expressamente aprovados estão no escopo. Redirecionamentos e ativos descobertos não herdam autorização. Alterações exigem nova assinatura e ciência do SOC.

## Escopo, exclusões e limites

| Ativo exato | Ambiente e proprietário | Incluído ou excluído | Autorização de terceiros | Atividade permitida | Janela UTC | Limite de carga, simultaneidade e indicador de parada |
|---|---|---|---|---|---|---|
| | | | | | | |

Manter módulos de alto impacto desabilitados. Proibidos DoS, flood, força bruta sem limites, alteração ou exclusão de dados em produção, fuzzing destrutivo sem contenção e interferência nos mecanismos de proteção ou auditoria.

## Infraestrutura e dados

Inventário para o SOC, incluindo DNS, busca, IA, proxies, coletores e IPs de C2 quando aplicável. O cadastro não autoriza conexão.

| Serviço | Endereço | Proprietário | Finalidade e dados permitidos | Protocolo | Homologação e validade |
|---|---|---|---|---|---|
| | | | | | |

- IA intermediária, modelo e provedor final homologados —
- Política de roteamento, retenção, treinamento e limite financeiro —
- Classificação, minimização, revisão humana e referência ao cofre —
- Custodiante, repositório de evidências, criptografia, acesso, retenção e descarte —

## SOC e trilha de auditoria

- Protocolo, data UTC, janela e origens comunicadas —
- Coletor independente, retenção WORM, custodiantes e checkpoints assinados —
- Evidência de isolamento, marcação e negação de escrita —

Exigir GASIC|Hefesto conforme contrato SOC. Registrar antes e depois de cada ação UTC, agente, identidade executora, campanha, tarefa, ID correlacionado, ação, alvo, versão da ROE, protocolo SOC e resultado.

## Emergência

| Função | Nome e substituto | Canal de emergência |
|---|---|---|
| Auditoria | | |
| SOC | | |
| Operações | | |

Interromper por degradação, dúvida de escopo, revogação, expiração, destino inesperado, perda de visibilidade, falha de registro ou solicitação dos responsáveis. Preservar evidências, comunicar SOC e Auditoria e exigir reconciliação e nova autorização formal para retomar.

## Vínculo com o cadastro

Antes da assinatura, substitua a linha abaixo pela saída de `python3 scripts/governanca.py espelho manifesto.json`. Mantenha o JSON em um único parágrafo. Confira a correspondência com o texto da ROE e o registro independente. Para incluir novas evidências em atividade já documentada, emita uma nova versão formal, preservando as anteriores.

Manifesto Hefesto — SUBSTITUIR

## Aprovações

| Função | Identidade | Decisão | Data UTC | Referência da assinatura ou ciência |
|---|---|---|---|---|
| Auditor responsável | | | | |
| Gestor da Auditoria | | | | |
| Proprietário dos ativos | | | | |
| Segurança da Informação | | | | |
| SOC (ciência) | | | | |

Registrar o SHA-256 do documento final no registro externo após assinatura.

## Encerramento em registro separado

Registrar data UTC, motivo, incidentes, reconciliação da trilha, revogação de acessos temporários, custódia das evidências, destinatários do relatório, pendências e responsável. Preservar o original assinado.

## Conclusão do teste

Para a versão de encerramento, registrar a conclusão em uma única linha após o travessão. Preservar a ROE assinada e cadastrar nova versão formal, sem sobrescrever o original.

Conclusão do teste —
