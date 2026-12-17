# Painel administrativo no Linux

O serviço atende somente a interface administrativa. Usa SQLite local, usuários próprios, HTTPS direto e uma porta independente. Não inicia o servidor Go nem expõe execução de campanhas. Acesse o painel pelo navegador.

## Preparar a máquina

Exemplo para Linux com systemd, Python 3.11+ e uma interface privada acessível pela rede de administração. Execute como administrador na raiz do checkout. Use um diretório novo em /opt/hefesto. Não copie chaves, bases de teste nem o ambiente inteiro para esse diretório.

Na preparação da release, em Linux com a mesma arquitetura, versão de Python e pip da instalação (pip 22.2 ou posterior), disponibilize as wheels aprovadas em /mnt/wheels e execute uma única vez `python3 deploy/lock_painel.py /mnt/wheels > painel.lock`. Confira o sucesso e revise o arquivo antes de aprovar. Arquive a revisão do código, imagem Linux, versões de Python e pip, wheels e lock em mídia controlada. Forneça o lock aprovado em /mnt/painel.lock. Nunca o regenere no servidor para resolver divergências.

Disponibilize em /mnt/wheels as rodas aprovadas das dependências em painel-requirements.txt e suas dependências transitivas para a arquitetura e o Python locais. Os dois DOCX originais estão fora do Git. Transfira-os por canal interno autorizado para docs antes de instalar, sem alterar os nomes ou conteúdo.

```sh
set -eu
useradd --system --user-group --home-dir /var/lib/hefesto-painel --shell /usr/sbin/nologin hefesto-painel
install -d /opt/hefesto/scripts/painel_web /opt/hefesto/deploy /opt/hefesto/docs
install -m 0644 scripts/{painel_web,calculadora,catalogo,classificacoes,auditor,monitor,banco_painel,campanhas,documentos,governanca}.py /opt/hefesto/scripts/
install -m 0644 scripts/painel_web/* /opt/hefesto/scripts/painel_web/
install -m 0644 deploy/painel_gunicorn.py /opt/hefesto/deploy/
install -m 0640 -g hefesto-painel docs/PTx.1-*.docx 'docs/Prompt PT Intermediario VF 5.docx' /opt/hefesto/docs/
python3 -m venv /opt/hefesto/venv
/opt/hefesto/venv/bin/python -m pip --isolated install --no-index \
  --only-binary=:all: --require-hashes --find-links=/mnt/wheels \
  -r /mnt/painel.lock
/opt/hefesto/venv/bin/python -m pip check
install -d -m 0750 -g hefesto-painel /etc/hefesto
install -m 0640 -g hefesto-painel deploy/painel.env.example /etc/hefesto/painel.env
install -m 0644 deploy/hefesto-painel.service deploy/hefesto-backup.{service,timer} /etc/systemd/system/
```

O bloco usa Bash. Se o usuário de serviço já existir, confira o grupo e omita useradd. Para validar os documentos, execute em /opt/hefesto/scripts o comando `../venv/bin/python -c "import documentos; documentos.sources()"`.

## Escolher endereço e restringir o acesso

Em /etc/hefesto/painel.env, configure HEFESTO_PANEL_IP com um endereço atribuído à interface do servidor, conforme `ip -brief address`. Exemplo fictício para acesso por VPN:

```ini
HEFESTO_PANEL_IP=10.20.30.40
HEFESTO_PANEL_PORT=8443
```

O padrão 127.0.0.1 mantém o acesso local. Endereços genéricos 0.0.0.0 e :: são recusados. Não use o IP público traduzido por NAT quando ele não estiver atribuído ao servidor. O navegador precisa alcançar diretamente o IP e a porta configurados. O serviço valida Host e Origin. Não há suporte a nomes alternativos ou terminação TLS em proxy nesta configuração.

Use certificado com o IP no campo SAN e cadeia confiável nos computadores dos auditores. Instale certificado e chave nos caminhos definidos no ambiente, com proprietário root, grupo hefesto-painel e modo 0640. Restrinja a porta TCP no firewall local e no grupo de segurança da cloud aos IPs ou sub-redes autorizados da rede administrativa. Não exponha a base SQLite nem portas da plataforma operacional.

## Contas locais e inicialização

Gere cada conta uma vez em terminal interativo. As senhas são solicitadas sem eco. O arquivo contém identificador, salt e hash PBKDF2. Mantenha o cadastro fora do Git. Todos os usuários têm o mesmo perfil e acesso a todas as campanhas. Crie uma conta individual por pessoa, sem compartilhar nem reatribuir logins. A autoria da campanha vem do primeiro registro e permanece no histórico após a remoção da conta. A revisão exige uma conta diferente do autor e do responsável declarados.

