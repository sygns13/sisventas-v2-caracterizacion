// Package documento convierte los archivos que exporta el legado (XLSX y PDF) en texto comparable para los
// dorados (12-reportes T1): del XLSX, un CSV por hoja; del PDF, las líneas que da pdftotext.
package documento

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// maxParte acota cada archivo del XLSX descomprimido.
const maxParte = 64 << 20

// EsPDF indica si b empieza con la firma de un PDF.
func EsPDF(b []byte) bool { return bytes.HasPrefix(b, []byte("%PDF-")) }

// EsXLSX indica si b empieza con la firma de un ZIP (lo único así que devuelve el legado es XLSX).
func EsXLSX(b []byte) bool { return bytes.HasPrefix(b, []byte("PK\x03\x04")) }

var reEspacios = regexp.MustCompile(`[ \t\x{00a0}]{2,}`)

// Lineas del texto de un PDF: sin líneas vacías ni saltos de página, y con los espacios de relleno entre
// columnas reducidos a dos (el ancho depende de la fuente).
func Lineas(texto string) []any {
	out := []any{}
	for l := range strings.SplitSeq(strings.ReplaceAll(texto, "\f", "\n"), "\n") {
		if l = strings.TrimSpace(reEspacios.ReplaceAllString(l, "  ")); l != "" {
			out = append(out, l)
		}
	}
	return out
}

type texto struct {
	T  string `xml:"t"`
	Rs []struct {
		T string `xml:"t"`
	} `xml:"r"`
}

func (t texto) valor() string {
	s := t.T
	for _, r := range t.Rs {
		s += r.T
	}
	return s
}

type hojaXML struct {
	Filas []struct {
		Celdas []struct {
			Ref  string `xml:"r,attr"`
			Tipo string `xml:"t,attr"`
			V    string `xml:"v"`
			Is   texto  `xml:"is"`
		} `xml:"c"`
	} `xml:"sheetData>row"`
}

// CSV devuelve [{nombre, filas}] por hoja, en el orden del libro. Cada fila es una línea CSV. Se omiten las
// filas y columnas vacías: Jasper las usa como separación visual.
func CSV(b []byte) ([]any, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("xlsx: %w", err)
	}
	var libro struct {
		Hojas []struct {
			Nombre string `xml:"name,attr"`
			RID    string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := leer(z, "xl/workbook.xml", &libro); err != nil {
		return nil, err
	}
	var rels struct {
		R []struct {
			ID      string `xml:"Id,attr"`
			Destino string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := leer(z, "xl/_rels/workbook.xml.rels", &rels); err != nil {
		return nil, err
	}
	destinos := map[string]string{}
	for _, r := range rels.R {
		d := strings.TrimPrefix(r.Destino, "/xl/")
		destinos[r.ID] = path.Join("xl", d)
	}
	var sst struct {
		Si []texto `xml:"si"`
	}
	if err := leer(z, "xl/sharedStrings.xml", &sst); err != nil && !errors.Is(err, errNoExiste) {
		return nil, err
	}
	out := []any{}
	for _, h := range libro.Hojas {
		var x hojaXML
		if err := leer(z, destinos[h.RID], &x); err != nil {
			return nil, fmt.Errorf("hoja %q: %w", h.Nombre, err)
		}
		filas, err := filasCSV(x, sst.Si)
		if err != nil {
			return nil, fmt.Errorf("hoja %q: %w", h.Nombre, err)
		}
		out = append(out, map[string]any{"nombre": h.Nombre, "filas": filas})
	}
	return out, nil
}

func filasCSV(x hojaXML, sst []texto) ([]any, error) {
	var tabla []map[int]string
	usadas := map[int]bool{}
	ultima := -1
	for _, f := range x.Filas {
		fila := map[int]string{}
		for i, c := range f.Celdas {
			col := i
			if c.Ref != "" {
				var err error
				if col, err = columna(c.Ref); err != nil {
					return nil, err
				}
			}
			v := c.V
			switch c.Tipo {
			case "s":
				n, err := strconv.Atoi(c.V)
				if err != nil || n < 0 || n >= len(sst) {
					return nil, fmt.Errorf("celda %s: cadena compartida %q inválida", c.Ref, c.V)
				}
				v = sst[n].valor()
			case "inlineStr":
				v = c.Is.valor()
			}
			if v = strings.TrimSpace(v); v != "" {
				fila[col] = v
				usadas[col] = true
				ultima = max(ultima, col)
			}
		}
		if len(fila) > 0 {
			tabla = append(tabla, fila)
		}
	}
	out := []any{}
	for _, fila := range tabla {
		var vals []string
		for col := 0; col <= ultima; col++ {
			if usadas[col] {
				vals = append(vals, fila[col])
			}
		}
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		if err := w.Write(vals); err != nil {
			return nil, err
		}
		w.Flush()
		out = append(out, strings.TrimSuffix(buf.String(), "\n"))
	}
	return out, nil
}

// columna de una referencia A1 (A → 0, AB → 27).
func columna(ref string) (int, error) {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		n = n*26 + int(r-'A') + 1
	}
	if n == 0 || n > 16384 {
		return 0, fmt.Errorf("referencia de celda %q inválida", ref)
	}
	return n - 1, nil
}

var errNoExiste = errors.New("no existe en el xlsx")

func leer(z *zip.Reader, nombre string, v any) error {
	for _, f := range z.File {
		if f.Name != nombre {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return fmt.Errorf("%s: %w", nombre, err)
		}
		defer func() { _ = r.Close() }()
		if err := xml.NewDecoder(io.LimitReader(r, maxParte)).Decode(v); err != nil {
			return fmt.Errorf("%s: %w", nombre, err)
		}
		return nil
	}
	return fmt.Errorf("%s: %w", nombre, errNoExiste)
}
