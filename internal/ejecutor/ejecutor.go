// Package ejecutor corre un escenario contra el legado (approval testing, ADR-016):
// restaurar snapshot → token → pasos HTTP → verificaciones SQL → normalizar → dorado.
package ejecutor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/sygns13/sisventas-v2-caracterizacion/internal/documento"
	"github.com/sygns13/sisventas-v2-caracterizacion/internal/dorado"
	"github.com/sygns13/sisventas-v2-caracterizacion/internal/escenario"
	"github.com/sygns13/sisventas-v2-caracterizacion/internal/legado"
	"github.com/sygns13/sisventas-v2-caracterizacion/internal/normalizar"
)

// BD es lo que el ejecutor necesita del MySQL legado-ref.
type BD interface {
	Restaurar(ctx context.Context, usuario, clave string) error
	Preparar(ctx context.Context, sql string) error
	Consultar(ctx context.Context, sql string) ([]map[string]*string, error)
}

// Documentos convierte a texto los PDF que devuelve el legado (los XLSX se leen en proceso).
type Documentos interface {
	TextoPDF(ctx context.Context, pdf []byte) (string, error)
}

// Navegador corre el flujo de Playwright de un escenario `ui` y devuelve lo que registró (JSON).
type Navegador interface {
	Flujo(ctx context.Context, nombre, usuario, clave string) ([]byte, error)
}

// Ejecutor de escenarios.
type Ejecutor struct {
	Navegador     Navegador  // nil: un escenario `ui` es un error
	Documentos    Documentos // nil: un PDF es un error
	URLBase       string
	Cliente       legado.Cliente
	UsuarioPrueba string
	ClavePrueba   string
	BD            BD
	HTTP          *http.Client
	TimeoutPaso   time.Duration // deadline de cada petición (ADR-007)
	Reintentos    int           // intentos del token mientras el gateway termina de arrancar
	Espera        time.Duration
}

// Salida de un escenario: el resultado serializado y los valores que nunca deben aparecer en él.
type Salida struct {
	JSON      []byte
	Sensibles []string
}

// Correr ejecuta el escenario y devuelve el resultado serializado (aún sin comparar).
func (x *Ejecutor) Correr(ctx context.Context, e *escenario.Escenario) (Salida, error) {
	reglas, err := reglasDe(e.Normalizar)
	if err != nil {
		return Salida{}, err
	}
	if err := x.BD.Restaurar(ctx, x.UsuarioPrueba, x.ClavePrueba); err != nil {
		return Salida{}, err
	}
	sensibles := []string{x.Cliente.Secreto, x.ClavePrueba}
	if len(e.Preparacion) > 0 {
		hash, err := x.preparar(ctx, e.Preparacion)
		if err != nil {
			return Salida{}, err
		}
		sensibles = append(sensibles, hash)
	}

	vars := map[string]string{"usuario_prueba": x.UsuarioPrueba, "clave_prueba": x.ClavePrueba}
	var token string
	if necesitaToken(e) {
		if token, err = x.Token(ctx); err != nil {
			return Salida{}, err
		}
		sensibles = append(sensibles, token)
	}

	res := dorado.Resultado{Escenario: e.ID}
	if e.UI {
		if res.UI, err = x.flujo(ctx, e, reglas); err != nil {
			return Salida{}, err
		}
	}
	for _, p := range e.Pasos {
		estado, cuerpo, err := x.paso(ctx, p, vars, token)
		if err != nil {
			return Salida{}, fmt.Errorf("paso %s: %w", p.Nombre, err)
		}
		crudo := normalizar.Crudo(cuerpo) // sin normalizar: para capturar ids y tokens reales
		if t, ok := buscarToken(crudo); ok {
			sensibles = append(sensibles, t...)
		}
		norm, err := x.normalizado(ctx, reglas, cuerpo)
		if err != nil {
			return Salida{}, fmt.Errorf("paso %s: %w", p.Nombre, err)
		}
		if estado != p.Estado {
			return Salida{}, fmt.Errorf("paso %s: estado %d, se esperaba %d; cuerpo: %s", p.Nombre, estado, p.Estado, resumen(norm))
		}
		for v, ruta := range p.Capturar {
			val, ok := extraer(crudo, ruta)
			if !ok {
				return Salida{}, fmt.Errorf("paso %s: no se pudo capturar %s (%s)", p.Nombre, v, ruta)
			}
			vars[v] = val
		}
		res.Pasos = append(res.Pasos, dorado.Paso{
			Nombre: p.Nombre, Metodo: strings.ToUpper(p.Metodo), Ruta: p.Ruta, Estado: estado, Cuerpo: norm,
		})
	}
	for _, v := range e.Verificaciones {
		filas, err := x.BD.Consultar(ctx, v.SQL)
		if err != nil {
			return Salida{}, fmt.Errorf("verificación %s: %w", v.Nombre, err)
		}
		res.Verificaciones = append(res.Verificaciones, dorado.VerificacionResuelta{Nombre: v.Nombre, Filas: normalizarFilas(reglas, filas)})
	}
	b, err := dorado.Serializar(res)
	if err != nil {
		return Salida{}, err
	}
	if err := dorado.SinSecretos(b, sensibles...); err != nil {
		return Salida{}, fmt.Errorf("escenario %s: %w", e.ID, err)
	}
	return Salida{JSON: b, Sensibles: sensibles}, nil
}