```sh
set -eu
umask 077
cd /opt/hefesto/scripts
../venv/bin/python painel_web.py auditor1 >> /etc/hefesto/usuarios
../venv/bin/python painel_web.py revisor1 >> /etc/hefesto/usuarios
chown root:hefesto-painel /etc/hefesto/usuarios
chmod 0640 /etc/hefesto/usuarios
# Somente em instalação nova, com o caminho padrão
install -d -m 0700 -o hefesto-painel -g hefesto-painel /var/lib/hefesto-painel
runuser -u hefesto-painel -- ../venv/bin/python -B banco_painel.py iniciar \
  /var/lib/hefesto-painel/governanca.sqlite
systemctl daemon-reload
systemctl enable --now hefesto-backup.timer
systemctl enable --now hefesto-painel.service
systemctl status hefesto-painel.service
```

Com o exemplo acima, abra https://10.20.30.40:8443/ pela rede autorizada. Verifique o certificado e teste com uma campanha fictícia. A base padrão é /var/lib/hefesto-painel/governanca.sqlite, criada explicitamente antes de iniciar o painel. Para reaproveitar uma base administrativa, migre uma cópia SQLite consistente durante uma janela sem gravações e conceda acesso apenas à conta do serviço. O painel não importa automaticamente dados da estação de trabalho.

As sessões duram 30 minutos. Seis tentativas inválidas em um minuto bloqueiam novas tentativas daquele IP até o fim da janela. Use apenas um worker do Gunicorn, pois as sessões ficam na memória do processo. Após alterar IP, porta, TLS ou usuários, reinicie com `systemctl restart hefesto-painel`. A reinicialização encerra sessões. Remova contas antigas antes de recriá-las. Identificadores duplicados impedem a inicialização.

O corpo de cada solicitação aceita até 32 MiB incluindo codificação Base64. Cada ROE aceita até 16 MiB e cada relatório Markdown até 4 milhões de bytes. Selecione somente arquivos do teste correspondente. Confira os vínculos e o conteúdo antes da emissão. Atribua acesso apenas a auditores autorizados a consultar todas as campanhas.

## Continuidade e restauração

O serviço verifica estrutura, integridade SQLite e cadeia SHA-256 antes de servir. O painel recusa base ausente. Em atualização, preserve usuários, ambiente e dados. Pare o serviço, faça uma cópia validada com o utilitário novo, instale os módulos juntos, verifique a base existente e só então reinicie. Nunca use iniciar para corrigir falha. Mantenha a versão anterior e seu ambiente virtual para reversão.

O timer executa às 02h UTC e recupera disparos perdidos. Teste a primeira cópia e acompanhe os resultados como administrador.

```sh
systemctl start hefesto-backup.service
systemctl list-timers hefesto-backup.timer
journalctl -u hefesto-backup.service -n 20
journalctl -u hefesto-painel.service -n 40
```

Cada execução gera arquivo novo em /var/lib/hefesto-backups. Guarde hash, contagem e checkpoint em registro independente. Transfira cópias cifradas para custódia fora do servidor e monitore espaço, falhas e idade da última cópia. A retenção e os alertas externos cabem à infraestrutura. Não há expurgo automático. Um backup diário pode perder até um dia de registros entre cópias bem-sucedidas. Preserve separadamente usuários, certificados, configuração, ROEs, evidências, modelos e trilha do Auditor. O SQLite não contém esses arquivos.

### Recuperação em janela de manutenção

Use Bash como administrador, com o caminho padrão da base. Bloqueie o acesso dos usuários e suspenda outras gravações. Selecione uma cópia íntegra e obtenha o SHA-256 do registro independente. Para uma cópia externa, deixe o arquivo legível pela conta de serviço. Preserve a base anterior e arquivos auxiliares.

```sh
set -eu
systemctl stop hefesto-backup.timer hefesto-backup.service hefesto-painel.service
cd /opt/hefesto/scripts
read -r -p 'Arquivo da cópia: ' copia
read -r -p 'SHA-256 registrado: ' hash
nova=/var/lib/hefesto-painel/recuperada-$(date -u +%Y%m%dT%H%M%SZ).sqlite
runuser -u hefesto-painel -- ../venv/bin/python -B banco_painel.py restaurar "$copia" "$nova" --sha256 "$hash"
echo "HEFESTO_PANEL_DB=$nova"
```

Compare contagem e checkpoint com o registro da cópia, identifique eventos posteriores e reconcilie com o custodiante. Somente após aprovação, substitua a linha HEFESTO_PANEL_DB em /etc/hefesto/painel.env pelo valor exibido. Execute os passos seguintes.

