package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

const tokenAdmin = "token-admin-de-teste-123"

func servidorDeTeste(t *testing.T) (http.Handler, *Store) {
	t.Helper()
	st, err := AbrirStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Fechar() })
	st.agora = func() time.Time { return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) }
	web, _ := interfaceWeb()
	return (&Servidor{Store: st, AdminToken: tokenAdmin}).Rotas(web), st
}

func pedir(h http.Handler, metodo, caminho, corpo string, cabecalhos map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(metodo, caminho, strings.NewReader(corpo))
	for k, v := range cabecalhos {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const cadastroValido = `{"name":"Maria Eletricista","category":"Eletricista","bairro":"Centro","phone":"(92) 98877-6655","description":"Instalação e reparo"}`

func aprovar(t *testing.T, h http.Handler, id int64) {
	t.Helper()
	rec := pedir(h, "POST", "/api/admin/providers/"+strconv.FormatInt(id, 10)+"/aprovar", "", map[string]string{"Authorization": "Bearer " + tokenAdmin})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("aprovar: %d %s", rec.Code, rec.Body)
	}
}

func TestCadastroFicaPendenteAteAprovacao(t *testing.T) {
	h, _ := servidorDeTeste(t)
	rec := pedir(h, "POST", "/api/providers", cadastroValido, nil)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("cadastro: %d %s", rec.Code, rec.Body)
	}
	rec = pedir(h, "GET", "/api/providers", "", nil)
	if strings.Contains(rec.Body.String(), "Maria") {
		t.Fatal("cadastro pendente não deveria aparecer na lista pública")
	}
	aprovar(t, h, 1)
	rec = pedir(h, "GET", "/api/providers", "", nil)
	if !strings.Contains(rec.Body.String(), "Maria") {
		t.Fatalf("aprovado deveria aparecer: %s", rec.Body)
	}
}

func TestValidacaoDoCadastro(t *testing.T) {
	h, _ := servidorDeTeste(t)
	casos := map[string]string{
		"telefone curto":    `{"name":"A","category":"C","bairro":"B","phone":"123"}`,
		"campo obrigatório": `{"name":"","category":"C","bairro":"B","phone":"92988776655"}`,
		"json inválido":     `{"name":`,
	}
	for nome, corpo := range casos {
		if rec := pedir(h, "POST", "/api/providers", corpo, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: esperava 400, veio %d", nome, rec.Code)
		}
	}
}

func TestTelefoneNormalizado(t *testing.T) {
	var n NovoPrestador = NovoPrestador{Nome: "a", Categoria: "c", Bairro: "b", Telefone: "(92) 98877-6655"}
	if err := n.Validar(); err != nil || n.Telefone != "92988776655" {
		t.Fatalf("telefone: %q, %v", n.Telefone, err)
	}
}

func TestAvaliacaoUmaVezPorNavegador(t *testing.T) {
	h, _ := servidorDeTeste(t)
	pedir(h, "POST", "/api/providers", cadastroValido, nil)
	aprovar(t, h, 1)

	rec := pedir(h, "POST", "/api/providers/1/ratings", `{"score":5}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("primeira nota: %d %s", rec.Code, rec.Body)
	}
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == cookieVisitante {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly {
		t.Fatal("deveria emitir cookie de visitante HttpOnly")
	}

	rec = pedir(h, "POST", "/api/providers/1/ratings", `{"score":1}`, nil, cookie)
	if rec.Code != http.StatusConflict {
		t.Fatalf("segunda nota do mesmo navegador deveria ser 409, veio %d", rec.Code)
	}

	rec = pedir(h, "POST", "/api/providers/1/ratings", `{"score":3}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("outro navegador deveria poder avaliar: %d", rec.Code)
	}
}

func TestMediaEContagem(t *testing.T) {
	h, st := servidorDeTeste(t)
	pedir(h, "POST", "/api/providers", cadastroValido, nil)
	aprovar(t, h, 1)
	st.Avaliar(1, "v1", 5)
	st.Avaliar(1, "v2", 4)
	st.Avaliar(1, "v3", 4)

	lista, _ := st.Buscar("", "")
	if len(lista) != 1 || lista[0].RatingCount != 3 || lista[0].Average != 4.33 {
		t.Fatalf("média/contagem: %+v", lista)
	}
}

func TestSoAprovadoPodeSerAvaliado(t *testing.T) {
	h, _ := servidorDeTeste(t)
	pedir(h, "POST", "/api/providers", cadastroValido, nil)
	rec := pedir(h, "POST", "/api/providers/1/ratings", `{"score":5}`, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("pendente não deveria aceitar nota: %d", rec.Code)
	}
}

func TestBuscaParcialSemCaixa(t *testing.T) {
	h, st := servidorDeTeste(t)
	pedir(h, "POST", "/api/providers", cadastroValido, nil)
	aprovar(t, h, 1)
	if lista, _ := st.Buscar("ELETRI", "cent"); len(lista) != 1 {
		t.Fatal("busca parcial sem diferenciar caixa deveria achar")
	}
	if lista, _ := st.Buscar("encanador", ""); len(lista) != 0 {
		t.Fatal("categoria diferente não deveria aparecer")
	}
}

func TestAdminExigeToken(t *testing.T) {
	h, _ := servidorDeTeste(t)
	if rec := pedir(h, "GET", "/api/admin/providers", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("sem token: %d", rec.Code)
	}
	if rec := pedir(h, "GET", "/api/admin/providers", "", map[string]string{"Authorization": "Bearer errado"}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("token errado: %d", rec.Code)
	}
	if rec := pedir(h, "GET", "/api/admin/providers", "", map[string]string{"Authorization": "Bearer " + tokenAdmin}); rec.Code != http.StatusOK {
		t.Fatalf("token certo: %d", rec.Code)
	}
}

func TestAdminDesativadoSemToken(t *testing.T) {
	st, _ := AbrirStore(":memory:")
	defer st.Fechar()
	web, _ := interfaceWeb()
	h := (&Servidor{Store: st}).Rotas(web)
	if rec := pedir(h, "GET", "/api/admin/providers", "", map[string]string{"Authorization": "Bearer "}); rec.Code != http.StatusNotFound {
		t.Fatalf("moderação sem token deveria ser 404, veio %d", rec.Code)
	}
}

func TestRemoverApagaAvaliacoes(t *testing.T) {
	h, st := servidorDeTeste(t)
	pedir(h, "POST", "/api/providers", cadastroValido, nil)
	aprovar(t, h, 1)
	st.Avaliar(1, "v1", 5)
	rec := pedir(h, "DELETE", "/api/admin/providers/1", "", map[string]string{"Authorization": "Bearer " + tokenAdmin})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("remover: %d", rec.Code)
	}
	var n int
	st.db.QueryRow(`SELECT COUNT(*) FROM avaliacoes`).Scan(&n)
	if n != 0 {
		t.Fatalf("avaliações órfãs: %d", n)
	}
}

func TestInterfaceEHealth(t *testing.T) {
	h, _ := servidorDeTeste(t)
	if rec := pedir(h, "GET", "/", "", nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>") {
		t.Fatalf("interface: %d", rec.Code)
	}
	rec := pedir(h, "GET", "/healthz", "", nil)
	var corpo map[string]string
	json.Unmarshal(rec.Body.Bytes(), &corpo)
	if rec.Code != 200 || corpo["status"] != "ok" {
		t.Fatal("healthz falhou")
	}
}
