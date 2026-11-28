// guaranazal: marketplace de serviços locais. API em Go (biblioteca padrão),
// dados em um arquivo JSON e uma página estática em public/.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Provider é um prestador de serviço cadastrado.
type Provider struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Category    string    `json:"category"`
	Bairro      string    `json:"bairro"`
	Phone       string    `json:"phone"`
	Description string    `json:"description"`
	Ratings     []int     `json:"ratings"`
	CreatedAt   time.Time `json:"created_at"`
}

// Average devolve a média das avaliações (0 se não houver).
func (p Provider) Average() float64 {
	if len(p.Ratings) == 0 {
		return 0
	}
	sum := 0
	for _, r := range p.Ratings {
		sum += r
	}
	return float64(sum) / float64(len(p.Ratings))
}

// Store guarda os prestadores em memória e persiste em um arquivo JSON.
type Store struct {
	mu        sync.Mutex
	path      string
	nextID    int
	Providers []Provider `json:"providers"`
}

func OpenStore(path string) (*Store, error) {
	s := &Store{path: path, nextID: 1}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, err
	}
	for _, p := range s.Providers {
		if p.ID >= s.nextID {
			s.nextID = p.ID + 1
		}
	}
	return s, nil
}

// saveLocked grava o estado atual; chamar com s.mu travado.
func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Search lista prestadores filtrando por categoria e bairro (texto parcial, sem caixa).
func (s *Store) Search(category, bairro string) []Provider {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Provider{}
	for _, p := range s.Providers {
		if category != "" && !strings.Contains(strings.ToLower(p.Category), strings.ToLower(category)) {
			continue
		}
		if bairro != "" && !strings.Contains(strings.ToLower(p.Bairro), strings.ToLower(bairro)) {
			continue
		}
		out = append(out, p)
	}
	return out
}

// Add cadastra um prestador.
func (s *Store) Add(p Provider) (Provider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.ID = s.nextID
	s.nextID++
	p.CreatedAt = time.Now().UTC()
	p.Ratings = []int{}
	s.Providers = append(s.Providers, p)
	return p, s.saveLocked()
}

// Rate adiciona uma nota de 1 a 5 ao prestador.
func (s *Store) Rate(id, score int) (Provider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.Providers {
		if s.Providers[i].ID == id {
			s.Providers[i].Ratings = append(s.Providers[i].Ratings, score)
			return s.Providers[i], s.saveLocked()
		}
	}
	return Provider{}, errNotFound
}

var errNotFound = errors.New("não encontrado")

type server struct{ store *Store }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"erro": msg})
}

func (srv *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/providers", srv.list)
	mux.HandleFunc("POST /api/providers", srv.create)
	mux.HandleFunc("POST /api/providers/{id}/ratings", srv.rate)
	mux.Handle("/", http.FileServer(http.Dir("public")))
	return mux
}

func (srv *server) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	writeJSON(w, http.StatusOK, srv.store.Search(q.Get("categoria"), q.Get("bairro")))
}

type providerInput struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Bairro      string `json:"bairro"`
	Phone       string `json:"phone"`
	Description string `json:"description"`
}

func (srv *server) create(w http.ResponseWriter, r *http.Request) {
	var in providerInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	in.Name, in.Category, in.Bairro = strings.TrimSpace(in.Name), strings.TrimSpace(in.Category), strings.TrimSpace(in.Bairro)
	if in.Name == "" || in.Category == "" || in.Bairro == "" || strings.TrimSpace(in.Phone) == "" {
		writeErr(w, http.StatusBadRequest, "nome, categoria, bairro e telefone são obrigatórios")
		return
	}
	p, err := srv.store.Add(Provider{
		Name: in.Name, Category: in.Category, Bairro: in.Bairro,
		Phone: strings.TrimSpace(in.Phone), Description: strings.TrimSpace(in.Description),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro ao salvar")
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (srv *server) rate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "id inválido")
		return
	}
	var in struct {
		Score int `json:"score"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil || in.Score < 1 || in.Score > 5 {
		writeErr(w, http.StatusBadRequest, "a nota deve ser de 1 a 5")
		return
	}
	p, err := srv.store.Rate(id, in.Score)
	if errors.Is(err, errNotFound) {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "erro ao salvar")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func main() {
	addr := flag.String("addr", ":8080", "endereço de escuta")
	dataFile := flag.String("data", "data.json", "arquivo de dados")
	flag.Parse()

	store, err := OpenStore(*dataFile)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("guaranazal em http://localhost%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, (&server{store: store}).routes()))
}
