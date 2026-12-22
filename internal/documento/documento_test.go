package documento

import (
	"archive/zip"
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func xlsx(t *testing.T, partes map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for n, c := range partes {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(c)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const (
	libro = `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Ventas" sheetId="1" r:id="rId1"/></sheets></workbook>`
	rels  = `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`
)

func TestCSV(t *testing.T) {
	b := xlsx(t, map[string]string{
		"xl/workbook.xml":            libro,
		"xl/_rels/workbook.xml.rels": rels,
		"xl/sharedStrings.xml":       `<sst><si><t>compartida</t></si><si><r><t>en </t></r><r><t>partes</t></r></si></sst>`,
		// B está vacía en todas las filas y la fila 2 entera: se omiten. C1 vacía sí se conserva.
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData>
			<row r="1"><c r="A1" t="inlineStr"><is><t>Total, S/</t></is></c><c r="B1" s="1"/></row>
			<row r="2"><c r="A2"/></row>
			<row r="3"><c r="A3" t="s"><v>1</v></c><c r="C3" t="n"><v>12.50</v></c><c r="AB3" t="s"><v>0</v></c></row>
		</sheetData></worksheet>`,
	})
	if !EsXLSX(b) || EsPDF(b) {
		t.Fatal("firma de XLSX no reconocida")
	}
	got, err := CSV(b)
	if err != nil {
		t.Fatal(err)
	}
	want := []any{map[string]any{"nombre": "Ventas", "filas": []any{`"Total, S/",,`, "en partes,12.50,compartida"}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CSV = %#v", got)
	}
}

func TestCSVErrores(t *testing.T) {
	casos := map[string]struct {
		b    []byte
		want string
	}{
		"no-zip":    {[]byte("PK\x03\x04basura"), "xlsx"},
		"sin-libro": {xlsx(t, map[string]string{"x": "y"}), "xl/workbook.xml"},
		"sin-hoja":  {xlsx(t, map[string]string{"xl/workbook.xml": libro, "xl/_rels/workbook.xml.rels": rels}), `hoja "Ventas"`},
		"cadena-invalida": {xlsx(t, map[string]string{"xl/workbook.xml": libro, "xl/_rels/workbook.xml.rels": rels,
			"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row><c r="A1" t="s"><v>3</v></c></row></sheetData></worksheet>`}), "cadena compartida"},
	}
	for n, c := range casos {
		if _, err := CSV(c.b); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error = %v; se esperaba %q", n, err, c.want)
		}
	}
}

func TestLineas(t *testing.T) {
	got := Lineas("  Reporte de Marcas\n\n   Nro      Marca  \r\n1  X Y\n\f")
	want := []any{"Reporte de Marcas", "Nro  Marca", "1  X Y"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Lineas = %#v", got)
	}
}
