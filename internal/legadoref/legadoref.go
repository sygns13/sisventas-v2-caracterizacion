// Package legadoref opera el compose legado-ref con `docker compose` (exec/run): snapshot, restauración,
// consultas de verificación y lectura de contadores del MySQL80 del host. Toda llamada respeta el
// context (ADR-007): cancelar el context mata el proceso hijo.
package legadoref

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// BD del legado (igual que en producción).
const BD = "sisventas2019"

// ArchivoDump es el dump versionado del legado (bd/), origen por defecto del snapshot.
const ArchivoDump = "dump_sysventas_16-12-2025.sql"

// Compose ejecuta docker compose sobre compose.legado-ref.yaml.
type Compose struct {
	Repo    string // directorio con compose.legado-ref.yaml, versions.env y .env
	Archivo string
}

func (c Compose) cmd(ctx context.Context, entorno []string, stdin io.Reader, args ...string) ([]byte, error) {
	base := []string{"compose", "--env-file", "versions.env", "--env-file", ".env", "-f", filepath.Base(c.Archivo)}
	cmd := exec.CommandContext(ctx, "docker", append(base, args...)...) // #nosec G204 -- argumentos propios del arnés
	cmd.Dir = c.Repo
	cmd.Stdin = stdin
	cmd.Env = append(os.Environ(), entorno...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return out.Bytes(), fmt.Errorf("docker compose %s: %w: %s", args[0], err, recortar(errb.String()))
	}
	return out.Bytes(), nil
}

func recortar(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 800 {
		s = s[:800] + "…"
	}
	return s
}

// clienteMySQL invoca el cliente mysql dentro del contenedor con la clave root del propio contenedor
// (MYSQL_ROOT_PASSWORD), sin pasarla por la línea de comandos. extra son opciones fijas del arnés.
func clienteMySQL(extra string) string {
	return `MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql -uroot --default-character-set=utf8mb4 ` + extra + " " + BD
}

// mysql ejecuta SQL (por stdin) en sisventas2019 del contenedor.
func (c Compose) mysql(ctx context.Context, sql string, extra string) ([]byte, error) {
	return c.cmd(ctx, nil, strings.NewReader(sql), "exec", "-T", "mysql", "sh", "-c", clienteMySQL(extra))
}

// Snapshot crea /snapshot/snapshot.sql en el volumen sv-legado-snapshot.
//   - origen "dump": copia bd/dump_sysventas_16-12-2025.sql (solo lectura).
//   - origen "local": mysqldump de solo lectura del MySQL80 del host (R12), con las credenciales del
//     legado pasadas por entorno (no van a la línea de comandos ni a disco).
func (c Compose) Snapshot(ctx context.Context, origen, usuarioHost, claveHost string) (string, error) {
	var script string
	var entorno []string
	switch origen {
	case "dump":
		script = `set -e; test -s /bd/` + ArchivoDump + `; cp /bd/` + ArchivoDump + ` /snapshot/snapshot.sql.tmp`
	case "local":
		script = `set -e; mysqldump -h host.docker.internal -P 3306 -u"$SV_U" --single-transaction --skip-lock-tables ` +
			`--routines --triggers --no-tablespaces --set-gtid-purged=OFF --default-character-set=utf8mb4 ` +
			BD + ` > /snapshot/snapshot.sql.tmp`
		entorno = []string{"MYSQL_PWD=" + claveHost, "SV_U=" + usuarioHost}
	default:
		return "", fmt.Errorf("origen %q inválido (dump|local)", origen)
	}
	script += `; mv /snapshot/snapshot.sql.tmp /snapshot/snapshot.sql; sha256sum /snapshot/snapshot.sql | cut -c1-64`
	out, err := c.cmd(ctx, entorno, nil, "run", "--rm", "--no-deps", "-e", "MYSQL_PWD", "-e", "SV_U", "cli", "sh", "-c", script)
	return strings.TrimSpace(string(out)), err
}

// ErrSinSnapshot: no se creó el snapshot (task legado:snapshot).
var ErrSinSnapshot = errors.New("no existe el snapshot: ejecute `task legado:snapshot`")

