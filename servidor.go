package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
)

// Servidor expõe a API pública, a moderação e a interface.
type Servidor struct {
	Store      *Store
	AdminToken string // vazio = moderação desativada
}

const cookieVisitante = "guaranazal_visitante"

func (s *Servidor) Rotas(web http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { responder(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /api/providers", s.listar)
	mux.HandleFunc("POST /api/providers", s.cadastrar)
	mux.HandleFunc("POST /api/providers/{id}/ratings", s.avaliar)
	mux.HandleFunc("GET /api/admin/providers", s.admin(s.listarPendentes))
	mux.HandleFunc("POST /api/admin/providers/{id}/aprovar", s.admin(s.aprovar))
	mux.HandleFunc("DELETE /api/admin/providers/{id}", s.admin(s.remover))
	mux.Handle("/", web)
	return mux
}

func responder(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func erro(w http.ResponseWriter, status int, msg string) {
	responder(w, status, map[string]string{"erro": msg})
}

func (s *Servidor) listar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lista, err := s.Store.Buscar(q.Get("categoria"), q.Get("bairro"))
	if err != nil {
		log.Printf("listar: %v", err)
		erro(w, http.StatusInternalServerError, "erro interno")
		return
	}
	responder(w, http.StatusOK, lista)
}

func (s *Servidor) cadastrar(w http.ResponseWriter, r *http.Request) {
	var in NovoPrestador
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
		erro(w, http.StatusBadRequest, "JSON inválido")
		return
	}
	p, err := s.Store.Cadastrar(in)
	if EhErroCampo(err) {
		erro(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		log.Printf("cadastrar: %v", err)
		erro(w, http.StatusInternalServerError, "erro interno")
		return
	}
	// 202: recebido, mas só aparece na lista depois da aprovação.
	responder(w, http.StatusAccepted, map[string]any{"status": p.Status, "mensagem": "cadastro recebido; aparece na lista depois da aprovação"})
}

func (s *Servidor) avaliar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		erro(w, http.StatusBadRequest, "id inválido")
		return
	}
	var in struct {
		Score int `json:"score"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil || in.Score < 1 || in.Score > 5 {
		erro(w, http.StatusBadRequest, "a nota deve ser de 1 a 5")
		return
	}
	visitante := identificarVisitante(w, r)
	err = s.Store.Avaliar(id, visitante, in.Score)
	switch {
	case errors.Is(err, ErrNaoEncontrado):
		erro(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrJaAvaliou):
		erro(w, http.StatusConflict, err.Error())
	case err != nil:
		log.Printf("avaliar: %v", err)
		erro(w, http.StatusInternalServerError, "erro interno")
	default:
		responder(w, http.StatusCreated, map[string]string{"mensagem": "obrigado pela avaliação"})
	}
}

// identificarVisitante lê ou cria um identificador anônimo em cookie HttpOnly.
// Não é login: impede avaliações repetidas no mesmo navegador, não em navegadores diferentes.
func identificarVisitante(w http.ResponseWriter, r *http.Request) string {
	if c, err := r.Cookie(cookieVisitante); err == nil && len(c.Value) == 32 {
		return c.Value
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	http.SetCookie(w, &http.Cookie{
		Name: cookieVisitante, Value: id, Path: "/", MaxAge: 365 * 24 * 3600,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil,
	})
	return id
}

// admin exige "Authorization: Bearer <token>". Sem token configurado, responde 404.
func (s *Servidor) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.AdminToken == "" {
			erro(w, http.StatusNotFound, "rota não encontrada")
			return
		}
		esperado := "Bearer " + s.AdminToken
		recebido := r.Header.Get("Authorization")
		if subtle.ConstantTimeCompare([]byte(recebido), []byte(esperado)) != 1 {
			erro(w, http.StatusUnauthorized, "token de administrador inválido")
			return
		}
		h(w, r)
	}
}

func (s *Servidor) listarPendentes(w http.ResponseWriter, r *http.Request) {
	lista, err := s.Store.Pendentes()
	if err != nil {
		erro(w, http.StatusInternalServerError, "erro interno")
		return
	}
	responder(w, http.StatusOK, lista)
}

func (s *Servidor) aprovar(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		erro(w, http.StatusBadRequest, "id inválido")
		return
	}
	switch err := s.Store.Aprovar(id); {
	case errors.Is(err, ErrNaoEncontrado):
		erro(w, http.StatusNotFound, err.Error())
	case err != nil:
		erro(w, http.StatusInternalServerError, "erro interno")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Servidor) remover(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		erro(w, http.StatusBadRequest, "id inválido")
		return
	}
	switch err := s.Store.Remover(id); {
	case errors.Is(err, ErrNaoEncontrado):
		erro(w, http.StatusNotFound, err.Error())
	case err != nil:
		erro(w, http.StatusInternalServerError, "erro interno")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
