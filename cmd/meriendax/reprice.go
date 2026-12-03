package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
	"meriendax/internal/importer"
)

type priceLine struct {
	ID          int64  `db:"id" json:"id"`
	OrderID     int64  `db:"order_id" json:"order_id"`
	ProductID   int64  `db:"product_id" json:"product_id"`
	ProductName string `db:"product_name" json:"product_name"`
	Quantity    int64  `db:"quantity" json:"quantity"`
	OldPrice    int64  `db:"old_price" json:"old_price"`
	NewPrice    int64  `db:"new_price" json:"new_price"`
}

type repricePreview struct {
	Round   int64       `json:"round"`
	Day     string      `json:"day"`
	Changes []priceLine `json:"changes"`
}

type repriceNoop struct {
	Round        int64  `json:"round"`
	ChangedLines int    `json:"changed_lines"`
	Message      string `json:"message"`
}

type repriceApplied struct {
	Round          int64       `json:"round"`
	Day            string      `json:"day"`
	ChangedLines   int         `json:"changed_lines"`
	AffectedOrders int         `json:"affected_orders"`
	BeforeTotal    int64       `json:"before_total"`
	AfterTotal     int64       `json:"after_total"`
	Difference     int64       `json:"difference"`
	Payments       string      `json:"payments"`
	OtherRecords   string      `json:"other_records"`
	Integrity      string      `json:"integrity"`
	Backup         string      `json:"backup"`
	Changes        []priceLine `json:"changes"`
}

const maxOrderTotal = 1000000000

var dayPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func repriceRoundCmd(args []string) error {
	fs := flag.NewFlagSet("reprice-round", flag.ExitOnError)
	dataDir := dataDirFlag(fs)
	round := fs.Int64("round", 0, "número de recepción")
	day := fs.String("day", "", "fecha de la recepción (AAAA-MM-DD)")
	apply := fs.Bool("apply", false, "aplicar los cambios (sin esta opción solo los muestra)")
	fs.Parse(args)
	if *round < 1 || !dayPattern.MatchString(*day) {
		return errors.New("indicá --round y --day AAAA-MM-DD")
	}
	database, err := openExisting(*dataDir, true)
	if err != nil {
		return err
	}
	defer database.Close()
	out, err := repriceRound(context.Background(), database, *dataDir, *round, *day, *apply)
	if err != nil {
		return err
	}
	return printJSON(os.Stdout, out)
}

func pricePlan(ctx context.Context, q sqlx.QueryerContext, round int64) ([]priceLine, error) {
	plan := []priceLine{}
	err := sqlx.SelectContext(ctx, q, &plan, `SELECT i.id,i.order_id,i.product_id,i.product_name,i.quantity,i.unit_price old_price,p.unit_price new_price
		FROM order_items i JOIN orders o ON o.id=i.order_id JOIN products p ON p.id=i.product_id JOIN rounds r ON r.id=o.round_id
		WHERE o.round_id=? AND o.status='active' AND p.venue_id=r.venue_id AND i.unit_price<>p.unit_price ORDER BY i.id`, round)
	return plan, err
}

func activeTotal(ctx context.Context, q sqlx.QueryerContext, round int64) (int64, error) {
	var total int64
	err := sqlx.GetContext(ctx, q, &total, "SELECT COALESCE(SUM(i.quantity*i.unit_price),0) FROM order_items i JOIN orders o ON o.id=i.order_id WHERE o.round_id=? AND o.status='active'", round)
	return total, err
}