// Restaurar carga el snapshot en sisventas2019 y fija la clave del usuario de prueba (solo en el contenedor):
// su hash se reemplaza por bcrypt(clave). El dump trae DROP TABLE + CREATE + INSERT de cada tabla.
func (c Compose) Restaurar(ctx context.Context, usuario, clave string) error {
	if _, err := c.cmd(ctx, nil, nil, "exec", "-T", "mysql", "test", "-s", "/snapshot/snapshot.sql"); err != nil {
		return fmt.Errorf("%w: %w", ErrSinSnapshot, err)
	}
	if _, err := c.cmd(ctx, nil, nil, "exec", "-T", "mysql", "sh", "-c", clienteMySQL("")+" < /snapshot/snapshot.sql"); err != nil {
		return fmt.Errorf("restaurar snapshot: %w", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(clave), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	// usuario validado en config (sin comillas ni ;); el hash bcrypt solo tiene [./$A-Za-z0-9].
	sql := fmt.Sprintf("UPDATE users SET password='%s' WHERE name='%s' AND borrado=0;\nSELECT ROW_COUNT();\n", hash, usuario)
	out, err := c.mysql(ctx, sql, "-N --batch")
	if err != nil {
		return fmt.Errorf("fijar clave del usuario de prueba: %w", err)
	}
	if strings.TrimSpace(string(out)) != "1" {
		return fmt.Errorf("el usuario de prueba %q no existe (o no es único) en el snapshot", usuario)
	}
	return nil
}

// Preparar ejecuta SQL de preparación de un escenario en sisventas2019 del contenedor (nunca en el host).
// El cliente mysql corta en la primera sentencia con error.
func (c Compose) Preparar(ctx context.Context, sql string) error {
	if _, err := c.mysql(ctx, strings.TrimSpace(sql)+"\n", "--batch"); err != nil {
		return fmt.Errorf("preparar: %w", err)
	}
	return nil
}

// Consultar ejecuta una consulta de verificación y devuelve las filas (valores como texto; NULL → nil).
func (c Compose) Consultar(ctx context.Context, sql string) ([]map[string]*string, error) {
	out, err := c.mysql(ctx, strings.TrimRight(strings.TrimSpace(sql), ";")+";\n", "--batch")
	if err != nil {
		return nil, err
	}
	return ParsearBatch(string(out)), nil
}

// ParsearBatch interpreta la salida de `mysql --batch` (TSV con cabecera y escapes \t \n \\ \0).
func ParsearBatch(s string) []map[string]*string {
	lineas := strings.Split(strings.TrimRight(s, "\n"), "\n")
	filas := []map[string]*string{}
	if len(lineas) == 0 || lineas[0] == "" {
		return filas
	}
	cols := strings.Split(lineas[0], "\t")
	for _, l := range lineas[1:] {
		vals := strings.Split(l, "\t")
		f := make(map[string]*string, len(cols))
		for i, col := range cols {
			if i >= len(vals) || vals[i] == "NULL" {
				f[col] = nil
				continue
			}
			v := desescapar(vals[i])
			f[col] = &v
		}
		filas = append(filas, f)
	}
	return filas
}

var desescapes = strings.NewReplacer(`\\`, `\`, `\t`, "\t", `\n`, "\n", `\0`, "\x00")

func desescapar(s string) string { return desescapes.Replace(s) }

// TextoPDF extrae el texto de un PDF con pdftotext (servicio `pdf`: poppler fijado, sin red), por stdin/stdout.
// -layout conserva las filas de las tablas.
func (c Compose) TextoPDF(ctx context.Context, pdf []byte) (string, error) {
	out, err := c.cmd(ctx, nil, bytes.NewReader(pdf), "exec", "-T", "pdf", "pdftotext", "-layout", "-enc", "UTF-8", "-", "-")
	if err != nil {
		return "", fmt.Errorf("texto del PDF: %w", err)
	}
	return string(out), nil
}

// Flujo corre escenarios/frontend/<nombre>.mjs en el contenedor playwright y devuelve su registro (JSON por
// stdout). La clave va por stdin, no por la línea de comandos. Traza y capturas quedan en tmp/frontend/<nombre>.
func (c Compose) Flujo(ctx context.Context, nombre, usuario, clave string) ([]byte, error) {
	entrada, err := json.Marshal(map[string]string{"usuario": usuario, "clave": clave})
	if err != nil {
		return nil, err
	}
	return c.cmd(ctx, []string{"COMPOSE_PROFILES=ui"}, bytes.NewReader(entrada), "exec", "-T", "playwright",
		"node", "/arnes/flujos/lib/correr.mjs", nombre)
}

// ContadoresEscritura del servidor: si alguno cambia, alguien escribió.
var ContadoresEscritura = []string{
	"Com_insert", "Com_insert_select", "Com_update", "Com_update_multi", "Com_delete", "Com_delete_multi",
	"Com_replace", "Com_replace_select", "Com_load", "Com_truncate",
	"Com_create_table", "Com_alter_table", "Com_drop_table", "Com_create_db", "Com_drop_db",
	"Innodb_rows_inserted", "Innodb_rows_updated", "Innodb_rows_deleted",
}

// EstadoHost lee los contadores globales de escritura del MySQL80 del host (SHOW GLOBAL STATUS: lectura).
func (c Compose) EstadoHost(ctx context.Context, usuarioHost, claveHost string) (map[string]string, error) {
	q := "SHOW GLOBAL STATUS WHERE Variable_name IN ('" + strings.Join(ContadoresEscritura, "','") + "')"
	out, err := c.cmd(ctx, []string{"MYSQL_PWD=" + claveHost, "SV_U=" + usuarioHost}, nil,
		"run", "--rm", "--no-deps", "-e", "MYSQL_PWD", "-e", "SV_U", "cli",
		"sh", "-c", `mysql -h host.docker.internal -P 3306 -u"$SV_U" -N --batch -e "`+q+`"`)
	if err != nil {
		return nil, fmt.Errorf("leer contadores del MySQL80 del host: %w", err)
	}
	m := map[string]string{}
	for l := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "\t"); ok {
			m[k] = v
		}
	}
	if len(m) != len(ContadoresEscritura) {
		return nil, fmt.Errorf("contadores incompletos del host: %d de %d", len(m), len(ContadoresEscritura))
	}
	return m, nil
}
