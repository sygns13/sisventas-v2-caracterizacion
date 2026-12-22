// Package escenario define el formato de escenarios/<componente>/<nombre>.yaml (design §8).
package escenario

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Autenticación de un paso.
const (
	AuthUsuario = "usuario" // Bearer con el token del usuario de prueba (por defecto)
	AuthCliente = "cliente" // Basic con el client id/secreto del legado (p. ej. /oauth/token)
	AuthNinguna = "ninguna"
)

// ComponenteUI es la única carpeta con flujos de navegador (se monta en el contenedor playwright).
const ComponenteUI = "frontend"

// Escenario es una secuencia HTTP contra el gateway legado, con verificaciones SQL del estado resultante.
type Escenario struct {
	Nombre         string         `yaml:"nombre"`
	Descripcion    string         `yaml:"descripcion"`
	Referencias    []string       `yaml:"referencias"` // reglas / bugs del legado (backend.md, trazabilidad.md)
	DecisionV2     string         `yaml:"decision_v2"` // corregir o preservar, con referencia (EJECUCION.md §3.2)
	Preparacion    []Preparacion  `yaml:"preparacion"` // SQL de escritura sobre la copia legado-ref, tras restaurar
	UI             bool           `yaml:"ui"`          // flujo de Playwright: escenarios/<componente>/<nombre>.mjs (14-frontend T1)
	Pasos          []Paso         `yaml:"pasos"`
	Verificaciones []Verificacion `yaml:"verificaciones"`
	Normalizar     Normalizacion  `yaml:"normalizar"`

	ID string `yaml:"-"` // <componente>/<nombre>, desde la ruta del archivo
}

// Paso HTTP. Ruta, cabeceras, formulario y cuerpo admiten variables {{nombre}}.
type Paso struct {
	Nombre     string            `yaml:"nombre"`
	Metodo     string            `yaml:"metodo"`
	Ruta       string            `yaml:"ruta"`
	Auth       string            `yaml:"auth"`
	Cabeceras  map[string]string `yaml:"cabeceras"`
	Formulario map[string]string `yaml:"formulario"` // application/x-www-form-urlencoded
	Cuerpo     any               `yaml:"cuerpo"`     // JSON
	Estado     int               `yaml:"estado"`     // código HTTP esperado
	Capturar   map[string]string `yaml:"capturar"`   // variable: ruta con puntos en la respuesta JSON (a.b.0.c)
}

// Preparacion es SQL que el arnés ejecuta en el MySQL de legado-ref después de restaurar el snapshot y antes
// del token, para crear datos que el legado no permite crear por su API (p. ej. una segunda empresa).
// Nunca toca el MySQL80 del host. Admite las variables {{usuario_prueba}} y {{hash_clave_prueba}}
// (bcrypt de la clave de prueba).
type Preparacion struct {
	Nombre  string `yaml:"nombre"`
	SQL     string `yaml:"sql"`
	Archivo string `yaml:"archivo"` // en vez de sql: escenarios/<componente>/<nombre>.sql, compartido entre escenarios
}

// Verificacion es una consulta SQL de solo lectura sobre el MySQL legado-ref.
type Verificacion struct {
	Nombre string `yaml:"nombre"`
	SQL    string `yaml:"sql"`
}

// Normalizacion por escenario, además de la global (tokens).
type Normalizacion struct {
	Claves   map[string]string `yaml:"claves"`   // clave JSON (cualquier nivel) → reemplazo
	Patrones []Patron          `yaml:"patrones"` // regex sobre valores de texto → reemplazo
}

// Patron de reemplazo sobre valores de texto.
type Patron struct {
	Regex     string `yaml:"regex"`
	Reemplazo string `yaml:"reemplazo"`
}

