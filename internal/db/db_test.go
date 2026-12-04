package db

import (
	"context"
	"testing"
)

func TestSearchKey(t *testing.T) {
	cases := map[string]string{
		"Empanada de Jamón": "empanadadejamon",
		"  ÑANDÚ  Çe ":      "nanduce",
		"Sundae Brownie":    "sundaebrownie",
		"":                  "",
	}
	for in, want := range cases {
		if got := SearchKey(in); got != want {
			t.Errorf("SearchKey(%q) = %q, quiero %q", in, got, want)
		}
	}
}

func TestSearchContains(t *testing.T) {
	cases := []struct {
		value, query string
		want         bool
	}{
		{"Empanada de jamón", "jamon", true},
		{"Empanada de jamón", "EMPA%JAM", true},
		{"Empanada de jamón", "jam%empa", false},
		{"Empanada de jamón", "carne", false},
		{"Empanada de jamón", "", true},
		{"Empanada de jamón", "%%", true},
		{"Café con leche", "cafe con", true},
		{"BROWNIE de chocolate", "brownie", true},
		{"brownie de chocolate", "BROWNIE", true},
		{"Fabio Giménez", "GIMÉNEZ", true},
		{"Fabio Giménez", "gime\u0301nez", true}, // acento como carácter aparte
		{"ŁÓDŹ", "łódź", true},
	}
	for _, c := range cases {
		if got := SearchContains(c.value, c.query); got != c.want {
			t.Errorf("SearchContains(%q,%q) = %v, quiero %v", c.value, c.query, got, c.want)
		}
	}
}

func TestOpenMigratesAndSeeds(t *testing.T) {
	dir := t.TempDir()
	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version, products int
	db.Get(&version, "PRAGMA user_version")
	db.Get(&products, "SELECT COUNT(*) FROM products")
	if version != LatestVersion() || products != 92 {
		t.Fatalf("versión %d, artículos %d", version, products)
	}
	var found int
	if err := db.Get(&found, "SELECT COUNT(*) FROM products WHERE search_contains(name,?)=1", "jamon"); err != nil || found == 0 {
		t.Fatalf("search_contains en SQL: %d, %v", found, err)
	}
	// Reabrir no vuelve a migrar.
	db.Close()
	db2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	var fk int
	db2.GetContext(context.Background(), &fk, "PRAGMA foreign_keys")
	if fk != 1 {
		t.Fatal("foreign_keys desactivado")
	}
}