func placeholders(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

func int64Args(ids []int64) []any {
	out := make([]any, len(ids))
	for i, v := range ids {
		out[i] = v
	}
	return out
}

// repriceRound actualiza el precio histórico de las líneas activas de una recepción al precio del
// catálogo, sin tocar pagos, cancelaciones, el estado de la recepción ni otros registros.
func repriceRound(ctx context.Context, database *sqlx.DB, dataDir string, round int64, day string, apply bool) (any, error) {
	roundSQL := "SELECT * FROM rounds WHERE id=?"
	var found int
	if err := database.GetContext(ctx, &found, "SELECT COUNT(*) FROM rounds WHERE id=? AND substr(created_at,1,10)=? AND status<>'cancelled'", round, day); err != nil {
		return nil, err
	}
	if found == 0 {
		return nil, errors.New("el pedido no corresponde a la fecha indicada o está cancelado")
	}
	roundHash, err := importer.Fingerprint(ctx, database, roundSQL, round)
	if err != nil {
		return nil, err
	}
	plan, err := pricePlan(ctx, database, round)
	if err != nil {
		return nil, err
	}
	if !apply {
		return repricePreview{Round: round, Day: day, Changes: plan}, nil
	}
	if len(plan) == 0 {
		return repriceNoop{Round: round, Message: "Los precios ya coinciden con el catálogo."}, nil
	}
	backup, err := db.Backup(ctx, database, dataDir, fmt.Sprintf("antes-de-recalcular-recepcion-%d", round))
	if err != nil {
		return nil, err
	}
	var lineIDs, affected []int64
	for _, l := range plan {
		lineIDs = append(lineIDs, l.ID)
		if !slices.Contains(affected, l.OrderID) {
			affected = append(affected, l.OrderID)
		}
	}
	result := repriceApplied{Round: round, Day: day, ChangedLines: len(plan), AffectedOrders: len(affected),
		Payments: "unchanged", OtherRecords: "unchanged", Integrity: "ok", Backup: backup, Changes: plan}
	err = db.WithTx(ctx, database, func(tx *sqlx.Tx) error {
		currentHash, err := importer.Fingerprint(ctx, tx, roundSQL, round)
		if err != nil {
			return err
		}
		current, err := pricePlan(ctx, tx, round)
		if err != nil {
			return err
		}
		if currentHash != roundHash || !slices.Equal(current, plan) {
			return errors.New("el pedido o el catálogo cambiaron; volver a revisar antes de aplicar")
		}

		var tables []string
		if err := tx.SelectContext(ctx, &tables, "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name NOT IN ('orders','order_items') ORDER BY name"); err != nil {
			return err
		}
		var orderCols []string
		if err := tx.SelectContext(ctx, &orderCols, "SELECT name FROM pragma_table_info('orders') WHERE name<>'updated_at' ORDER BY cid"); err != nil {
			return err
		}
		checks := map[string][]any{
			"SELECT * FROM order_items WHERE id NOT IN (" + placeholders(len(lineIDs)) + ") ORDER BY id":         int64Args(lineIDs),
			"SELECT \"" + strings.Join(orderCols, "\",\"") + "\" FROM orders ORDER BY id":                        nil,
			"SELECT id,updated_at FROM orders WHERE id NOT IN (" + placeholders(len(affected)) + ") ORDER BY id": int64Args(affected),
		}
		for _, t := range tables {
			checks["SELECT * FROM \""+strings.ReplaceAll(t, `"`, `""`)+"\" ORDER BY rowid"] = nil
		}
		protected := map[string]string{}
		for q, args := range checks {
			if protected[q], err = importer.Fingerprint(ctx, tx, q, args...); err != nil {
				return err
			}
		}

		if result.BeforeTotal, err = activeTotal(ctx, tx, round); err != nil {
			return err
		}
		for _, l := range plan {
			res, err := tx.ExecContext(ctx, "UPDATE order_items SET unit_price=? WHERE id=? AND unit_price=?", l.NewPrice, l.ID, l.OldPrice)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n != 1 {
				return errors.New("no se actualizó una de las líneas")
			}
			result.Difference += (l.NewPrice - l.OldPrice) * l.Quantity
		}
		for _, id := range affected {
			var total int64
			if err := tx.GetContext(ctx, &total, "SELECT COALESCE(SUM(quantity*unit_price),0) FROM order_items WHERE order_id=?", id); err != nil {
				return err
			}
			if total > maxOrderTotal {
				return errors.New("el total de un pedido supera el límite de la aplicación")
			}
			if _, err := tx.ExecContext(ctx, "UPDATE orders SET updated_at=datetime('now','-3 hours') WHERE id=?", id); err != nil {
				return err
			}
		}
		if result.AfterTotal, err = activeTotal(ctx, tx, round); err != nil {
			return err
		}
		if result.AfterTotal != result.BeforeTotal+result.Difference {
			return errors.New("la comprobación de totales falló")
		}
		for q, args := range checks {
			h, err := importer.Fingerprint(ctx, tx, q, args...)
			if err != nil {
				return err
			}
			if h != protected[q] {
				return errors.New("cambiaron datos fuera de las líneas del pedido")
			}
		}
		var integrity []string
		if err := tx.SelectContext(ctx, &integrity, "PRAGMA integrity_check"); err != nil {
			return err
		}
		var broken int
		if err := tx.GetContext(ctx, &broken, "SELECT COUNT(*) FROM pragma_foreign_key_check"); err != nil {
			return err
		}
		if len(integrity) != 1 || integrity[0] != "ok" || broken != 0 {
			return errors.New("integridad inválida")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
