// Package config carga la configuración del arnés desde el entorno (Taskfile carga .env y versions.env).
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config del arnés. Los secretos de .env (clave root del MySQL legado-ref, clave de prueba) solo viven
// en memoria; los del legado se leen aparte (paquete legado).
type Config struct {
	Repo           string // raíz de este repo (compose, escenarios, golden)
	RaizLegado     string // raíz del workspace legado (solo lectura)
	Puerto         string // puerto del gateway en 127.0.0.1
	UsuarioPrueba  string
	ClavePrueba    string
	ImagenMySQL    string
	ArchivoCompose string
}

// URLBase del gateway legado publicado en el host.
func (c Config) URLBase() string { return "http://127.0.0.1:" + c.Puerto }

// Cargar lee las variables SV_LEGADO_* y valida las requeridas. repo es el directorio del repo.
func Cargar(repo string) (Config, error) {
	c := Config{
		Repo:           repo,
		RaizLegado:     valor("SV_LEGADO_RAIZ", "../.."),
		Puerto:         valor("SV_LEGADO_PORT", "58020"),
		UsuarioPrueba:  valor("SV_LEGADO_USUARIO_PRUEBA", "admin2"),
		ClavePrueba:    os.Getenv("SV_LEGADO_CLAVE_PRUEBA"),
		ImagenMySQL:    os.Getenv("SV_IMG_MYSQL_LEGADO"),
		ArchivoCompose: filepath.Join(repo, "compose.legado-ref.yaml"),
	}
	if !filepath.IsAbs(c.RaizLegado) {
		c.RaizLegado = filepath.Join(repo, c.RaizLegado)
	}
	var faltan []string
	if c.ClavePrueba == "" {
		faltan = append(faltan, "SV_LEGADO_CLAVE_PRUEBA")
	}
	if c.ImagenMySQL == "" {
		faltan = append(faltan, "SV_IMG_MYSQL_LEGADO")
	}
	if len(faltan) > 0 {
		return Config{}, fmt.Errorf("faltan variables (%s): ejecute `task env` y use las tareas de Taskfile", strings.Join(faltan, ", "))
	}
	if strings.ContainsAny(c.UsuarioPrueba, "'\"\\;` ") {
		return Config{}, errors.New("SV_LEGADO_USUARIO_PRUEBA contiene caracteres no permitidos")
	}
	return c, nil
}

func valor(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