// flujo corre el escenario en el navegador, con el legado ya restaurado y preparado.
func (x *Ejecutor) flujo(ctx context.Context, e *escenario.Escenario, r normalizar.Reglas) (any, error) {
	if x.Navegador == nil {
		return nil, errors.New("escenario ui sin navegador")
	}
	// El primer token por el gateway espera a que Zuul y security terminen de arrancar.
	if _, err := x.Token(ctx); err != nil {
		return nil, err
	}
	b, err := x.Navegador.Flujo(ctx, e.Nombre, x.UsuarioPrueba, x.ClavePrueba)
	if err != nil {
		return nil, fmt.Errorf("flujo %s: %w", e.Nombre, err)
	}
	if !json.Valid(b) {
		return nil, fmt.Errorf("flujo %s: la salida no es JSON", e.Nombre)
	}
	return r.Cuerpo(b), nil
}

// normalizado devuelve el cuerpo para el dorado. Los PDF se guardan como texto y los XLSX como CSV: los
// binarios llevan fecha de creación e ids que cambian en cada petición.
func (x *Ejecutor) normalizado(ctx context.Context, r normalizar.Reglas, cuerpo []byte) (any, error) {
	switch {
	case documento.EsPDF(cuerpo):
		if x.Documentos == nil {
			return nil, errors.New("respuesta PDF sin conversor a texto")
		}
		t, err := x.Documentos.TextoPDF(ctx, cuerpo)
		if err != nil {
			return nil, err
		}
		return r.Valor(map[string]any{"formato": "pdf", "texto": documento.Lineas(t)}), nil
	case documento.EsXLSX(cuerpo):
		hojas, err := documento.CSV(cuerpo)
		if err != nil {
			return nil, err
		}
		return r.Valor(map[string]any{"formato": "xlsx", "hojas": hojas}), nil
	default:
		return r.Cuerpo(cuerpo), nil
	}
}

// preparar ejecuta la preparación del escenario sobre la copia restaurada. Devuelve el hash usado
// para {{hash_clave_prueba}}, que tampoco debe aparecer en el dorado.
func (x *Ejecutor) preparar(ctx context.Context, prep []escenario.Preparacion) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(x.ClavePrueba), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	vars := map[string]string{"usuario_prueba": x.UsuarioPrueba, "hash_clave_prueba": string(h)}
	for _, p := range prep {
		sql, err := interpolar(p.SQL, vars)
		if err != nil {
			return "", fmt.Errorf("preparación %s: %w", p.Nombre, err)
		}
		if err := x.BD.Preparar(ctx, sql); err != nil {
			return "", fmt.Errorf("preparación %s: %w", p.Nombre, err)
		}
	}
	return string(h), nil
}

func necesitaToken(e *escenario.Escenario) bool {
	for _, p := range e.Pasos {
		if p.Auth == "" || p.Auth == escenario.AuthUsuario {
			return true
		}
	}
	return false
}

// Token obtiene un access token del legado (password grant por el gateway), con reintentos acotados
// mientras Zuul y security terminan de arrancar.
func (x *Ejecutor) Token(ctx context.Context) (string, error) {
	form := url.Values{"grant_type": {"password"}, "username": {x.UsuarioPrueba}, "password": {x.ClavePrueba}}
	var ultimo error
	for i := 0; i < max(1, x.Reintentos); i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(x.Espera):
			}
		}
		estado, cuerpo, err := x.enviar(ctx, http.MethodPost, "/api/security/oauth/token",
			strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", escenario.AuthCliente, "", nil)
		if err != nil {
			ultimo = err
			continue
		}
		if estado != http.StatusOK {
			ultimo = fmt.Errorf("token: estado %d: %s", estado, resumen(normalizar.Reglas{}.Cuerpo(cuerpo)))
			if estado < 500 {
				return "", ultimo // 4xx: credenciales o cliente inválidos; reintentar no sirve
			}
			continue
		}
		var r struct {
			AccessToken string `json:"access_token"`
		}
		if err := json.Unmarshal(cuerpo, &r); err != nil || r.AccessToken == "" {
			return "", errors.New("token: respuesta sin access_token")
		}
		return r.AccessToken, nil
	}
	return "", fmt.Errorf("token tras %d intentos (¿`task legado:up`?): %w", x.Reintentos, ultimo)
}

