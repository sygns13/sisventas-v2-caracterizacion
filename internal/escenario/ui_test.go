package escenario

import (
	"slices"
	"testing"
)

func TestUISoloEnFrontend(t *testing.T) {
	casos := []struct {
		id     string
		ui     bool
		pasos  bool
		valido bool
	}{
		{"frontend/login", true, false, true},
		{"frontend/login", false, true, false}, // en frontend/ el flujo es obligatorio
		{"ventas/login", true, false, false},
		{"ventas/login", false, false, false}, // sin ui hacen falta pasos
	}
	for _, c := range casos {
		e := Escenario{ID: c.id, Nombre: "login", UI: c.ui}
		if c.pasos {
			e.Pasos = []Paso{{Nombre: "x", Metodo: "GET", Ruta: "/api/x", Estado: 200}}
		}
		if err := e.validar(); (err == nil) != c.valido {
			t.Errorf("%s ui=%v pasos=%v: error %v, válido %v", c.id, c.ui, c.pasos, err, c.valido)
		}
	}
}

func TestFiltrar(t *testing.T) {
	ids := []string{"caja/a", "frontend/b", "ventas/c"}
	if got := Filtrar(ids, true); !slices.Equal(got, []string{"frontend/b"}) {
		t.Errorf("ui: %v", got)
	}
	if got := Filtrar(ids, false); !slices.Equal(got, []string{"caja/a", "ventas/c"}) {
		t.Errorf("http: %v", got)
	}
}
