package main

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Status de um cadastro.
const (
	Pendente = "pendente"
	Aprovado = "aprovado"
)

var (
	ErrNaoEncontrado = errors.New("não encontrado")
	ErrJaAvaliou     = errors.New("você já avaliou este prestador")
)

// Provider é um prestador de serviço.
type Provider struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Category    string    `json:"category"`
	Bairro      string    `json:"bairro"`
	Phone       string    `json:"phone"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	Average     float64   `json:"average"`
	RatingCount int       `json:"rating_count"`
	CreatedAt   time.Time `json:"created_at"`
}

// Store persiste em SQLite.
type Store struct {
	db    *sql.DB
	agora func() time.Time
}

// AbrirStore abre ou cria o banco. Use ":memory:" nos testes.
func AbrirStore(caminho string) (*Store, error) {
	db, err := sql.Open("sqlite", caminho)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000;
	CREATE TABLE IF NOT EXISTS prestadores (
		id        INTEGER PRIMARY KEY,
		nome      TEXT NOT NULL,
		categoria TEXT NOT NULL,
		bairro    TEXT NOT NULL,
		telefone  TEXT NOT NULL,
		descricao TEXT NOT NULL DEFAULT '',
		status    TEXT NOT NULL DEFAULT 'pendente',
		criado_em INTEGER NOT NULL
	);
	CREATE TABLE IF NOT EXISTS avaliacoes (
		prestador_id INTEGER NOT NULL REFERENCES prestadores(id) ON DELETE CASCADE,
		visitante    TEXT NOT NULL,
		nota         INTEGER NOT NULL CHECK (nota BETWEEN 1 AND 5),
		criado_em    INTEGER NOT NULL,
		PRIMARY KEY (prestador_id, visitante)
	);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, agora: time.Now}, nil
}

func (s *Store) Fechar() error { return s.db.Close() }

// Cadastrar grava um prestador como pendente, após validação.
func (s *Store) Cadastrar(in NovoPrestador) (Provider, error) {
	if err := in.Validar(); err != nil {
		return Provider{}, err
	}
	agora := s.agora().UTC()
	res, err := s.db.Exec(`INSERT INTO prestadores (nome, categoria, bairro, telefone, descricao, status, criado_em)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, in.Nome, in.Categoria, in.Bairro, in.Telefone, in.Descricao, Pendente, agora.Unix())
	if err != nil {
		return Provider{}, err
	}
	id, _ := res.LastInsertId()
	return Provider{ID: id, Name: in.Nome, Category: in.Categoria, Bairro: in.Bairro, Phone: in.Telefone,
		Description: in.Descricao, Status: Pendente, CreatedAt: agora}, nil
}

// Buscar lista prestadores APROVADOS, com filtros parciais sem diferenciar maiúsculas.
func (s *Store) Buscar(categoria, bairro string) ([]Provider, error) {
	return s.listar(`status = ?`, []any{Aprovado}, categoria, bairro)
}

// Pendentes lista os cadastros aguardando moderação.
func (s *Store) Pendentes() ([]Provider, error) {
	return s.listar(`status = ?`, []any{Pendente}, "", "")
}

func (s *Store) listar(where string, args []any, categoria, bairro string) ([]Provider, error) {
	q := `SELECT p.id, p.nome, p.categoria, p.bairro, p.telefone, p.descricao, p.status, p.criado_em,
		COALESCE(AVG(a.nota), 0), COUNT(a.nota)
		FROM prestadores p LEFT JOIN avaliacoes a ON a.prestador_id = p.id
		WHERE ` + where
	if categoria != "" {
		q += ` AND LOWER(p.categoria) LIKE ?`
		args = append(args, "%"+strings.ToLower(categoria)+"%")
	}
	if bairro != "" {
		q += ` AND LOWER(p.bairro) LIKE ?`
		args = append(args, "%"+strings.ToLower(bairro)+"%")
	}
	q += ` GROUP BY p.id ORDER BY COALESCE(AVG(a.nota), 0) DESC, p.nome`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Provider{}
	for rows.Next() {
		var p Provider
		var criado int64
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.Bairro, &p.Phone, &p.Description, &p.Status, &criado, &p.Average, &p.RatingCount); err != nil {
			return nil, err
		}
		p.CreatedAt = time.Unix(criado, 0).UTC()
		p.Average = float64(int(p.Average*100+0.5)) / 100
		out = append(out, p)
	}
	return out, rows.Err()
}

// Aprovar muda o status para aprovado.
func (s *Store) Aprovar(id int64) error {
	return s.afetar(`UPDATE prestadores SET status = ? WHERE id = ?`, Aprovado, id)
}

// Remover apaga o cadastro e suas avaliações.
func (s *Store) Remover(id int64) error {
	return s.afetar(`DELETE FROM prestadores WHERE id = ?`, id)
}

func (s *Store) afetar(q string, args ...any) error {
	res, err := s.db.Exec(q, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNaoEncontrado
	}
	return nil
}

// Avaliar registra a nota de um visitante. Só prestadores aprovados podem ser avaliados,
// e cada visitante avalia uma vez.
func (s *Store) Avaliar(id int64, visitante string, nota int) error {
	var status string
	err := s.db.QueryRow(`SELECT status FROM prestadores WHERE id = ?`, id).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && status != Aprovado) {
		return ErrNaoEncontrado
	}
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO avaliacoes (prestador_id, visitante, nota, criado_em) VALUES (?, ?, ?, ?)`,
		id, visitante, nota, s.agora().Unix())
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return ErrJaAvaliou
	}
	return err
}

// NovoPrestador são os dados enviados no cadastro.
type NovoPrestador struct {
	Nome      string `json:"name"`
	Categoria string `json:"category"`
	Bairro    string `json:"bairro"`
	Telefone  string `json:"phone"`
	Descricao string `json:"description"`
}

// Validar normaliza e confere os campos. Telefone aceita DDD + 8 ou 9 dígitos.
func (n *NovoPrestador) Validar() error {
	n.Nome = strings.TrimSpace(n.Nome)
	n.Categoria = strings.TrimSpace(n.Categoria)
	n.Bairro = strings.TrimSpace(n.Bairro)
	n.Descricao = strings.TrimSpace(n.Descricao)
	n.Telefone = digitos(n.Telefone)
	switch {
	case n.Nome == "" || n.Categoria == "" || n.Bairro == "":
		return erroCampo("nome, categoria e bairro são obrigatórios")
	case len(n.Nome) > 100 || len(n.Categoria) > 60 || len(n.Bairro) > 60:
		return erroCampo("nome até 100 caracteres, categoria e bairro até 60")
	case len(n.Descricao) > 500:
		return erroCampo("descrição até 500 caracteres")
	case len(n.Telefone) < 10 || len(n.Telefone) > 11:
		return erroCampo("telefone deve ter DDD e número (10 ou 11 dígitos)")
	}
	return nil
}

func digitos(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// erroCampo é uma mensagem para o usuário, marcada como erro de entrada.
type erroCampo string

func (e erroCampo) Error() string { return string(e) }

// EhErroCampo diz se o erro é de validação (HTTP 400).
func EhErroCampo(err error) bool {
	var e erroCampo
	return errors.As(err, &e)
}
