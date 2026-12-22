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

func TestCargarConPreparacion(t *testing.T) {
	dir := t.TempDir()
	y := strings.Replace(valido, "pasos:", "preparacion:\n  - nombre: empresa-2\n    sql: |\n      INSERT INTO empresas (id) VALUES (2);\n      INSERT INTO users (id, password) VALUES (9, '{{hash_clave_prueba}}');\npasos:", 1)
	escribir(t, dir, "plataforma/humo", y)
	e, err := Cargar(dir, "plataforma/humo")
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Preparacion) != 1 || e.Preparacion[0].Nombre != "empresa-2" || !strings.Contains(e.Preparacion[0].SQL, "users") {
		t.Fatalf("preparación inesperada: %+v", e.Preparacion)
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
		"campo desconocido":   {strings.Replace(valido, "descripcion:", "descripción:", 1), "not found"},
		"sql de escritura":    {strings.Replace(valido, "SELECT COUNT(*) AS total FROM marcas", "DELETE FROM marcas", 1), "solo una sentencia"},
		"dos sentencias":      {strings.Replace(valido, "FROM marcas", "FROM marcas; DROP TABLE marcas", 1), "solo una sentencia"},
		"sin estado":          {strings.Replace(valido, "    estado: 200\n", "", 1), "estado HTTP"},
		"ruta fuera de api":   {strings.Replace(valido, "/api/backend/marcas", "/actuator", 1), "/api/"},
		"auth inválido":       {strings.Replace(valido, "    estado: 200", "    estado: 200\n    auth: root", 1), "auth"},
		"nombre distinto":     {strings.Replace(valido, "nombre: humo", "nombre: otro", 1), "distinto"},
		"preparación vacía":   {strings.Replace(valido, "pasos:", "preparacion:\n  - nombre: x\n    sql: \"\"\npasos:", 1), "sql vacío"},
		"preparación use":     {strings.Replace(valido, "pasos:", "preparacion:\n  - nombre: x\n    sql: USE mysql\npasos:", 1), "solo datos"},
		"preparación grant":   {strings.Replace(valido, "pasos:", "preparacion:\n  - nombre: x\n    sql: GRANT ALL ON *.* TO x\npasos:", 1), "solo datos"},
		"preparación outfile": {strings.Replace(valido, "pasos:", "preparacion:\n  - nombre: x\n    sql: SELECT 1 INTO OUTFILE '/tmp/x'\npasos:", 1), "solo datos"},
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

func TestCargarPreparacionDesdeArchivo(t *testing.T) {
	dir := t.TempDir()
	con := func(prep string) string {
		return strings.Replace(valido, "pasos:", "preparacion:\n  - {nombre: datos, "+prep+"}\npasos:", 1)
	}
	escribir(t, dir, "plataforma/humo", con("archivo: plataforma/datos.sql"))
	if _, err := Cargar(dir, "plataforma/humo"); err == nil {
		t.Fatal("se esperaba error: el archivo no existe")
	}
	sql := filepath.Join(dir, "plataforma", "datos.sql")
	if err := os.WriteFile(sql, []byte("UPDATE clientes SET nombre = 'X';"), 0o600); err != nil {
		t.Fatal(err)
	}
	e, err := Cargar(dir, "plataforma/humo")
	if err != nil || e.Preparacion[0].SQL != "UPDATE clientes SET nombre = 'X';" {
		t.Fatalf("Cargar = %+v, %v", e, err)
	}
	if ids, err := Listar(dir); err != nil || len(ids) != 1 {
		t.Fatalf("Listar = %v, %v; un .sql no es un escenario", ids, err)
	}
	// El contenido se valida igual que un sql en línea.
	if err := os.WriteFile(sql, []byte("DROP DATABASE sisventas2019;"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Cargar(dir, "plataforma/humo"); err == nil || !strings.Contains(err.Error(), "solo datos") {
		t.Fatalf("error = %v", err)
	}
	for _, malo := range []string{"archivo: ../x.sql", "archivo: plataforma/../../x.sql", "archivo: plataforma/datos.sql, sql: SELECT 1"} {
		escribir(t, dir, "plataforma/humo", con(malo))
		if _, err := Cargar(dir, "plataforma/humo"); err == nil {
			t.Errorf("%s: se esperaba error", malo)
		}
	}
}
