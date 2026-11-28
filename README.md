# Guaranazal

Marketplace de serviços locais, pensado para cidades pequenas como Maués (AM), a terra do guaraná. Prestadores se cadastram com categoria e bairro, e moradores buscam, encontram o telefone e avaliam o serviço de 1 a 5 estrelas.

## Stack

- **Backend:** Go, apenas a biblioteca padrão (`net/http`, roteamento por método).
- **Dados:** arquivo JSON (`data.json`), gravado com escrita atômica.
- **Frontend:** página estática em `public/`, sem frameworks.

## Como rodar

```sh
go build -o guaranazal .
./guaranazal -addr :8080 -data data.json
```

Abra http://localhost:8080.

## API

| Método | Rota | Descrição |
|---|---|---|
| GET | `/api/providers?categoria=&bairro=` | Lista prestadores, com filtros parciais e sem diferenciar maiúsculas |
| POST | `/api/providers` | Cadastra: `name`, `category`, `bairro`, `phone` (obrigatórios), `description` |
| POST | `/api/providers/{id}/ratings` | Avalia: `{"score": 1..5}` |

## Próximos passos

- Autenticação para evitar avaliações repetidas.
- Migrar de JSON para SQLite.
- Moderação de cadastros.
