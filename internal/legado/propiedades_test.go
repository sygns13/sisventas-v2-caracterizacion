package legado

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParsearPropiedades(t *testing.T) {
	p, err := ParsearPropiedades(strings.NewReader(`
# comentario
! otro
a.b=uno
c.d : dos
url=jdbc:mysql://x/y?a=1&b=2
sin-separador
`))
	if err != nil {
		t.Fatal(err)
	}
	casos := map[string]string{"a.b": "uno", "c.d": "dos", "url": "jdbc:mysql://x/y?a=1&b=2"}
	for k, want := range casos {
		if p[k] != want {
			t.Errorf("%s = %q, se esperaba %q", k, p[k], want)
		}
	}
	if len(p) != 3 {
		t.Errorf("se esperaban 3 claves, hay %d", len(p))
	}
}

func TestRequeridaNoFiltraValores(t *testing.T) {
	p := Propiedades{"x": ""}
	_, err := p.Requerida("x")
	if err == nil || !strings.Contains(err.Error(), `"x"`) {
		t.Fatalf("error inesperado: %v", err)
	}
}

func TestLeer(t *testing.T) {
	raiz := t.TempDir()
	ruta := filepath.Join(raiz, filepath.FromSlash(RutaPropiedadesSecurity))
	if err := os.MkdirAll(filepath.Dir(ruta), 0o750); err != nil {
		t.Fatal(err)
	}
	contenido := "security.jwt.client-id=cli\nsecurity.jwt.client-secret=sec\nspring.datasource.username=u\nspring.datasource.password=p\n"
	if err := os.WriteFile(ruta, []byte(contenido), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := Leer(raiz)
	if err != nil {
		t.Fatal(err)
	}
	if d.Cliente.ID != "cli" || d.Cliente.Secreto != "sec" || d.MySQLUsuario != "u" || d.MySQLClave != "p" {
		t.Fatalf("datos inesperados: %+v", d)
	}

	if err := os.WriteFile(ruta, []byte("security.jwt.client-id=cli\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Leer(raiz); err == nil {
		t.Fatal("se esperaba error por propiedades faltantes")
	}
}
