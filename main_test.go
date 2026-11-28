package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func novoServidor(t *testing.T) (http.Handler, string) {
	t.Helper()
	arq := filepath.Join(t.TempDir(), "data.json")
	st, err := OpenStore(arq)
	if err != nil {
		t.Fatal(err)
	}
	return (&server{store: st}).routes(), arq
}

func req(h http.Handler, metodo, rota, corpo string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(metodo, rota, strings.NewReader(corpo))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestCadastroBuscaEAvaliacao(t *testing.T) {
	h, _ := novoServidor(t)
	rec := req(h, "POST", "/api/providers", `{"name":"João","category":"Eletricista","bairro":"Centro","phone":"92 99999-0000"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("cadastro: %d %s", rec.Code, rec.Body)
	}
	var p Provider
	json.Unmarshal(rec.Body.Bytes(), &p)

	rec = req(h, "GET", "/api/providers?categoria=eletri&bairro=cen", "")
	var lista []Provider
	json.Unmarshal(rec.Body.Bytes(), &lista)
	if len(lista) != 1 {
		t.Fatalf("busca sem filtro case-insensitive: %d resultados", len(lista))
	}

	rec = req(h, "POST", "/api/providers/1/ratings", `{"score":4}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("avaliar: %d", rec.Code)
	}
	rec = req(h, "POST", "/api/providers/1/ratings", `{"score":9}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("nota 9 deveria ser recusada, veio %d", rec.Code)
	}
	rec = req(h, "POST", "/api/providers/99/ratings", `{"score":3}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("prestador inexistente deveria dar 404, veio %d", rec.Code)
	}
}

func TestValidacaoDeCadastro(t *testing.T) {
	h, _ := novoServidor(t)
	rec := req(h, "POST", "/api/providers", `{"name":"","category":"x","bairro":"y","phone":"1"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("nome vazio deveria ser recusado, veio %d", rec.Code)
	}
}

func TestPersistenciaEmArquivo(t *testing.T) {
	h, arq := novoServidor(t)
	req(h, "POST", "/api/providers", `{"name":"Ana","category":"Diarista","bairro":"Centro","phone":"92 90000-1111"}`)
	req(h, "POST", "/api/providers/1/ratings", `{"score":5}`)

	st, err := OpenStore(arq)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Providers) != 1 || len(st.Providers[0].Ratings) != 1 {
		t.Fatalf("dados não persistiram: %+v", st.Providers)
	}
	if st.nextID != 2 {
		t.Fatalf("próximo ID deveria ser 2, veio %d", st.nextID)
	}
}
