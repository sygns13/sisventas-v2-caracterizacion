package ejecutor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sygns13/sisventas-v2-caracterizacion/internal/dorado"
	"github.com/sygns13/sisventas-v2-caracterizacion/internal/escenario"
	"github.com/sygns13/sisventas-v2-caracterizacion/internal/legado"
)

type bdFalsa struct {
	restauraciones int
	sqls           []string
	preparaciones  []string
}

func (b *bdFalsa) Preparar(_ context.Context, sql string) error {
	if b.restauraciones == 0 {
		return errors.New("preparar antes de restaurar")
	}
	b.preparaciones = append(b.preparaciones, sql)
	return nil
}

func (b *bdFalsa) Restaurar(context.Context, string, string) error {
	b.restauraciones++
	return nil
}

func (b *bdFalsa) Consultar(_ context.Context, sql string) ([]map[string]*string, error) {
	b.sqls = append(b.sqls, sql)
	v := "8"
	return []map[string]*string{{"total": &v}}, nil
}

const tokenFalso = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.firma" // gitleaks:allow (JWT ficticio)

// legadoFalso imita el gateway: token por password grant (Basic) y GET/POST de marcas con Bearer.
func legadoFalso(t *testing.T, fugarToken bool) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/security/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "cli" || p != "secreto-cliente" || r.FormValue("username") != "admin2" || r.FormValue("password") != "clave-prueba" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": tokenFalso, "token_type": "bearer", "jti": "j1"})
	})
	mux.HandleFunc("GET /api/backend/marcas", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+tokenFalso {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		cuerpo := `{"content":[{"id":1,"nombre":"SIN MARCA","updatedAd":"2023-12-27T17:42:01"}],"totalElements":1}`
		if fugarToken {
			cuerpo = `{"eco":"` + tokenFalso[:20] + `","clave":"clave-prueba"}`
		}
		_, _ = w.Write([]byte(cuerpo))
	})
	mux.HandleFunc("GET /api/backend/marcas/{id}", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":` + r.PathValue("id") + `}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func nuevo(srv *httptest.Server, bd BD) *Ejecutor {
	return &Ejecutor{
		URLBase: srv.URL, Cliente: legado.Cliente{ID: "cli", Secreto: "secreto-cliente"},
		UsuarioPrueba: "admin2", ClavePrueba: "clave-prueba", BD: bd,
		HTTP: srv.Client(), TimeoutPaso: 5 * time.Second, Reintentos: 2, Espera: 10 * time.Millisecond,
	}
}

func escenarioHumo() *escenario.Escenario {
	return &escenario.Escenario{
		ID: "plataforma/humo",
		Pasos: []escenario.Paso{
			{Nombre: "listar", Metodo: "get", Ruta: "/api/backend/marcas", Estado: 200, Capturar: map[string]string{"id": "content.0.id"}},
			{Nombre: "por-id", Metodo: "GET", Ruta: "/api/backend/marcas/{{id}}", Estado: 200},
		},
		Verificaciones: []escenario.Verificacion{{Nombre: "cuenta", SQL: "SELECT COUNT(*) AS total FROM marcas"}},
		Normalizar:     escenario.Normalizacion{Claves: map[string]string{"updatedAd": "<FECHA>"}},
	}
}

func TestCorrerDeterministaYNormalizado(t *testing.T) {
	srv := legadoFalso(t, false)
	bd := &bdFalsa{}
	x := nuevo(srv, bd)
	a, err := x.Correr(context.Background(), escenarioHumo())
	if err != nil {
		t.Fatal(err)
	}
	b, err := x.Correr(context.Background(), escenarioHumo())
	if err != nil {
		t.Fatal(err)
	}
	if string(a.JSON) != string(b.JSON) {
		t.Fatalf("dos ejecuciones distintas:\n%s\n%s", a.JSON, b.JSON)
	}
	if bd.restauraciones != 2 {
		t.Fatalf("restauraciones = %d; se restaura antes de cada ejecución", bd.restauraciones)
	}
	s := string(a.JSON)
	for _, want := range []string{`"updatedAd": "<FECHA>"`, `"ruta": "/api/backend/marcas/{{id}}"`, `"id": 1`, `"total": "8"`, `"metodo": "GET"`} {
		if !strings.Contains(s, want) {
			t.Errorf("falta %s en:\n%s", want, s)
		}
	}
	if strings.Contains(s, tokenFalso) || strings.Contains(s, "secreto-cliente") {
		t.Fatal("el dorado contiene secretos")
	}
}

