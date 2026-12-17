# Hefesto | Identidade visual

Este documento define a identidade visual do Hefesto para a interface web, o painel administrativo e os materiais de documentação. Toda alteração visual deve seguir este arquivo. Quando uma mudança exigir uma decisão nova (cor, fonte, forma, idioma), atualize este documento na mesma alteração.

Referenciado por [agents.md](agents.md).

## 1. Marca

- **Nome:** `HEFESTO`, em caixa alta quando aparecer como marca isolada (README, logo, cabeçalhos). Em texto corrido, `Hefesto`.
- **Título da aplicação:** `HEFESTO — Autonomous Penetration Testing Console` (`web/src/config/app-config.ts`).
- **Descrição:** `Console for the LLM-driven autonomous penetration testing system`.
- **Painel administrativo:** `Hefesto · Auditoria Interna` (`scripts/painel_web/index.html`).

### Cor da marca

A cor da marca é o **laranja `#ff710c`**, o mesmo valor do primário do tema escuro. Ele é o valor canônico. O tema claro usa `#b84400`, uma variante mais escura para manter contraste sobre fundo branco. Não use outro laranja como cor de marca.

### Ativos de marca

| Arquivo | Uso |
| --- | --- |
| `web/public/hefesto.gif` | Logo do README (200 px de largura) |
| `web/public/hefesto.jpg` | Logo em JPEG para uso geral |
| `web/public/logo.svg` | Logo em SVG (envolve a imagem em JPEG, 2048×2048) |
| `web/public/logo.png` | Logo em PNG, 1920×1920 |
| `web/src/app/icon.png` | Ícone da aplicação |
| `web/src/app/favicon.ico` | Favicon da interface |
| `scripts/painel_web/hefesto.gif`, `hefesto.jpg`, `favicon.ico` | Marca do painel administrativo |

Use sempre os arquivos existentes. Não redesenhe o símbolo nem recorte a partir de outra fonte.

## 2. Cor

### Tokens definidos hoje

Use variáveis CSS (`var(--primary)`, `var(--card)` etc.), nunca valores hexadecimais fixos dentro de componentes.

| Papel | Tema escuro (padrão) | Tema claro | Origem |
| --- | --- | --- | --- |
| Fundo | `#0a0c0f` | `oklch(1 0 0)` | `web/src/app/globals.css` (`.dark`, `:root`) |
| Card / popover | `#151820` | `oklch(1 0 0)` | idem |
| Texto principal | `#f6f7fa` | `oklch(0.145 0 0)` | idem |
| Texto secundário | `#adb3c0` | `oklch(0.556 0 0)` | idem |
| Borda | `#363b47` | `oklch(0.922 0 0)` | idem |
| Secundário / muted | `#1c2029` | `oklch(0.97 0 0)` | idem |
| Destaque (accent) | `#352318` com texto `#ffab66` | `#ffeadb` com texto `#802d00` | idem |
| Primário | `#ff710c` (texto `#101114`) | `#b84400` (texto `oklch(0.985 0 0)`) | idem |
| Destrutivo | `oklch(0.704 0.191 22.216)` | `oklch(0.577 0.245 27.325)` | idem |
| Gráficos | `--chart-1` … `--chart-5` | `--chart-1` = `#b84400`; demais cinzas | idem |

### Presets de tema

Selecionáveis em Preferências (`theme_preset`). Cada preset redefine raio e primário.

| Preset | Arquivo | Raio | Primário |
| --- | --- | --- | --- |
| `default` | `globals.css` | `0.625rem` | `#ff710c` (escuro) / `#b84400` (claro) |
| `brutalist` | `web/src/styles/presets/brutalist.css` | `0px` | `oklch(0.6489 0.237 26.9728)` |
| `soft-pop` | `web/src/styles/presets/soft-pop.css` | `1rem` | `oklch(0.5106 0.2301 276.9656)` |
| `tangerine` | `web/src/styles/presets/tangerine.css` | `0.625rem` | `oklch(0.64 0.17 36.44)` |

Os presets `brutalist` e `soft-pop` usam primários que não são laranja. Eles são opções do usuário. O tema padrão e a marca seguem o laranja.

## 3. Tipografia

### Decisão: Inter

A fonte de interface recomendada para Linux é **Inter**, pelos motivos abaixo:

- **Licença:** SIL Open Font License, compatível com a distribuição do projeto.
- **Projeto para tela:** desenhada para interfaces, com boa legibilidade em tamanhos pequenos, que é o caso de tabelas e rótulos densos.
- **Números tabulares:** o recurso `tnum` mantém colunas de contagens e valores alinhadas.
- **Cobertura:** inclui os acentos e caracteres do português sem substituição.
- **Renderização em Linux:** comportamento consistente em FreeType e nas bibliotecas de renderização de navegadores em distribuições comuns, sem depender de fontes instaladas no sistema.

Geist continua disponível como alternativa, e Noto Sans seria a escolha se a prioridade fosse cobertura de scripts não latinos.

### Implementação pendente

A decisão está registrada, mas o código ainda não reflete a fonte:

1. `web/src/lib/fonts/registry.ts` começa com um aviso `TEMPORARY: offline build fallback`. Todas as fontes apontam para os arquivos Geist locais, e o `registry.ts.bak` mencionado no aviso não existe. A interface servida hoje não mostra as fontes selecionadas.
2. A fonte padrão ainda é `geist` (`PREFERENCE_DEFAULTS.font` em `web/src/lib/preferences/preferences-config.ts`).

Para concluir: incluir os arquivos Inter (OFL, variável, woff2) no repositório, registrar Inter com `next/font/local`, trocar o padrão para `inter`, usar `font-variant-numeric: tabular-nums` nas tabelas e validar o build offline. Enquanto isso não for feito, não declare Inter como a fonte da interface nos documentos de release.

## 4. Forma e layout

- **Raio base:** `0.625rem`. Os tokens `--radius-sm` a `--radius-4xl` derivam dele.
- **Padrões de preferência:** tema escuro, preset `default`, conteúdo em largura total, navbar fixa (`sticky`), sidebar flutuante (`floating`) e recolhível em ícones (`icon`).
- **Modos:** claro e escuro. O escuro é o padrão.

## 5. Componentes e ícones

- **Biblioteca de componentes:** shadcn (`web/components.json`). Os primitivos ficam em `web/src/components/ui/`. Antes de criar um componente novo, verifique se já existe um equivalente nessa pasta.
- **Ícones:** `lucide-react`. Não misture bibliotecas de ícones.
- **Composição:** cards, tabelas (`table.tsx`), abas, diálogos, painéis laterais e badges de status (`status-badge.tsx`).

## 6. Texto e idioma

- **Interface web:** inglês, em frases curtas e no padrão sentence case (`No tasks`, `Shared across tasks`, `Capture is off`).
- **Botões:** verbos diretos (`Save`, `Cancel`, `Create`, `Delete`).
- **Estados vazios:** nomeie o objeto e, quando possível, o próximo passo.
- **Painel administrativo e documentação de governança:** português (`Gestão de campanhas`, `Catálogos oficiais`).
- **Documentação técnica (README, CHANGELOG, `docs/`):** inglês e português coexistem. Ao criar um documento novo, use o idioma do público-alvo e registre a escolha no próprio arquivo.

## 7. Capturas de tela

- As capturas do README (`screenshots/*.png`) são versionadas e documentam o produto.
- As capturas de teste do painel administrativo em `screenshots/hefesto/` **não são versionadas**. Estão listadas no `.gitignore` e servem apenas para testes locais.

## 8. Regras de alteração

1. Use tokens e componentes existentes. Não introduza cor, fonte ou raio fora deste documento.
2. Não altere o primário do tema padrão, o logo ou o preset padrão sem atualizar este documento na mesma mudança.
3. Não altere a fonte padrão nem o registro de fontes fora da implementação descrita na seção 3.
4. Mantenha o contraste do texto e dos ícones sobre o fundo escolhido. Teste nos temas claro e escuro.
5. Quando a alteração mudar a aparência de uma tela documentada no README, atualize a captura correspondente em `screenshots/`.
6. Textos novos seguem a seção 6. Não traduza um texto existente sem registrar a mudança no CHANGELOG.

## 9. Checklist de revisão visual

- [ ] Cores vêm de tokens, não de hexadecimal fixo nos componentes.
- [ ] O laranja usado como marca é `#ff710c`.
- [ ] Os temas claro e escuro foram verificados.
- [ ] Os presets `brutalist`, `soft-pop` e `tangerine` continuam legíveis.
- [ ] Ícones são do `lucide-react`.
- [ ] Textos seguem o idioma e o estilo da seção 6.
- [ ] Logo e favicon são os arquivos oficiais da seção 1.
- [ ] A seção 3 reflete o estado real da fonte da interface.
