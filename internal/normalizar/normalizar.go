// Package normalizar quita de las respuestas lo que cambia entre ejecuciones o no debe guardarse
// (tokens, fechas generadas, ids nuevos), para que el archivo dorado sea estable y sin secretos.
package normalizar

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// Token reemplaza cualquier token (H-PLT-09: los dorados no llevan secretos).
const Token = "<TOKEN>"

// clavesToken se reemplazan siempre, a cualquier nivel (respuesta OAuth2 del legado).
var clavesToken = map[string]bool{
	"access_token":  true,
	"refresh_token": true,
	"id_token":      true,
	"jti":           true,
}

// JWT compacto (header.payload.firma) con header JSON en base64url ("eyJ…").
var reJWT = regexp.MustCompile(`eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`)

// Reglas de un escenario.
type Reglas struct {
	Claves   map[string]string // clave → reemplazo
	Patrones []Patron
}

// Patron compilado.
type Patron struct {
	Re        *regexp.Regexp
	Reemplazo string
}

// Cuerpo decodifica un cuerpo HTTP: si es JSON devuelve el valor normalizado; si no, el texto normalizado.
// Vacío → nil.
func (r Reglas) Cuerpo(b []byte) any {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber() // conserva los números tal cual (sin pasar por float64)
	var v any
	if err := dec.Decode(&v); err == nil && !dec.More() {
		return r.Valor(v)
	}
	return r.texto(string(b))
}

// Crudo decodifica un cuerpo HTTP sin normalizar nada (ni los tokens): solo para capturar variables y
// detectar secretos; nunca va al dorado. Si no es JSON devuelve el texto; vacío → nil.
func Crudo(b []byte) any {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err == nil && !dec.More() {
		return v
	}
	return string(b)
}

// Valor normaliza un valor JSON ya decodificado (map[string]any, []any, string, json.Number, bool, nil).
func (r Reglas) Valor(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			switch {
			case clavesToken[strings.ToLower(k)] && val != nil:
				out[k] = Token
			case r.tieneClave(k) && val != nil:
				out[k] = r.Claves[k]
			default:
				out[k] = r.Valor(val)
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = r.Valor(val)
		}
		return out
	case string:
		return r.texto(x)
	default:
		return v
	}
}

func (r Reglas) tieneClave(k string) bool {
	_, ok := r.Claves[k]
	return ok
}

func (r Reglas) texto(s string) string {
	s = reJWT.ReplaceAllString(s, Token)
	for _, p := range r.Patrones {
		s = p.Re.ReplaceAllString(s, p.Reemplazo)
	}
	return s
}
