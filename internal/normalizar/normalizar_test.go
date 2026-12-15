package normalizar

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func aJSON(t *testing.T, v any) string {
	t.Helper()
	var sb strings.Builder
	enc := json.NewEncoder(&sb)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(sb.String(), "\n")
}

func TestTokensSiempreSeReemplazan(t *testing.T) {
	r := Reglas{}
	got := r.Cuerpo([]byte(`{"access_token":"abc","refresh_token":"def","jti":"x","token_type":"bearer",
		"otro":"Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.firma_x-1","nulo":null}`))
	want := `{"access_token":"<TOKEN>","jti":"<TOKEN>","nulo":null,"otro":"Bearer <TOKEN>","refresh_token":"<TOKEN>","token_type":"bearer"}`
	if s := aJSON(t, got); s != want {
		t.Fatalf("\n got: %s\nwant: %s", s, want)
	}
}

func TestClavesYPatronesDelEscenario(t *testing.T) {
	r := Reglas{
		Claves:   map[string]string{"createdAt": "<FECHA>", "id": "<ID>"},
		Patrones: []Patron{{Re: regexp.MustCompile(`\d{4}-\d{2}-\d{2}`), Reemplazo: "<DIA>"}},
	}
	got := r.Cuerpo([]byte(`{"content":[{"id":7,"createdAt":"2020-01-01","nombre":"x 2024-02-03"}],"total":12345678901234567890}`))
	want := `{"content":[{"createdAt":"<FECHA>","id":"<ID>","nombre":"x <DIA>"}],"total":12345678901234567890}`
	if s := aJSON(t, got); s != want {
		t.Fatalf("\n got: %s\nwant: %s", s, want)
	}
}

func TestCuerpoNoJSONYVacio(t *testing.T) {
	r := Reglas{}
	if got := r.Cuerpo([]byte("  ")); got != nil {
		t.Fatalf("vacío = %v", got)
	}
	if got := r.Cuerpo([]byte("hola eyJa.b.c")); got != "hola <TOKEN>" {
		t.Fatalf("texto = %v", got)
	}
	if got := r.Cuerpo([]byte(`{"a":1} {"b":2}`)); got != `{"a":1} {"b":2}` {
		t.Fatalf("dos JSON = %v", got)
	}
}

func TestEsDeterminista(t *testing.T) {
	r := Reglas{}
	in := []byte(`{"z":1,"a":{"y":[3,2,1],"b":"c"}}`)
	a, b := aJSON(t, r.Cuerpo(in)), aJSON(t, r.Cuerpo(in))
	if a != b || a != `{"a":{"b":"c","y":[3,2,1]},"z":1}` {
		t.Fatalf("no determinista o sin ordenar: %s / %s", a, b)
	}
}

func TestCrudoNoNormaliza(t *testing.T) {
	jwt := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.firma" // gitleaks:allow (JWT ficticio)
	v, ok := Crudo([]byte(`{"access_token":"` + jwt + `","n":9007199254740993}`)).(map[string]any)
	if !ok || v["access_token"] != jwt || fmt.Sprint(v["n"]) != "9007199254740993" {
		t.Fatalf("Crudo = %#v", v)
	}
	if Crudo([]byte("  ")) != nil || Crudo([]byte("texto")) != "texto" {
		t.Fatal("Crudo de vacío o texto")
	}
}
