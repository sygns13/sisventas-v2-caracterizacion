// Comando arnes: arnés de caracterización del legado (01-plataforma T9, ADR-016).
//
//	arnes snapshot [-origen dump|local]    crea el snapshot en el volumen sv-legado-snapshot
//	arnes restaurar                        carga el snapshot en el MySQL legado-ref
//	arnes probar [-actualizar] [-ui] [id...]
//	                                       corre escenarios y compara con golden/ (sin id: todos los HTTP;
//	                                       con -ui: todos los flujos de navegador)
//	arnes verificar [-ui] [id]             pruebas de T9: dos ejecuciones idénticas, legado sin cambios en git
//	                                       y sin escrituras en el MySQL80 del host (sin id: el humo; con -ui:
//	                                       todos los flujos de navegador)
//
// Se ejecuta con `task` (carga .env y versions.env). Ver README.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/sygns13/sisventas-v2-caracterizacion/internal/config"
	"github.com/sygns13/sisventas-v2-caracterizacion/internal/dorado"
	"github.com/sygns13/sisventas-v2-caracterizacion/internal/ejecutor"
	"github.com/sygns13/sisventas-v2-caracterizacion/internal/escenario"
	"github.com/sygns13/sisventas-v2-caracterizacion/internal/legado"
	"github.com/sygns13/sisventas-v2-caracterizacion/internal/legadoref"
)

// Repos legado que el arnés nunca debe modificar (PLT-R6).
var reposLegado = []string{
	"Java-Backend/sisventas-security",
	"Java-Backend/sisventas-backend",
	"Java-Backend/sisventas-gateway",
	"Angular-Frontend",
}

const escenarioHumo = "plataforma/humo-marcas"

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	err := correr(ctx, os.Args[1:])
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func correr(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("uso: arnes snapshot|restaurar|probar|verificar (ver cmd/arnes/main.go)")
	}
	repo, err := os.Getwd()
	if err != nil {
		return err
	}
	cfg, err := config.Cargar(repo)
	if err != nil {
		return err
	}
	datos, err := legado.Leer(cfg.RaizLegado)
	if err != nil {
		return err
	}
	cmp := legadoref.Compose{Repo: cfg.Repo, Archivo: cfg.ArchivoCompose}

	sub, resto := args[0], args[1:]
	switch sub {
	case "snapshot":
		fs := flag.NewFlagSet(sub, flag.ContinueOnError)
		origen := fs.String("origen", "dump", "dump (bd/"+legadoref.ArchivoDump+") o local (mysqldump de solo lectura del MySQL80)")
		if err := fs.Parse(resto); err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		defer cancel()
		sum, err := cmp.Snapshot(ctx, *origen, datos.MySQLUsuario, datos.MySQLClave)
		if err != nil {
			return err
		}
		fmt.Printf("snapshot creado (origen %s) en el volumen sv-legado-snapshot; sha256 %s\n", *origen, sum)
		return nil

	case "restaurar":
		ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		if err := cmp.Restaurar(ctx, cfg.UsuarioPrueba, cfg.ClavePrueba); err != nil {
			return err
		}
		fmt.Println("snapshot restaurado en el MySQL legado-ref")
		return nil

	case "probar":
		fs := flag.NewFlagSet(sub, flag.ContinueOnError)
		actualizar := fs.Bool("actualizar", false, "reescribir los dorados")
		ui := fs.Bool("ui", false, "sin id: los flujos de navegador (escenarios/"+escenario.ComponenteUI+")")
		if err := fs.Parse(resto); err != nil {
			return err
		}
		ids := fs.Args()
		if len(ids) == 0 {
			if ids, err = escenario.Listar(filepath.Join(repo, "escenarios")); err != nil {
				return err
			}
			ids = escenario.Filtrar(ids, *ui)
		}
		return probar(ctx, nuevoEjecutor(cfg, datos, cmp), repo, ids, *actualizar)

	case "verificar":
		fs := flag.NewFlagSet(sub, flag.ContinueOnError)
		ui := fs.Bool("ui", false, "sin id: todos los flujos de navegador")
		if err := fs.Parse(resto); err != nil {
			return err
		}
		ids := fs.Args()
		switch {
		case len(ids) > 0:
		case *ui:
			if ids, err = escenario.Listar(filepath.Join(repo, "escenarios")); err != nil {
				return err
			}
			ids = escenario.Filtrar(ids, true)
		default:
			ids = []string{escenarioHumo}
		}
		return verificar(ctx, cfg, datos, cmp, repo, ids)
	}
	return fmt.Errorf("subcomando desconocido %q", sub)
}

