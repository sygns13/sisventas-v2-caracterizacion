// Package dorado serializa el resultado de un escenario y lo compara con golden/<id>.json.
package dorado

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Resultado de un escenario, ya normalizado.
type Resultado struct {
	Escenario      string                 `json:"escenario"`
	UI             any                    `json:"ui,omitempty"` // lo que registró el flujo de Playwright
	Pasos          []Paso                 `json:"pasos,omitempty"`
	Verificaciones []VerificacionResuelta `json:"verificaciones,omitempty"`
}

// Paso registrado: solo la respuesta (las peticiones pueden llevar credenciales y no se guardan).
type Paso struct {
	Nombre string `json:"nombre"`
	Metodo string `json:"metodo"`
	Ruta   string `json:"ruta"`
	Estado int    `json:"estado"`
	Cuerpo any    `json:"cuerpo"`
}

// VerificacionResuelta guarda las filas de una consulta SQL (valores como texto, NULL como null).
type VerificacionResuelta struct {
	Nombre string               `json:"nombre"`
	Filas  []map[string]*string `json:"filas"`
}

// Serializar produce JSON estable: claves ordenadas, sangría de 2 espacios, LF y salto final,
// sin escapar <, > y & (los marcadores <TOKEN> quedan legibles).
func Serializar(r Resultado) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ErrSecreto: el resultado contiene un valor sensible conocido.
var ErrSecreto = errors.New("el resultado contiene un secreto: revise la normalización")

// SinSecretos falla si alguno de los valores sensibles (no vacíos, de 4+ caracteres) aparece en b.
// El error no incluye el valor.
func SinSecretos(b []byte, sensibles ...string) error {
	for i, s := range sensibles {
		if len(s) >= 4 && bytes.Contains(b, []byte(s)) {
			return fmt.Errorf("%w (valor sensible #%d)", ErrSecreto, i+1)
		}
	}
	return nil
}

// Ruta del dorado de un escenario.
func Ruta(dirGolden, id string) string {
	return filepath.Join(dirGolden, filepath.FromSlash(id)+".json")
}

// Comparar compara con el dorado. Si no existe o actualizar es true, lo escribe y devuelve
// (true, "", nil). Si difiere devuelve (false, diff, nil).
func Comparar(ruta string, actual []byte, actualizar bool) (escrito bool, diff string, err error) {
	previo, err := os.ReadFile(ruta) // #nosec G304 -- golden del propio repo
	switch {
	case err == nil && !actualizar:
		if bytes.Equal(previo, actual) {
			return false, "", nil
		}
		return false, Diff(string(previo), string(actual)), nil
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return false, "", err
	}
	if err := os.MkdirAll(filepath.Dir(ruta), 0o750); err != nil {
		return false, "", err
	}
	return true, "", os.WriteFile(ruta, actual, 0o600)
}

// Diff de líneas (LCS) en formato tipo unificado, sin contexto: suficiente para dorados de cientos de líneas.
func Diff(a, b string) string {
	la, lb := strings.Split(a, "\n"), strings.Split(b, "\n")
	n, m := len(la), len(lb)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if la[i] == lb[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var sb strings.Builder
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && la[i] == lb[j]:
			i++
			j++
		case j < m && (i == n || lcs[i][j+1] >= lcs[i+1][j]):
			fmt.Fprintf(&sb, "+%5d %s\n", j+1, lb[j])
			j++
		default:
			fmt.Fprintf(&sb, "-%5d %s\n", i+1, la[i])
			i++
		}
	}
	return sb.String()
}
