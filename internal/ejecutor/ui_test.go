package ejecutor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sygns13/sisventas-v2-caracterizacion/internal/dorado"
	"github.com/sygns13/sisventas-v2-caracterizacion/internal/escenario"
)

type navegadorFalso struct {
	bd     *bdFalsa
	salida string
}

func (n navegadorFalso) Flujo(_ context.Context, nombre, usuario, clave string) ([]byte, error) {
	if n.bd.restauraciones == 0 || len(n.bd.preparaciones) == 0 {
		return nil, errors.New("el flujo corrió antes de restaurar y preparar")
	}
	if nombre != "login" || usuario != "admin2" || clave != "clave-prueba" {
		return nil, errors.New("argumentos inesperados")
	}
	return []byte(n.salida), nil
}

func TestCorrerUI(t *testing.T) {
	bd := &bdFalsa{}
	x := nuevo(legadoFalso(t, false), bd)
	e := &escenario.Escenario{
		ID: "frontend/login", Nombre: "login", UI: true,
		Preparacion:    []escenario.Preparacion{{Nombre: "p", SQL: "UPDATE configs SET valor='1'"}},
		Verificaciones: []escenario.Verificacion{{Nombre: "total", SQL: "SELECT 1"}},
	}
	if _, err := x.Correr(context.Background(), e); err == nil || !strings.Contains(err.Error(), "sin navegador") {
		t.Fatalf("error = %v", err)
	}

	x.Navegador = navegadorFalso{bd, `[{"paso":"salir","peticiones":[{"ruta":"/tokens/anular/` + tokenFalso + `"}]}]`}
	sal, err := x.Correr(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"/tokens/anular/<TOKEN>"`, `"total": "8"`} {
		if !strings.Contains(string(sal.JSON), want) {
			t.Errorf("falta %s en:\n%s", want, sal.JSON)
		}
	}

	x.Navegador = navegadorFalso{bd, `[{"observado":"clave-prueba"}]`}
	if _, err := x.Correr(context.Background(), e); !errors.Is(err, dorado.ErrSecreto) {
		t.Fatalf("error = %v; se esperaba ErrSecreto en el registro del flujo", err)
	}
	x.Navegador = navegadorFalso{bd, `no es json`}
	if _, err := x.Correr(context.Background(), e); err == nil {
		t.Fatal("una salida que no es JSON debe fallar")
	}
}