func (x *Ejecutor) paso(ctx context.Context, p escenario.Paso, vars map[string]string, token string) (int, []byte, error) {
	ruta, err := interpolar(p.Ruta, vars)
	if err != nil {
		return 0, nil, err
	}
	var body io.Reader
	tipo := ""
	switch {
	case p.Formulario != nil:
		f := url.Values{}
		for k, v := range p.Formulario {
			if v, err = interpolar(v, vars); err != nil {
				return 0, nil, err
			}
			f.Set(k, v)
		}
		body, tipo = strings.NewReader(f.Encode()), "application/x-www-form-urlencoded"
	case p.Cuerpo != nil:
		c, err := interpolarValor(p.Cuerpo, vars)
		if err != nil {
			return 0, nil, err
		}
		b, err := json.Marshal(c)
		if err != nil {
			return 0, nil, err
		}
		body, tipo = bytes.NewReader(b), "application/json"
	}
	cab := map[string]string{}
	for k, v := range p.Cabeceras {
		if cab[k], err = interpolar(v, vars); err != nil {
			return 0, nil, err
		}
	}
	return x.enviar(ctx, strings.ToUpper(p.Metodo), ruta, body, tipo, p.Auth, token, cab)
}

func (x *Ejecutor) enviar(ctx context.Context, metodo, ruta string, body io.Reader, tipo, auth, token string, cab map[string]string) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, x.TimeoutPaso)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, metodo, x.URLBase+ruta, body)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	if tipo != "" {
		req.Header.Set("Content-Type", tipo)
	}
	for k, v := range cab {
		req.Header.Set(k, v)
	}
	switch auth {
	case "", escenario.AuthUsuario:
		req.Header.Set("Authorization", "Bearer "+token)
	case escenario.AuthCliente:
		req.SetBasicAuth(x.Cliente.ID, x.Cliente.Secreto)
	}
	resp, err := x.HTTP.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("%s %s: %w", metodo, ruta, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	return resp.StatusCode, b, err
}

var reVariable = regexp.MustCompile(`\{\{\s*([a-z_][a-z0-9_]*)\s*\}\}`)

func interpolar(s string, vars map[string]string) (string, error) {
	var falta string
	out := reVariable.ReplaceAllStringFunc(s, func(m string) string {
		k := reVariable.FindStringSubmatch(m)[1]
		v, ok := vars[k]
		if !ok && falta == "" {
			falta = k
		}
		return v
	})
	if falta != "" {
		return "", fmt.Errorf("variable {{%s}} no definida", falta)
	}
	return out, nil
}

func interpolarValor(v any, vars map[string]string) (any, error) {
	switch x := v.(type) {
	case string:
		return interpolar(x, vars)
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			r, err := interpolarValor(val, vars)
			if err != nil {
				return nil, err
			}
			out[k] = r
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			r, err := interpolarValor(val, vars)
			if err != nil {
				return nil, err
			}
			out[i] = r
		}
		return out, nil
	default:
		return v, nil
	}
}

// extraer sigue una ruta con puntos (a.b.0.c) en un JSON decodificado y devuelve el valor como texto.
func extraer(v any, ruta string) (string, bool) {
	for parte := range strings.SplitSeq(ruta, ".") {
		switch x := v.(type) {
		case map[string]any:
			var ok bool
			if v, ok = x[parte]; !ok {
				return "", false
			}
		case []any:
			i, err := strconv.Atoi(parte)
			if err != nil || i < 0 || i >= len(x) {
				return "", false
			}
			v = x[i]
		default:
			return "", false
		}
	}
	switch x := v.(type) {
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	case bool:
		return strconv.FormatBool(x), true
	default:
		return "", false
	}
}

// buscarToken recoge los tokens que devuelva un paso (p. ej. /oauth/token) para la guarda de secretos.
func buscarToken(v any) ([]string, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	var out []string
	for _, k := range []string{"access_token", "refresh_token"} {
		if s, ok := m[k].(string); ok && s != normalizar.Token {
			out = append(out, s)
		}
	}
	return out, len(out) > 0
}

func normalizarFilas(r normalizar.Reglas, filas []map[string]*string) []map[string]*string {
	for _, f := range filas {
		for k, v := range f {
			if v == nil {
				continue
			}
			if rep, ok := r.Claves[k]; ok {
				f[k] = &rep
				continue
			}
			s, _ := r.Valor(*v).(string)
			f[k] = &s
		}
	}
	return filas
}

func reglasDe(n escenario.Normalizacion) (normalizar.Reglas, error) {
	r := normalizar.Reglas{Claves: n.Claves}
	for _, p := range n.Patrones {
		re, err := regexp.Compile(p.Regex)
		if err != nil {
			return r, err
		}
		r.Patrones = append(r.Patrones, normalizar.Patron{Re: re, Reemplazo: p.Reemplazo})
	}
	return r, nil
}

func resumen(v any) string {
	b, _ := json.Marshal(v)
	if len(b) > 300 {
		return string(b[:300]) + "…"
	}
	return string(b)
}
