# Guaranazal

Marketplace de serviços locais, pensado para cidades pequenas como Maués (AM), a terra do guaraná. Prestadores se cadastram com categoria e bairro, moradores buscam e encontram o telefone, e avaliam o serviço de 1 a 5 estrelas.

## Como funciona

- **Cadastro com moderação.** Todo cadastro entra como *pendente* e só aparece na lista depois de aprovado por um administrador. Isso evita spam e cadastros falsos.
- **Uma avaliação por navegador.** Cada visitante recebe um identificador anônimo em cookie `HttpOnly`. Ele impede avaliações repetidas no mesmo navegador. Não é login: quem trocar de navegador pode avaliar de novo, e isso é aceito de propósito para não exigir cadastro dos moradores.
- **Telefone validado.** Aceita DDD + 8 ou 9 dígitos, com ou sem formatação. Guardado só com dígitos.
- **Média e contagem** calculadas no banco e devolvidas na API.

## Instalação e execução

```sh
make build
./guaranazal -addr :8080 -db guaranazal.db -admin-token "$(openssl rand -hex 24)"
# abra http://localhost:8080
```

O token de administrador também pode vir da variável `GUARANAZAL_ADMIN_TOKEN`. Sem token (com 16 caracteres ou mais), a moderação fica desativada e as rotas `/api/admin/*` respondem 404.

## API pública

| Método | Rota | Descrição |
|---|---|---|
| GET | `/api/providers?categoria=&bairro=` | Lista prestadores **aprovados**, filtro parcial sem diferenciar caixa, ordenados pela média |
| POST | `/api/providers` | Cadastra: `name`, `category`, `bairro`, `phone` (obrigatórios), `description`. Responde 202 |
| POST | `/api/providers/{id}/ratings` | Avalia: `{"score": 1..5}`. 201 ok, 409 se o navegador já avaliou, 404 se não aprovado |
| GET | `/healthz` | Verificação de saúde |

## API de moderação

Exige `Authorization: Bearer <token>`.

| Método | Rota | Descrição |
|---|---|---|
| GET | `/api/admin/providers` | Cadastros pendentes |
| POST | `/api/admin/providers/{id}/aprovar` | Aprova (204) |
| DELETE | `/api/admin/providers/{id}` | Remove o cadastro e suas avaliações (204) |

Exemplo:

```sh
curl -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/admin/providers
curl -X POST -H "Authorization: Bearer $TOKEN" http://localhost:8080/api/admin/providers/3/aprovar
```

## Opções

| Opção | Padrão | Descrição |
|---|---|---|
| `-addr` | `:8080` | Endereço de escuta |
| `-db` | `guaranazal.db` | Arquivo SQLite |
| `-admin-token` | `$GUARANAZAL_ADMIN_TOKEN` | Token de moderação |
| `-versao` | | Mostra a versão e sai |

## Desenvolvimento

```sh
make test
```

## Próximos passos

- Denúncia de cadastro e de avaliação.
- Login de prestador para editar o próprio cadastro.
- Painel de moderação na própria interface, hoje feita por API.

## Licença

MIT. Veja [LICENSE](LICENSE).
