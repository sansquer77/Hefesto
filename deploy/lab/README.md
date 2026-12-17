# Painel descartável no App Platform

Este laboratório verifica a montagem do painel, os acessos locais, a base SQLite temporária, a navegação e os PDFs com dados fictícios. Não inclui agentes, servidor operacional, ROEs reais, credenciais de produção nem os dois DOCX internos. O Word fica indisponível. Não valida systemd, TLS direto do Linux, backup ou recuperação. A construção baixa a imagem Python e as dependências pelo serviço de build, sem reproduzir o conjunto offline homologado.

## Preparação

1. Na raiz do Hefesto, rode `python3 deploy/lab/package.py /tmp/hefesto-lab` com destino novo, ou descompacte o ZIP fornecido. Use somente a pasta gerada em um repositório privado separado. Confira os 11 arquivos, com Dockerfile na raiz. Não conecte o repositório completo.
2. Em ambiente local com as dependências do painel, execute `python3 scripts/painel_web.py auditor1` e repita com auditor2 e auditor3. Use senhas exclusivas de teste. Guarde os três resultados usuário:salt:hash separados por ponto e vírgula, sem espaços ou quebras de linha, somente na variável secreta indicada abaixo.
3. No App Platform, crie um Web Service a partir desse repositório privado. Selecione Dockerfile na raiz, porta HTTP 8080, rota /, uma instância, sem autoescala e sem deploy automático. Mantenha o comando da imagem. Não adicione banco gerenciado. Confira o custo antes de criar o recurso.

## Variáveis de execução

| Nome | Valor |
| --- | --- |
| LAB_DOMAIN | `${APP_DOMAIN}` como variável vinculada, domínio padrão terminado em .ondigitalocean.app |
| LAB_IPS | IPs públicos individuais de saída da equipe, separados por vírgulas. Exemplo fictício 192.0.2.1,192.0.2.2 |
| LAB_USERS | Valor cifrado do tipo Secret com os três registros locais |

Use escopo de execução para as três variáveis. Configure a verificação HTTP em GET /healthz. A resposta 200 indica que o processo consegue consultar a tabela. Uma falha de leitura retorna 503. Esse caminho não expõe dados e não testa o login. O serviço espera tráfego exclusivamente pelo ingresso gerenciado, com domínio preservado, DO-Connecting-IP e X-Forwarded-Proto igual a https. Verifique essas condições no ambiente real se receber 403. Não exponha a porta do contêiner diretamente. Restrinja também o ingresso aos IPs da equipe quando disponível.

## Roteiro de aceitação

- Confira build, inicialização, verificação de saúde e o aviso de homologação no domínio HTTPS padrão. Verifique recusa de um IP fora da lista e de usuário inválido.
- Entre como auditor1, cadastre uma campanha usando os arquivos fictícios de docs/exemplo-manual da sua cópia local. Confira a autoria com auditor2, revise e exporte PDF. Não use dados reais.
- Selecione 10 por página e registre mais de dez trabalhos fictícios distintos. Teste as páginas e o PDF filtrado. Consulte o ID da requisição nos logs de execução.
- Substitua o contêiner por novo deploy. Confirme que o painel inicia vazio. Reiniciar somente o worker pode preservar o arquivo temporário. As sessões ficam em memória.
- Elimine o aplicativo ao terminar para interromper cobrança e remova os segredos de teste.

[Armazenamento e limites](https://docs.digitalocean.com/products/app-platform/details/limits/) · [Variáveis](https://docs.digitalocean.com/products/app-platform/how-to/use-environment-variables/) · [IP do cliente](https://docs.digitalocean.com/support/where-can-i-find-the-client-ip-address-of-a-request-connecting-to-my-app/) · [Verificação de saúde](https://docs.digitalocean.com/products/app-platform/how-to/manage-health-checks/)
