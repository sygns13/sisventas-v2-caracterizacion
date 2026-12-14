package legadoref

import "testing"

func TestParsearBatch(t *testing.T) {
	filas := ParsearBatch("id\tnombre\tnota\n1\tSIN MARCA\tNULL\n2\ta\\tb\\nc\\\\d\t\n")
	if len(filas) != 2 {
		t.Fatalf("filas = %d", len(filas))
	}
	if *filas[0]["id"] != "1" || *filas[0]["nombre"] != "SIN MARCA" || filas[0]["nota"] != nil {
		t.Fatalf("fila 1 = %v", filas[0])
	}
	if *filas[1]["nombre"] != "a\tb\nc\\d" || *filas[1]["nota"] != "" {
		t.Fatalf("fila 2: nombre=%q nota=%q", *filas[1]["nombre"], *filas[1]["nota"])
	}
	if got := ParsearBatch(""); len(got) != 0 {
		t.Fatalf("vacío = %v", got)
	}
	if got := ParsearBatch("total\n"); len(got) != 0 {
		t.Fatalf("solo cabecera = %v", got)
	}
}