var (
	reNombre = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	reSQL    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*/[a-z0-9][a-z0-9-]*\.sql$`)
	reVar    = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
	// Solo lectura: las verificaciones no deben cambiar el estado que verifican.
	reSoloLectura = regexp.MustCompile(`(?is)^\s*(select|show|with)\b`)
	// La preparación solo cambia datos de sisventas2019: sin cambiar de base, usuarios, permisos ni archivos.
	rePrepProhibido = regexp.MustCompile(`(?is)\b(use|grant|revoke|create\s+user|alter\s+user|drop\s+(database|schema)|create\s+(database|schema)|outfile|dumpfile|load\s+data|shutdown)\b`)
)

// Cargar lee y valida un escenario. dir es la carpeta escenarios/; id es <componente>/<nombre>.
func Cargar(dir, id string) (*Escenario, error) {
	if err := validarID(id); err != nil {
		return nil, err
	}
	ruta := filepath.Join(dir, filepath.FromSlash(id)+".yaml")
	b, err := os.ReadFile(ruta) // #nosec G304 -- escenarios del propio repo
	if err != nil {
		return nil, fmt.Errorf("leer escenario %s: %w", id, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var e Escenario
	if err := dec.Decode(&e); err != nil {
		return nil, fmt.Errorf("escenario %s: %w", id, err)
	}
	e.ID = id
	if err := e.leerArchivos(dir); err != nil {
		return nil, fmt.Errorf("escenario %s: %w", id, err)
	}
	if err := e.validar(); err != nil {
		return nil, fmt.Errorf("escenario %s: %w", id, err)
	}
	return &e, nil
}

// leerArchivos reemplaza `archivo` por su contenido en cada preparación, para validarlo como cualquier sql.
func (e *Escenario) leerArchivos(dir string) error {
	for i, p := range e.Preparacion {
		if p.Archivo == "" {
			continue
		}
		if p.SQL != "" {
			return fmt.Errorf("preparación %s: sql y archivo son excluyentes", p.Nombre)
		}
		if !reSQL.MatchString(p.Archivo) {
			return fmt.Errorf("preparación %s: archivo %q debe ser <componente>/<nombre>.sql", p.Nombre, p.Archivo)
		}
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p.Archivo))) // #nosec G304 -- ruta validada, del propio repo
		if err != nil {
			return fmt.Errorf("preparación %s: %w", p.Nombre, err)
		}
		e.Preparacion[i].SQL = string(b)
	}
	return nil
}

// Listar devuelve los ids de todos los escenarios bajo dir, ordenados.
func Listar(dir string) ([]string, error) {
	var ids []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".yaml" {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		ids = append(ids, strings.TrimSuffix(filepath.ToSlash(rel), ".yaml"))
		return nil
	})
	sort.Strings(ids)
	return ids, err
}

// Filtrar devuelve los ids que son (ui) o no son (!ui) flujos de navegador: necesitan servicios distintos.
func Filtrar(ids []string, ui bool) []string {
	var out []string
	for _, id := range ids {
		if strings.HasPrefix(id, ComponenteUI+"/") == ui {
			out = append(out, id)
		}
	}
	return out
}

// validarID evita rutas fuera de escenarios/ y golden/: <componente>/<nombre> en minúsculas.
func validarID(id string) error {
	partes := strings.Split(id, "/")
	if len(partes) != 2 || !reNombre.MatchString(partes[0]) || !reNombre.MatchString(partes[1]) {
		return fmt.Errorf("id de escenario %q: debe ser <componente>/<nombre> en minúsculas", id)
	}
	return nil
}

func (e *Escenario) validar() error {
	var errs []error
	partes := strings.Split(e.ID, "/")
	if e.Nombre != partes[len(partes)-1] {
		errs = append(errs, fmt.Errorf("nombre %q distinto del archivo", e.Nombre))
	}
	if len(e.Pasos) == 0 && !e.UI {
		errs = append(errs, errors.New("sin pasos"))
	}
	if e.UI != (partes[0] == ComponenteUI) {
		errs = append(errs, fmt.Errorf("ui: true es obligatorio en escenarios/%s y solo se admite ahí", ComponenteUI))
	}
	vistosPrep := map[string]bool{}
	for i, p := range e.Preparacion {
		if !reNombre.MatchString(p.Nombre) || vistosPrep[p.Nombre] {
			errs = append(errs, fmt.Errorf("preparación %d: nombre vacío, inválido o repetido", i+1))
		}
		vistosPrep[p.Nombre] = true
		if strings.TrimSpace(p.SQL) == "" {
			errs = append(errs, fmt.Errorf("preparación %s: sql vacío", p.Nombre))
		}
		if rePrepProhibido.MatchString(p.SQL) {
			errs = append(errs, fmt.Errorf("preparación %s: solo datos de la BD legado (sin USE, GRANT, usuarios, bases ni archivos)", p.Nombre))
		}
	}
	vistos := map[string]bool{}
	for i, p := range e.Pasos {
		pre := fmt.Sprintf("paso %d (%s)", i+1, p.Nombre)
		if !reNombre.MatchString(p.Nombre) || vistos[p.Nombre] {
			errs = append(errs, fmt.Errorf("%s: nombre vacío, inválido o repetido", pre))
		}
		vistos[p.Nombre] = true
		switch strings.ToUpper(p.Metodo) {
		case "GET", "POST", "PUT", "DELETE", "PATCH":
		default:
			errs = append(errs, fmt.Errorf("%s: método %q no soportado", pre, p.Metodo))
		}
		if !strings.HasPrefix(p.Ruta, "/api/") {
			errs = append(errs, fmt.Errorf("%s: la ruta debe empezar con /api/", pre))
		}
		switch p.Auth {
		case "", AuthUsuario, AuthCliente, AuthNinguna:
		default:
			errs = append(errs, fmt.Errorf("%s: auth %q inválido", pre, p.Auth))
		}
		if p.Formulario != nil && p.Cuerpo != nil {
			errs = append(errs, fmt.Errorf("%s: formulario y cuerpo son excluyentes", pre))
		}
		if p.Estado < 100 || p.Estado > 599 {
			errs = append(errs, fmt.Errorf("%s: falta el estado HTTP esperado", pre))
		}
		for v := range p.Capturar {
			if !reVar.MatchString(v) {
				errs = append(errs, fmt.Errorf("%s: variable %q inválida", pre, v))
			}
		}
	}
	for i, v := range e.Verificaciones {
		if !reNombre.MatchString(v.Nombre) {
			errs = append(errs, fmt.Errorf("verificación %d: nombre inválido", i+1))
		}
		if !reSoloLectura.MatchString(v.SQL) || strings.Contains(strings.TrimRight(strings.TrimSpace(v.SQL), ";"), ";") {
			errs = append(errs, fmt.Errorf("verificación %s: solo una sentencia SELECT/SHOW/WITH", v.Nombre))
		}
	}
	for _, p := range e.Normalizar.Patrones {
		if _, err := regexp.Compile(p.Regex); err != nil {
			errs = append(errs, fmt.Errorf("patrón %q: %w", p.Regex, err))
		}
	}
	return errors.Join(errs...)
}
