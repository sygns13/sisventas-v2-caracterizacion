package escenario

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func escribir(t *testing.T, dir, id, contenido string) {
	t.Helper()
	ruta := filepath.Join(dir, filepath.FromSlash(id)+".yaml")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ruta, []byte(contenido), 0o600); err != nil {
		t.Fatal(err)
	}
}

const valido = `
nombre: humo
descripcion: prueba
pasos:
  - nombre: listar
    metodo: GET
    ruta: /api/backend/marcas
    estado: 200
    capturar: {total: totalElements}
verificaciones:
  - nombre: cuenta
    sql: SELECT COUNT(*) AS total FROM marcas
`

func TestCargarValido(t *testing.T) {
	dir := t.TempDir()
	escribir(t, dir, "plataforma/humo", valido)
	e, err := Cargar(dir, "plataforma/humo")
	if err != nil {
		t.Fatal(err)
	}
	if e.ID != "plataforma/humo" || len(e.Pasos) != 1 || e.Pasos[0].Capturar["total"] != "totalElements" {
		t.Fatalf("escenario inesperado: %+v", e)
	}
	ids, err := Listar(dir)
	if err != nil || len(ids) != 1 || ids[0] != "plataforma/humo" {
		t.Fatalf("Listar = %v, %v", ids, err)
	}
}

func TestCargarRechazaIDFueraDeEscenarios(t *testing.T) {
	for _, id := range []string{"../x/humo", "plataforma/../../x", "a/b/c", "Plataforma/Humo"} {
		if _, err := Cargar(t.TempDir(), id); err == nil || !strings.Contains(err.Error(), "<componente>/<nombre>") {
			t.Errorf("%s: error = %v", id, err)
		}
	}
}

func TestCargarInvalido(t *testing.T) {
	casos := map[string]struct{ yaml, espera string }{
		"campo desconocido": {strings.Replace(valido, "descripcion:", "descripción:", 1), "not found"},
		"sql de escritura":  {strings.Replace(valido, "SELECT COUNT(*) AS total FROM marcas", "DELETE FROM marcas", 1), "solo una sentencia"},
		"dos sentencias":    {strings.Replace(valido, "FROM marcas", "FROM marcas; DROP TABLE marcas", 1), "solo una sentencia"},
		"sin estado":        {strings.Replace(valido, "    estado: 200\n", "", 1), "estado HTTP"},
		"ruta fuera de api": {strings.Replace(valido, "/api/backend/marcas", "/actuator", 1), "/api/"},
		"auth inválido":     {strings.Replace(valido, "    estado: 200", "    estado: 200\n    auth: root", 1), "auth"},
		"nombre distinto":   {strings.Replace(valido, "nombre: humo", "nombre: otro", 1), "distinto"},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			dir := t.TempDir()
			escribir(t, dir, "plataforma/humo", c.yaml)
			_, err := Cargar(dir, "plataforma/humo")
			if err == nil || !strings.Contains(err.Error(), c.espera) {
				t.Fatalf("error = %v; se esperaba que contenga %q", err, c.espera)
			}
		})
	}
}
