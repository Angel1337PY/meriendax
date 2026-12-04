package app

import (
	"net/http"
	"strconv"

	"github.com/jmoiron/sqlx"

	"meriendax/internal/db"
)

const (
	catalogForbidden       = "No tenés permisos para mantener el catálogo."
	catalogActionForbidden = "El mantenimiento está disponible solo para administradores."
	catalogDeleteForbidden = "No tenés permisos para eliminar artículos."
)

// routesCatalog: locales, artículos y fotos.
func (s *Server) routesCatalog(mux *http.ServeMux) {
	mux.HandleFunc("GET /catalogo", s.RequireAdmin(catalogForbidden, s.catalogPage))
	mux.HandleFunc("POST /catalogo/locales", s.RequireAdmin(catalogActionForbidden, s.saveVenue))
	mux.HandleFunc("GET /catalogo/articulos/nuevo", s.RequireAdmin(catalogForbidden, s.productPage))
	mux.HandleFunc("GET /catalogo/articulos/{id}", s.RequireAdmin(catalogForbidden, s.productPage))
	mux.HandleFunc("POST /catalogo/articulos", s.RequireAdmin(catalogActionForbidden, s.saveProduct))
	mux.HandleFunc("POST /catalogo/articulos/{id}/eliminar", s.RequireAdmin(catalogDeleteForbidden, s.deleteProduct))
}

// catalogProduct es un artículo del listado de mantenimiento.
type catalogProduct struct {
	Product
	WasUsed bool `db:"was_used"`
}

// ShortDescription es la descripción sin lo que ya dicen el nombre y la categoría.
func (p catalogProduct) ShortDescription() string {
	return shortDescription(p.Name, p.Category, p.Description)
}

const catalogProductColumns = `p.id,p.venue_id,p.name,p.description,p.category,p.unit_price,p.active,
	EXISTS(SELECT 1 FROM product_photos f WHERE f.product_id=p.id) has_photo`

func catalogURL(venueID int64) string {
	if venueID < 1 {
		return "/catalogo"
	}
	return "/catalogo?venue=" + strconv.FormatInt(venueID, 10)
}

func (s *Server) catalogPage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	data := struct {
		Venues   []Venue
		Venue    *Venue
		VenueID  int64
		Search   Search
		Products []catalogProduct
		Pager    Pager
	}{}
	if err := s.DB.SelectContext(ctx, &data.Venues, "SELECT id,name,active FROM venues ORDER BY name,id"); err != nil {
		return err
	}
	var def int64
	if len(data.Venues) > 0 {
		def = data.Venues[0].ID
	}
	data.VenueID = QueryID(r, "venue", def)
	if data.VenueID == 0 {
		data.VenueID = def
	}
	if data.VenueID != 0 {
		var v Venue
		if err := s.DB.GetContext(ctx, &v, "SELECT id,name,active FROM venues WHERE id=?", data.VenueID); err != nil {
			if db.IsNoRows(err) {
				return notFound("Local inexistente.")
			}
			return err
		}
		data.Venue = &v
	}
	data.Search = NewSearch(r, "Buscar artículo")
	data.Search.Hidden["venue"] = strconv.FormatInt(data.VenueID, 10)
	q := "SELECT " + catalogProductColumns + `,EXISTS(SELECT 1 FROM product_usage h WHERE h.product_id=p.id) was_used
		FROM products p WHERE venue_id=?`
	args := []any{data.VenueID}
	if data.Search.Q != "" {
		q += " AND search_contains(p.name,?)=1"
		args = append(args, data.Search.Q)
	}
	var err error
	if data.Pager, err = s.Paginate(r, &data.Products, q+" ORDER BY p.category='',sort_key(p.category),sort_key(p.name),p.id", args, 15, "p"); err != nil {
		return err
	}
	return s.Render(w, r, "maintenance", "Catálogo", "maintenance", data)
}

func (s *Server) productPage(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	product := Product{VenueID: QueryID(r, "venue", 0), Active: true}
	if r.PathValue("id") != "" {
		id, err := PathID(r, "id")
		if err != nil {
			return notFound("Artículo inexistente.")
		}
		if err := s.DB.GetContext(ctx, &product, "SELECT "+catalogProductColumns+" FROM products p WHERE p.id=?", id); err != nil {
			if db.IsNoRows(err) {
				return notFound("Artículo inexistente.")
			}
			return err
		}
	}
	var venue Venue
	if err := s.DB.GetContext(ctx, &venue, "SELECT id,name,active FROM venues WHERE id=?", product.VenueID); err != nil {
		if db.IsNoRows(err) {
			return notFound("Elegí un local antes de agregar un artículo.")
		}
		return err
	}
	var used bool
	if product.ID != 0 {
		if err := s.DB.GetContext(ctx, &used, "SELECT EXISTS(SELECT 1 FROM product_usage WHERE product_id=?) OR EXISTS(SELECT 1 FROM order_items WHERE product_id=?)", product.ID, product.ID); err != nil {
			return err
		}
	}
	var categories []string
	if err := s.DB.SelectContext(ctx, &categories, "SELECT DISTINCT category FROM products WHERE venue_id=? AND category<>'' ORDER BY sort_key(category)", venue.ID); err != nil {
		return err
	}
	return s.Render(w, r, "product", "Artículo", "maintenance", struct {
		Product    Product
		Venue      Venue
		WasUsed    bool
		Categories []string
	}{product, venue, used, categories})
}

