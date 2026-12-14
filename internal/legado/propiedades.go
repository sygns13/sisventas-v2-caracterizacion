// Package legado lee, en tiempo de ejecución y sin copiarlos, los datos del legado que necesita el
// arnés (client id y secreto OAuth, credenciales del MySQL80 local). Nada de esto se escribe en disco
// ni en los archivos dorados (H-PLT-09, PLT-R5).
package legado

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// RutaPropiedadesSecurity es el application.properties de sisventas-security, relativo a la raíz legado.
const RutaPropiedadesSecurity = "Java-Backend/sisventas-security/src/main/resources/application.properties"

// Propiedades es el contenido clave=valor de un .properties de Java.
type Propiedades map[string]string

// ParsearPropiedades lee el formato .properties simple que usa el legado: `clave=valor` o `clave: valor`,
// comentarios con # o !, sin continuaciones de línea.
func ParsearPropiedades(r io.Reader) (Propiedades, error) {
	p := Propiedades{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "!") {
			continue
		}
		i := strings.IndexAny(l, "=:")
		if i < 0 {
			continue
		}
		p[strings.TrimSpace(l[:i])] = strings.TrimSpace(l[i+1:])
	}
	return p, sc.Err()
}

// Requerida devuelve el valor de una clave o un error que no incluye ningún valor.
func (p Propiedades) Requerida(clave string) (string, error) {
	v, ok := p[clave]
	if !ok || v == "" {
		return "", fmt.Errorf("falta la propiedad %q en el legado", clave)
	}
	return v, nil
}

// Cliente OAuth del legado (password grant) y credenciales del MySQL local que usa el legado.
type Cliente struct {
	ID      string
	Secreto string
}

// Datos es lo que el arnés lee del legado.
type Datos struct {
	Cliente      Cliente
	MySQLUsuario string
	MySQLClave   string
}

// Leer abre el application.properties de sisventas-security (solo lectura).
func Leer(raiz string) (Datos, error) {
	ruta := filepath.Join(raiz, filepath.FromSlash(RutaPropiedadesSecurity))
	f, err := os.Open(ruta) // #nosec G304 -- ruta fija bajo la raíz legado configurada
	if err != nil {
		return Datos{}, fmt.Errorf("abrir propiedades del legado: %w", err)
	}
	defer func() { _ = f.Close() }()
	p, err := ParsearPropiedades(f)
	if err != nil {
		return Datos{}, fmt.Errorf("leer %s: %w", ruta, err)
	}
	var d Datos
	for _, c := range []struct {
		clave string
		dst   *string
	}{
		{"security.jwt.client-id", &d.Cliente.ID},
		{"security.jwt.client-secret", &d.Cliente.Secreto},
		{"spring.datasource.username", &d.MySQLUsuario},
		{"spring.datasource.password", &d.MySQLClave},
	} {
		if *c.dst, err = p.Requerida(c.clave); err != nil {
			return Datos{}, err
		}
	}
	return d, nil
}
