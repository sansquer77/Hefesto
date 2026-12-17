# GASIC|Hefesto — guia operacional do SOC

O SOC usa este documento para correlação operacional. O Hefesto não chama o SOC, não espera sua liberação e não depende de sua disponibilidade para executar uma tarefa autorizada: a autorização é imposta pelo ROE assinado localmente. Pesquisar a cadeia literal com correspondência exata (escapar a barra vertical em regex), correlacionar identidade autenticada, ROE e janela e tratar o marcador como telemetria; ele pode ser imitado e nunca deve suprimir alertas só por sua presença.

|Superfície|Onde procurar|Situação|
|---|---|---|
|Trilha local|event.origin nos novos eventos e conteúdo encadeado|Implementado em audittrail/ledger.go, sem retroatividade|
|Relatórios|Rodapé Markdown de tarefas e achados, saída do leitor local|Implementado. CSV e JSON sem garantia|
|HTTP|X-Audit-Origin e User-Agent contendo GASIC\|Hefesto|Exigir gateway independente que remova duplicatas e imponha valores. Pendente|
|Payloads e IPC|Campo origin em envelope autenticado|Pendente. Bloquear protocolos incompatíveis|
|Git|Trailer Audit-Origin com o valor literal em commit assinado|Exigir validação no servidor. Pendente|
|Eventos externos|origin imposto pelo coletor WORM|Pendente|

Ausência, divergência ou uso fora da janela exige interromper a campanha, preservar evidências e acionar resposta a incidentes. O leitor local não autentica a origem.