```sh
systemctl reset-failed hefesto-painel.service hefesto-backup.service
systemctl start hefesto-painel.service
systemctl status hefesto-painel.service
systemctl start hefesto-backup.service
systemctl start hefesto-backup.timer
```

Confira login, versões, decisões e exportação antes de liberar gravações. Em falha, mantenha o acesso suspenso, pare as unidades, volte o caminho anterior apenas se a base original estiver validada ou tente outra cópia. Repita o ensaio em ambiente isolado após cada atualização. O reinício encerra sessões. Após cinco partidas em cinco minutos o systemd limita novas tentativas até a janela expirar ou o administrador executar reset-failed.

## Desempenho e diagnóstico

O painel pagina no servidor com 25 versões por padrão e máximo de 100. O filtro considera todo o histórico. Cartões contam a versão atual de cada campanha. O PDF verifica o resumo dos resultados antes de exportar todas as páginas filtradas. O servidor ainda percorre a cadeia completa a cada consulta para verificar integridade. A listagem descarta os campos volumosos do manifesto durante a leitura. O custo dessa verificação cresce com a quantidade de eventos.

Para investigar uma resposta, localize X-Request-ID na aba Rede do navegador e procure o mesmo identificador em `journalctl -u hefesto-painel.service`. Os registros técnicos contêm rota conhecida, código HTTP, duração em milissegundos e tamanho da resposta em bytes. Server-Timing mostra o tempo da aplicação antes do envio. Esses registros não substituem a trilha de auditoria.

## Monitor do Auditor

Instale também auditor.py e monitor.py conforme a lista de módulos acima. Configure a réplica e valide as permissões conforme o [guia do Auditor](../docs/auditor.md). A configuração é opcional para o cadastro administrativo. Sem réplica o monitor informa indisponibilidade.

## Classificação dos achados

Atualize o lock offline e as wheels incluindo openpyxl 3.1.5 e dependências antes de atualizar o painel. Instale classificacoes.py junto aos demais módulos. O [procedimento de conferência](../docs/governanca.md#conferência-das-classificações) descreve o JSON independente e as variáveis de ambiente. Sem registro, todos os achados permanecem pendentes.

## Catálogos offline CVE e CWE

Em uma estação autorizada, o custodiante obtém o ZIP completo do repositório [CVE List V5](https://github.com/CVEProject/cvelistV5) fixado em um commit e o ZIP de conteúdo XML integral da [MITRE CWE](https://cwe.mitre.org/data/downloads.html). Use arquivos distintos, sem descompactar. Não use um pacote incremental, ZIP aninhado ou uma vista parcial. Registre origem, data, commit completo e hashes em canal independente. O importador verifica os hashes fornecidos, mas não autentica o publicador nem prova que a cópia está completa.

Transfira os arquivos por meio aprovado. No servidor Linux, com o ambiente Python do painel e conta de administração, informe o commit de 40 caracteres e os dois SHA-256 aprovados em hexadecimal minúsculo. Use um nome novo a cada publicação. Reserve espaço para os dois ZIPs, a base gerada e a cópia anterior.

```sh
set -eu
cd /opt/hefesto/scripts
read -r -p 'Commit CVE: ' commit
read -r -p 'SHA-256 ZIP CVE: ' hash_cve
read -r -p 'SHA-256 ZIP CWE: ' hash_cwe
dest=/etc/hefesto/catalogo-001.sqlite
../venv/bin/python -B catalogo.py /mnt/cve.zip /mnt/cwe.zip "$dest" \
  --version "$commit" --cve-hash "$hash_cve" --cwe-hash "$hash_cwe"
chown root:hefesto-painel "$dest"
chmod 0440 "$dest"
sha256sum "$dest"
```

Confira a saída e registre o hash do SQLite. Em /etc/hefesto/painel.env configure HEFESTO_CATALOGO com o caminho absoluto e HEFESTO_CATALOGO_SHA256 com esse hash. Reinicie o painel. Confira amostras de ambos os catálogos na interface e verifique as versões. A primeira consulta verifica o arquivo inteiro. Não altere a base em uso. Para reverter, recupere o par caminho e hash anterior e reinicie o serviço. Sem configuração, os achados ficam pendentes. Com configuração inválida, a consulta e a emissão com suportes são recusadas.

O painel consulta somente a cópia em disco. A atualização é manual. A troca de hash exige nova conferência dos vínculos. Consulte o [procedimento de governança](../docs/governanca.md#conferência-das-classificações).
