package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCargar(t *testing.T) {
	t.Setenv("SV_LEGADO_CLAVE_PRUEBA", "x")
	t.Setenv("SV_IMG_MYSQL_LEGADO", "mysql:8.0.28")
	t.Setenv("SV_LEGADO_RAIZ", "")
	t.Setenv("SV_LEGADO_PORT", "")
	t.Setenv("SV_LEGADO_USUARIO_PRUEBA", "")
	repo := t.TempDir()
	c, err := Cargar(repo)
	if err != nil {
		t.Fatal(err)
	}
	if c.URLBase() != "http://127.0.0.1:58020" || c.UsuarioPrueba != "admin2" || c.RaizLegado != filepath.Join(repo, "../..") {
		t.Fatalf("valores por defecto inesperados: %+v", c)
	}
}

func TestCargarErrores(t *testing.T) {
	t.Setenv("SV_LEGADO_CLAVE_PRUEBA", "")
	t.Setenv("SV_IMG_MYSQL_LEGADO", "")
	if _, err := Cargar(t.TempDir()); err == nil || !strings.Contains(err.Error(), "SV_LEGADO_CLAVE_PRUEBA, SV_IMG_MYSQL_LEGADO") {
		t.Fatalf("error = %v", err)
	}
	t.Setenv("SV_LEGADO_CLAVE_PRUEBA", "x")
	t.Setenv("SV_IMG_MYSQL_LEGADO", "mysql:8.0.28")
	t.Setenv("SV_LEGADO_USUARIO_PRUEBA", "a' OR 1=1")
	if _, err := Cargar(t.TempDir()); err == nil {
		t.Fatal("se esperaba rechazo del usuario con comillas")
	}
}
