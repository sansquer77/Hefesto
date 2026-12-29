# ROE assinada e controle de execução

O Hefesto aceita ações de campanha somente quando o controlador possui um ROE válido, assinado e vinculado à tarefa. A verificação é local: não há chamada ao SOC nem dependência de aprovação do SOC para liberar a execução. O SOC recebe os marcadores operacionais definidos no contrato, mas a decisão de autorização é feita pela assinatura, pela janela, pelos ativos, pelas técnicas e pelos limites do ROE.

## Modelo de confiança

- A autoridade de Auditoria assina o documento ROE canônico com Ed25519.
- O Hefesto armazena no painel somente a chave pública confiável.
- O agente não recebe a chave privada, não escolhe a chave pública e não pode editar o ROE já verificado.
- A associação do ROE à tarefa é feita pelo controlador antes da execução. A instalação liga automaticamente o target gate.
- A verificação ocorre no upload, antes de cada chamada de ferramenta, em cada redirecionamento HTTP e no dial de cada conexão.
- Exclusões têm precedência sobre ativos autorizados. Sem chave pública, sem assinatura, fora da janela, revogado, divergente ou acima do limite: a ação é recusada.

O arquivo contém os campos de campanha/tarefa, objetivo, justificativa, versão, janela UTC, ativos, exclusões, técnicas, limites, contas de teste por referência, política de dados, critérios, parada, contatos, rollback e divergência. Credenciais, tokens e a chave privada ficam fora do documento.

## Geração do par de chaves

Gere o par em uma estação de assinatura offline dedicada ou em um HSM/KMS com controle de dois responsáveis. Um canal ideal é um procedimento presencial ou um cofre corporativo de chaves com auditoria e MFA; não use o navegador, o painel, chat, e-mail, repositório Git, container do Hefesto ou uma variável de ambiente compartilhada para gerar ou guardar a privada.

Exemplo local com OpenSSL, executado na estação offline:

```sh
umask 077
openssl genpkey -algorithm ED25519 -out roe-signing-key.pem
openssl pkey -in roe-signing-key.pem -pubout -out roe-public-key.pem
chmod 600 roe-signing-key.pem
```

Proteja `roe-signing-key.pem` no HSM/cofre. A saída `roe-public-key.pem` pode ser transferida para o painel por um canal administrativo autenticado. Confirme o fingerprint SHA-256 exibido no painel com o fingerprint calculado na estação de assinatura.

Para calcular o mesmo fingerprint sobre a codificação DER PKIX:

```sh
openssl pkey -pubin -in roe-public-key.pem -outform DER | shasum -a 256
```

## Assinatura de um ROE

Mantenha o ROE não assinado como JSON canônico, sem segredos. O comando abaixo valida todos os campos obrigatórios e produz o envelope assinado:

```sh
go run ./cmd/roe-sign \
  -in roe.json \
  -key roe-signing-key.pem \
  -key-id auditoria-ed25519-2026-01 \
  -signed-at 2026-12-17T15:00:00Z \
  -out roe-signed.json
```

O arquivo `roe-signed.json` deve ser preservado como original assinado e registrado fora do Git. Qualquer mudança — inclusive em objetivo, ativo, exclusão, técnica, limite ou janela — exige nova versão, novo hash e nova assinatura.

## Carregamento no Hefesto

1. Abra **System settings → Signed ROE verification**.
2. Cole a chave pública PKIX PEM ou base64 e salve.
3. Compare o fingerprint com o registro da autoridade de assinatura.
4. Instale o ROE assinado na tarefa pelo controlador administrativo, informando o ambiente.
5. Confirme o hash, o `key_id`, a campanha, a tarefa e o ambiente no status da tarefa.

Para uma parada imediata ou revogação, use `DELETE /api/tasks/{id}/roe`. O enforcer em memória passa a recusar novas ações e o target gate é desligado. Para divergência, expiração ou alteração de escopo, preserve o original, revogue a vinculação e instale uma nova versão assinada; não edite o arquivo existente.

Rotacionar a chave pública exige primeiro distribuir a nova chave por procedimento administrativo e depois assinar novos ROEs com ela. Limpar a chave pública não apaga ROEs históricos, mas deixa novas ações de campanha sem confiança criptográfica e, portanto, bloqueadas.

## Limitações importantes

A chave pública compartilhada é global: qualquer custodiante da chave privada correspondente pode assinar ROEs para qualquer tarefa. Para separar unidades, campanhas ou clientes no futuro, use chaves distintas e uma política de `key_id`/revogação por escopo. A privada nunca deve ser enviada ao Hefesto.
