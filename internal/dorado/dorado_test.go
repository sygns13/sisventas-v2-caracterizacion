package dorado

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestSerializarEstable(t *testing.T) {
	r := Resultado{Escenario: "a/b", Pasos: []Paso{{Nombre: "x", Metodo: "GET", Ruta: "/api/x", Estado: 200,
		Cuerpo: map[string]any{"z": 1, "a": "<TOKEN>"}}}}
	b1, err := Serializar(r)
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := Serializar(r)
	if string(b1) != string(b2) {
		t.Fatal("no determinista")
	}
	s := string(b1)
	if !strings.Contains(s, `"a": "<TOKEN>"`) || strings.Index(s, `"a"`) > strings.Index(s, `"z"`) || !strings.HasSuffix(s, "}\n") {
		t.Fatalf("formato inesperado:\n%s", s)
	}
}

func TestSinSecretos(t *testing.T) {
	if err := SinSecretos([]byte(`{"a":"hola"}`), "", "abc", "secretoX"); err != nil {
		t.Fatal(err)
	}
	err := SinSecretos([]byte(`{"a":"xx secretoX"}`), "otro", "secretoX")
	if !errors.Is(err, ErrSecreto) || strings.Contains(err.Error(), "secretoX") {
		t.Fatalf("error = %v", err)
	}
}

func TestComparar(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "comp", "esc.json")
	escrito, diff, err := Comparar(ruta, []byte("a\nb\n"), false)
	if err != nil || !escrito || diff != "" {
		t.Fatalf("primera vez: %v %q %v", escrito, diff, err)
	}
	escrito, diff, err = Comparar(ruta, []byte("a\nb\n"), false)
	if err != nil || escrito || diff != "" {
		t.Fatalf("igual: %v %q %v", escrito, diff, err)
	}
	escrito, diff, err = Comparar(ruta, []byte("a\nc\n"), false)
	if err != nil || escrito || !strings.Contains(diff, "-    2 b") || !strings.Contains(diff, "+    2 c") {
		t.Fatalf("distinto: %v %q %v", escrito, diff, err)
	}
	escrito, _, err = Comparar(ruta, []byte("a\nc\n"), true)
	if err != nil || !escrito {
		t.Fatalf("actualizar: %v %v", escrito, err)
	}
}
