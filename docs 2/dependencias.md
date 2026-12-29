# Hefesto — dependências e saídas de terceiros

17/12/2026 · GASIC|Hefesto · Uso interno. Análise estática do estado recebido, sem captura, execução da plataforma ou envio do inventário. Classe 4 identifica bibliotecas. Classe 3 adicional indica destino público pré-definido sem autorização comprovada. Presença no código não comprova transmissão.

| Classe e prioridade | Destino e dados | Evidência | Recomendação |
|---|---|---|---|
| 4 + 3 crítica | UDP/53 para 1.1.1.1, 1.0.0.1, 8.8.8.8, 8.8.4.4, 9.9.9.9, 149.112.112.112, 208.67.222.222 e 208.67.220.220. Nomes internos podem ser expostos. | `enrich/enrich.go:72` usava `BaseResolvers: dnsx.DefaultResolvers`. dnsx v1.2.3, `libs/dnsx/dnsx.go:85–94`. | Bloquear DNS público e suspender enriquecimento até homologar resolvedor interno. |
| 4 + 3 crítica se habilitada | Buscas HTTPS para html.duckduckgo.com, api.search.brave.com ou api.tavily.com. DeepSeek pode delegar buscas via endpoint do perfil. | `agent/mainagent.go:145–154` envia `EnableWebSearch` e `WebSearchProxy`. Norma v0.4.8, `tool/websearch.go:207,317,376,504`. Proxy independente do gravador de tráfego. | Bloquear buscas e revisar opções persistidas por agente. |
| 4 alta | Prompts e evidências para o provedor configurado. A biblioteca prevê api.anthropic.com e api.openai.com como padrões. | Norma, `llm/provider.go:204,215,223`, chamadas `envOr`. Alcance dos padrões pela aplicação pendente de teste. | Exigir provedor e proxy homologados, sem fallback público. |
| 4 média | Telemetria da CLI Next.js. Endpoint exato pendente de captura. | `web/package.json` invoca `next dev` e `next build`. | Impor [NEXT_TELEMETRY_DISABLED=1](https://nextjs.org/telemetry) também em CI. |
| 4 alta | registry.npmjs.org e, conforme ambiente Go, proxy de módulos, base de checksums e repositórios. | Dockerfile usa `npm ci --ignore-scripts` e `go mod download`. CI e release usam `npm ci`. O pacote raiz declara `prepare: husky`. | Usar espelhos internos, restringir scripts e auditoria remota automática do npm. Isolar build da campanha. |

## Integridade e licenças

Go tem 13 requisitos diretos e 40 indiretos. O replace de Norma v0.4.3 seleciona **github.com/BaaRai/Norma v0.4.8**. Para 51 árvores do cache, o SHA-256 da lista ordenada de hashes e caminhos no formato h1 coincidiu com go.sum. Faltaram golang.org/x/mod v0.41.0 e golang.org/x/tools v0.51.0. A verificação global go mod verify offline parou no primeiro ausente. Correspondência local não autentica a procedência do manifesto.

As 51 árvores têm arquivo LICENSE. Exemplos incluem Apache 2.0 em Norma, MIT em dnsx e go-mitmproxy, BSD em miekg/dns e texto misto MIT/Apache em yaml.v3. Revisão de avisos incorporados e dos dois módulos ausentes pendente.

O lockfile npm contém 772 entradas, excluída a raiz e incluídas variantes de plataforma. Todas declaram integridade e licença. Nenhuma marcada como deprecated. Versões resolvidas incluem Next 16.4.6 e React 19.2.7. Tarballs não verificados. Há 638 entradas MIT, 52 ISC, 22 Apache-2.0, 14 com LGPL em variantes de Sharp, 12 MPL-2.0 em Lightning CSS e uma CC-BY-4.0 em caniuse-lite, entre outras. Cruzar com artefatos distribuídos e preservar avisos AGPL e de terceiros.

## Lacunas antes de aprovar

CVEs e defasagem permanecem **inconclusivas**. Não havia govulncheck, osv-scanner ou Trivy no PATH. Ausência de depreciação não indica versão atual ou segura. Importar bases datadas e catálogo de versões em ambiente interno, verificar lockfile, grafo Go efetivo, toolchain, imagem e binários auxiliares. Registrar identificador, alcance, versão corrigida e decisão por item. A revisão não cobriu todo o código transitivo. Comparar os destinos com captura externa ao processo em laboratório isolado, incluindo falha, inicialização, build e encerramento.