func nuevoEjecutor(cfg config.Config, d legado.Datos, cmp legadoref.Compose) *ejecutor.Ejecutor {
	return &ejecutor.Ejecutor{
		URLBase:       cfg.URLBase(),
		Cliente:       d.Cliente,
		UsuarioPrueba: cfg.UsuarioPrueba,
		ClavePrueba:   cfg.ClavePrueba,
		BD:            cmp,
		Documentos:    cmp,
		Navegador:     cmp,
		HTTP:          &http.Client{},
		TimeoutPaso:   60 * time.Second,
		Reintentos:    20,
		Espera:        3 * time.Second,
	}
}

// probar corre cada escenario y lo compara con su dorado. Falla si alguno difiere.
func probar(ctx context.Context, x *ejecutor.Ejecutor, repo string, ids []string, actualizar bool) error {
	var fallidos []string
	for _, id := range ids {
		_, err := probarUno(ctx, x, repo, id, actualizar)
		if err != nil {
			fmt.Printf("FALLA %s\n%v\n", id, err)
			fallidos = append(fallidos, id)
		}
	}
	if len(fallidos) > 0 {
		return fmt.Errorf("%d de %d escenarios fallaron: %s", len(fallidos), len(ids), strings.Join(fallidos, ", "))
	}
	return nil
}

func probarUno(ctx context.Context, x *ejecutor.Ejecutor, repo, id string, actualizar bool) ([]byte, error) {
	e, err := escenario.Cargar(filepath.Join(repo, "escenarios"), id)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	inicio := time.Now()
	sal, err := x.Correr(ctx, e)
	if err != nil {
		return nil, err
	}
	ruta := dorado.Ruta(filepath.Join(repo, "golden"), id)
	escrito, diff, err := dorado.Comparar(ruta, sal.JSON, actualizar)
	if err != nil {
		return nil, err
	}
	if escrito && e.UI {
		if err := copiarCapturas(repo, e.Nombre); err != nil {
			return nil, err
		}
	}
	rel, _ := filepath.Rel(repo, ruta)
	switch {
	case escrito:
		fmt.Printf("DORADO %s → %s (%s)\n", id, filepath.ToSlash(rel), time.Since(inicio).Round(time.Millisecond))
	case diff != "":
		// La salida actual queda en tmp/ (ignorado por git) para revisarla.
		act := filepath.Join(repo, "tmp", filepath.FromSlash(id)+".actual.json")
		// #nosec G703 -- id validado por escenario.Cargar (<componente>/<nombre>, [a-z0-9-])
		if err := os.MkdirAll(filepath.Dir(act), 0o750); err == nil {
			_ = os.WriteFile(act, sal.JSON, 0o600) // #nosec G703 -- ídem

		}
		return nil, fmt.Errorf("difiere de %s (actual en tmp/%s.actual.json):\n%s", filepath.ToSlash(rel), id, diff)
	default:
		fmt.Printf("OK     %s (%s)\n", id, time.Since(inicio).Round(time.Millisecond))
	}
	return sal.JSON, nil
}