func (s *Server) saveVenue(w http.ResponseWriter, r *http.Request) error {
	id := int64(0)
	if r.PostForm.Get("id") != "" {
		var err error
		if id, err = FormInt(r, "id", 0, 1000000000); err != nil {
			return err
		}
	}
	name, err := FormText(r, "name", 120, true)
	if err != nil {
		return err
	}
	active := FormBool(r, "active")
	err = db.WithTx(r.Context(), s.DB, func(tx *sqlx.Tx) error {
		if id != 0 {
			_, err := tx.ExecContext(r.Context(), "UPDATE venues SET name=?,active=? WHERE id=?", name, active, id)
			return err
		}
		res, err := tx.ExecContext(r.Context(), "INSERT INTO venues(name,active) VALUES (?,?)", name, active)
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return err
	}
	return s.saved(w, r, catalogURL(id))
}

func (s *Server) saveProduct(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	var venueID int64
	err := db.WithTx(ctx, s.DB, func(tx *sqlx.Tx) error {
		id := int64(0)
		if r.PostForm.Get("id") != "" {
			var err error
			if id, err = FormInt(r, "id", 0, 1000000000); err != nil {
				return err
			}
		}
		name, err := FormText(r, "name", 120, true)
		if err != nil {
			return err
		}
		active := FormBool(r, "active")
		if venueID, err = FormInt(r, "venue_id", 1, 1000000000); err != nil {
			return err
		}
		var found int64
		if err := tx.GetContext(ctx, &found, "SELECT id FROM venues WHERE id=?", venueID); err != nil {
			if db.IsNoRows(err) {
				return Fail("Local inexistente.")
			}
			return err
		}
		if id != 0 {
			if err := tx.GetContext(ctx, &found, "SELECT id FROM products WHERE id=? AND venue_id=?", id, venueID); err != nil {
				if db.IsNoRows(err) {
					return Fail("Artículo inexistente en este local.")
				}
				return err
			}
		}
		description, err := FormText(r, "description", 500, false)
		if err != nil {
			return err
		}
		category, err := FormText(r, "category", 60, false)
		if err != nil {
			return err
		}
		price, err := FormAmount(r, "unit_price", 0, 1000000)
		if err != nil {
			return err
		}
		if id != 0 {
			if _, err := tx.ExecContext(ctx, "UPDATE products SET name=?,description=?,category=?,unit_price=?,active=? WHERE id=? AND venue_id=?",
				name, description, category, price, active, id, venueID); err != nil {
				return err
			}
		} else {
			res, err := tx.ExecContext(ctx, "INSERT INTO products(name,description,category,unit_price,active,venue_id) VALUES (?,?,?,?,?,?)",
				name, description, category, price, active, venueID)
			if err != nil {
				return err
			}
			if id, err = res.LastInsertId(); err != nil {
				return err
			}
		}
		if r.MultipartForm == nil {
			// Formulario sin archivo adjunto (no multipart): solo puede quitar la foto.
			if FormBool(r, "remove_photo") {
				_, err := tx.ExecContext(ctx, "DELETE FROM product_photos WHERE product_id=?", id)
				return err
			}
			return nil
		}
		return SaveProductPhoto(r, tx, id)
	})
	if err != nil {
		return err
	}
	return s.saved(w, r, catalogURL(venueID))
}

func (s *Server) deleteProduct(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	id, err := PathID(r, "id")
	if err != nil {
		return Fail("Artículo inexistente.")
	}
	venueID, _ := ParseInt(r.PostForm.Get("venue_id"), 1, 1000000000)
	err = db.WithTx(ctx, s.DB, func(tx *sqlx.Tx) error {
		var found int64
		if err := tx.GetContext(ctx, &found, "SELECT id FROM products WHERE id=?", id); err != nil {
			if db.IsNoRows(err) {
				return Fail("Artículo inexistente.")
			}
			return err
		}
		var used bool
		if err := tx.GetContext(ctx, &used, `SELECT EXISTS(SELECT 1 FROM product_usage WHERE product_id=?)
			OR EXISTS(SELECT 1 FROM order_items WHERE product_id=?)`, id, id); err != nil {
			return err
		}
		if used {
			return Fail("No se puede eliminar: el artículo ya fue utilizado en un pedido. Podés desactivarlo.")
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM products WHERE id=?", id)
		return err
	})
	if err != nil {
		return err
	}
	return s.saved(w, r, catalogURL(venueID))
}