func TestCorrerPreparaTrasRestaurar(t *testing.T) {
	srv := legadoFalso(t, false)
	bd := &bdFalsa{}
	e := escenarioHumo()
	e.Preparacion = []escenario.Preparacion{{Nombre: "empresa-2", SQL: "INSERT INTO users (name, password) VALUES ('{{usuario_prueba}}-e2', '{{hash_clave_prueba}}')"}}
	sal, err := nuevo(srv, bd).Correr(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	if len(bd.preparaciones) != 1 {
		t.Fatalf("preparaciones = %v", bd.preparaciones)
	}
	sql := bd.preparaciones[0]
	if !strings.Contains(sql, "'admin2-e2', '$2a$") || strings.Contains(sql, "clave-prueba") {
		t.Fatalf("sql de preparación: %s", sql)
	}
	hash := strings.Split(sql, "'")[3]
	if !slices.Contains(sal.Sensibles, hash) {
		t.Fatal("el hash de la clave de prueba no está entre los valores sensibles")
	}
}

func TestCorrerPreparacionVariableDesconocida(t *testing.T) {
	srv := legadoFalso(t, false)
	e := escenarioHumo()
	e.Preparacion = []escenario.Preparacion{{Nombre: "x", SQL: "SELECT '{{clave_prueba}}'"}}
	_, err := nuevo(srv, &bdFalsa{}).Correr(context.Background(), e)
	if err == nil || !strings.Contains(err.Error(), "{{clave_prueba}} no definida") {
		t.Fatalf("error = %v", err)
	}
}

func TestCorrerCapturaTokenDeUnPaso(t *testing.T) {
	srv := legadoFalso(t, false)
	e := &escenario.Escenario{
		ID: "identidad/login",
		Pasos: []escenario.Paso{
			{Nombre: "login", Metodo: "POST", Ruta: "/api/security/oauth/token", Auth: escenario.AuthCliente, Estado: 200,
				Formulario: map[string]string{"grant_type": "password", "username": "{{usuario_prueba}}", "password": "{{clave_prueba}}"},
				Capturar:   map[string]string{"access": "access_token"}},
			{Nombre: "usar", Metodo: "GET", Ruta: "/api/backend/marcas", Auth: escenario.AuthNinguna, Estado: 200,
				Cabeceras: map[string]string{"Authorization": "Bearer {{access}}"}},
		},
	}
	sal, err := nuevo(srv, &bdFalsa{}).Correr(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(sal.Sensibles, tokenFalso) {
		t.Fatal("el token devuelto por un paso no se registró como sensible")
	}
	if strings.Contains(string(sal.JSON), tokenFalso) || !strings.Contains(string(sal.JSON), `"access_token": "<TOKEN>"`) {
		t.Fatalf("token sin normalizar en el dorado:\n%s", sal.JSON)
	}
}

func TestCorrerDetectaFugaDeSecretos(t *testing.T) {
	srv := legadoFalso(t, true)
	e := escenarioHumo()
	e.Pasos = e.Pasos[:1]
	e.Pasos[0].Capturar = nil
	_, err := nuevo(srv, &bdFalsa{}).Correr(context.Background(), e)
	if !errors.Is(err, dorado.ErrSecreto) {
		t.Fatalf("error = %v; se esperaba ErrSecreto", err)
	}
}

func TestCorrerEstadoInesperado(t *testing.T) {
	srv := legadoFalso(t, false)
	e := escenarioHumo()
	e.Pasos[0].Estado = 201
	_, err := nuevo(srv, &bdFalsa{}).Correr(context.Background(), e)
	if err == nil || !strings.Contains(err.Error(), "estado 200, se esperaba 201") {
		t.Fatalf("error = %v", err)
	}
}

type pdfFalso struct{ texto string }

func (p pdfFalso) TextoPDF(context.Context, []byte) (string, error) { return p.texto, nil }

func TestCorrerPDFComoTexto(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("%PDF-1.5 binario"))
	}))
	t.Cleanup(srv.Close)
	e := &escenario.Escenario{
		ID:    "reportes/marcas",
		Pasos: []escenario.Paso{{Nombre: "pdf", Metodo: "GET", Ruta: "/api/x", Auth: escenario.AuthNinguna, Estado: 200}},
		Normalizar: escenario.Normalizacion{Patrones: []escenario.Patron{
			{Regex: `\d{2}/\d{2}/\d{4}(\s+Página)`, Reemplazo: "<HOY>$1"},
		}},
	}
	x := nuevo(srv, &bdFalsa{})
	if _, err := x.Correr(context.Background(), e); err == nil || !strings.Contains(err.Error(), "sin conversor") {
		t.Fatalf("error = %v", err)
	}
	x.Documentos = pdfFalso{"Marcas 01/02/2024\n\n22/12/2026     Página 1 de 1\n"}
	sal, err := x.Correr(context.Background(), e)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"formato": "pdf"`, `"Marcas 01/02/2024"`, `"<HOY>  Página 1 de 1"`} {
		if !strings.Contains(string(sal.JSON), want) {
			t.Errorf("falta %s en:\n%s", want, sal.JSON)
		}
	}
	x.Documentos = pdfFalso{"clave-prueba"}
	if _, err := x.Correr(context.Background(), e); !errors.Is(err, dorado.ErrSecreto) {
		t.Fatalf("error = %v; se esperaba ErrSecreto dentro del texto de un PDF", err)
	}
}

func TestTokenCredencialesInvalidasNoReintenta(t *testing.T) {
	srv := legadoFalso(t, false)
	x := nuevo(srv, &bdFalsa{})
	x.ClavePrueba = "otra"
	x.Reintentos = 50
	x.Espera = time.Second
	inicio := time.Now()
	if _, err := x.Token(context.Background()); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("error = %v", err)
	}
	if time.Since(inicio) > 500*time.Millisecond {
		t.Fatal("reintentó ante un 4xx")
	}
}

func TestTokenRespetaCancelacion(t *testing.T) {
	x := &Ejecutor{URLBase: "http://127.0.0.1:1", HTTP: http.DefaultClient, TimeoutPaso: time.Second, Reintentos: 100, Espera: time.Hour}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	inicio := time.Now()
	if _, err := x.Token(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v", err)
	}
	if time.Since(inicio) > 2*time.Second {
		t.Fatal("no respetó la cancelación")
	}
}

func TestInterpolarYExtraer(t *testing.T) {
	if _, err := interpolar("/x/{{nada}}", map[string]string{}); err == nil {
		t.Fatal("se esperaba error por variable no definida")
	}
	v, err := interpolarValor(map[string]any{"a": []any{"{{x}}", 1}}, map[string]string{"x": "7"})
	if err != nil || v.(map[string]any)["a"].([]any)[0] != "7" {
		t.Fatalf("interpolarValor = %v, %v", v, err)
	}
	var doc any
	_ = json.Unmarshal([]byte(`{"a":[{"b":true}]}`), &doc)
	if s, ok := extraer(doc, "a.0.b"); !ok || s != "true" {
		t.Fatalf("extraer = %q %v", s, ok)
	}
	if _, ok := extraer(doc, "a.5.b"); ok {
		t.Fatal("índice fuera de rango")
	}
}