// copiarCapturas reemplaza golden/frontend/capturas/<nombre> por las capturas de la última ejecución. Son
// referencia visual: no se comparan. La traza (tmp/frontend/<nombre>/traza.zip) lleva tokens y no se copia.
func copiarCapturas(repo, nombre string) error {
	pngs, err := filepath.Glob(filepath.Join(repo, "tmp", escenario.ComponenteUI, nombre, "*.png"))
	if err != nil {
		return err
	}
	if len(pngs) == 0 {
		return fmt.Errorf("el flujo %s no dejó capturas", nombre)
	}
	dir := filepath.Join(repo, "golden", escenario.ComponenteUI, "capturas", nombre)
	if err := os.RemoveAll(dir); err != nil { // #nosec G703 -- nombre validado por escenario.Cargar ([a-z0-9-])
		return err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { // #nosec G703 -- ídem
		return err
	}
	for _, p := range pngs {
		b, err := os.ReadFile(p) // #nosec G304 G703 -- capturas del propio arnés
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(p)), b, 0o600); err != nil { // #nosec G703 -- ídem
			return err
		}
	}
	return nil
}

// verificar ejecuta las pruebas de T9: dos ejecuciones de cada escenario con el mismo dorado, el legado sin cambios
// (git status de sus 4 repos igual antes y después, y limpio) y sin escrituras en el MySQL80 del host.
func verificar(ctx context.Context, cfg config.Config, d legado.Datos, cmp legadoref.Compose, repo string, ids []string) error {
	gitAntes, err := estadoGitLegado(ctx, cfg.RaizLegado)
	if err != nil {
		return err
	}
	hostAntes, err := cmp.EstadoHost(ctx, d.MySQLUsuario, d.MySQLClave)
	if err != nil {
		return err
	}
	fmt.Println("MySQL80 (host), contadores antes:", formatear(hostAntes))

	x := nuevoEjecutor(cfg, d, cmp)
	for _, id := range ids {
		var salidas [2][]byte
		for i := range salidas {
			fmt.Printf("— ejecución %d de %s\n", i+1, id)
			if salidas[i], err = probarUno(ctx, x, repo, id, false); err != nil {
				return fmt.Errorf("%s: %w", id, err)
			}
		}
		if string(salidas[0]) != string(salidas[1]) {
			return fmt.Errorf("%s: las dos ejecuciones produjeron dorados distintos", id)
		}
	}
	fmt.Println("dos ejecuciones → mismo archivo dorado")

	hostDespues, err := cmp.EstadoHost(ctx, d.MySQLUsuario, d.MySQLClave)
	if err != nil {
		return err
	}
	fmt.Println("MySQL80 (host), contadores después:", formatear(hostDespues))
	var cambios []string
	for _, k := range legadoref.ContadoresEscritura {
		if hostAntes[k] != hostDespues[k] {
			cambios = append(cambios, fmt.Sprintf("%s %s→%s", k, hostAntes[k], hostDespues[k]))
		}
	}
	if len(cambios) > 0 {
		return fmt.Errorf("el MySQL80 del host registró escrituras durante la verificación: %s", strings.Join(cambios, ", "))
	}
	fmt.Println("MySQL80 (host): sin escrituras")

	gitDespues, err := estadoGitLegado(ctx, cfg.RaizLegado)
	if err != nil {
		return err
	}
	for _, r := range reposLegado {
		if gitAntes[r] != gitDespues[r] {
			return fmt.Errorf("el repo legado %s cambió durante la verificación", r)
		}
		if gitDespues[r] != "" {
			return fmt.Errorf("el repo legado %s no está limpio:\n%s", r, gitDespues[r])
		}
		fmt.Printf("git status limpio: %s\n", r)
	}
	return nil
}

func estadoGitLegado(ctx context.Context, raiz string) (map[string]string, error) {
	m := map[string]string{}
	for _, r := range reposLegado {
		cmd := exec.CommandContext(ctx, "git", "-C", filepath.Join(raiz, filepath.FromSlash(r)), "status", "--porcelain") // #nosec G204 -- rutas fijas
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("git status %s: %w", r, err)
		}
		m[r] = strings.TrimSpace(string(out))
	}
	return m, nil
}

func formatear(m map[string]string) string {
	partes := make([]string, 0, len(legadoref.ContadoresEscritura))
	for _, k := range legadoref.ContadoresEscritura {
		partes = append(partes, k+"="+m[k])
	}
	return strings.Join(partes, " ")
}
