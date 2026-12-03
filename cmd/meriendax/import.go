package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"meriendax/internal/importer"
)

func importCmd(args []string) error {
	fs := flag.NewFlagSet("import", flag.ExitOnError)
	dataDir := dataDirFlag(fs)
	from := fs.String("from", "", "base SQLite de la versión PHP (se abre en solo lectura)")
	fs.Parse(args)
	if *from == "" {
		return fmt.Errorf("indicá --from con la base de la versión PHP")
	}
	res, err := importer.Run(context.Background(), *from, *dataDir)
	if err != nil {
		return err
	}
	w := os.Stdout
	fmt.Fprintln(w, "Importación completa. Respaldo previo:", res.Backup)
	for _, t := range res.Tables {
		var totals []string
		for _, c := range t.Totals {
			totals = append(totals, fmt.Sprintf("%s %d", c.Label, c.Value))
		}
		fmt.Fprintf(w, "  %-20s %6d filas  %s\n", t.Name, t.Rows, strings.Join(totals, ", "))
	}
	fmt.Fprintln(w, "Cantidades, totales y contenido verificados; integridad y referencias correctas.")
	return nil
}
