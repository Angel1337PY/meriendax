package app

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strconv"

	"github.com/jmoiron/sqlx"
	_ "golang.org/x/image/webp"

	"meriendax/internal/db"
)

const maxPhotoBytes = 3 << 20

func (s *Server) servePhoto(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		http.NotFound(w, r)
		return
	}
	var photo struct {
		MimeType string `db:"mime_type"`
		Image    []byte `db:"image"`
	}
	if err := s.DB.GetContext(r.Context(), &photo, "SELECT mime_type,image FROM product_photos WHERE product_id=?", id); err != nil {
		if !db.IsNoRows(err) {
			s.Log.Error("no se pudo leer la foto", "err", err)
		}
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", photo.MimeType)
	w.Header().Set("Content-Disposition", `inline; filename="articulo-`+strconv.FormatInt(id, 10)+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(photo.Image)))
	w.Write(photo.Image)
}

// SaveProductPhoto guarda la foto del campo "photo" o, si no se adjuntó y se marcó "remove_photo", la quita.
// Valida el tipo real (JPG, PNG o WebP), hasta 3 MB y 10.000 píxeles por lado.
func SaveProductPhoto(r *http.Request, tx *sqlx.Tx, productID int64) error {
	file, header, err := r.FormFile("photo")
	if err == http.ErrMissingFile || err == http.ErrNotMultipart || (err == nil && header.Size == 0 && header.Filename == "") {
		if FormBool(r, "remove_photo") {
			_, err := tx.ExecContext(r.Context(), "DELETE FROM product_photos WHERE product_id=?", productID)
			return err
		}
		return nil
	}
	if err != nil {
		return Fail("No se pudo adjuntar la foto. Usá una imagen JPG, PNG o WebP de hasta 3 MB.")
	}
	defer file.Close()
	if header.Size <= 0 || header.Size > maxPhotoBytes {
		return Fail("La foto debe pesar como máximo 3 MB.")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxPhotoBytes+1))
	if err != nil {
		return Fail("No se pudo leer la foto.")
	}
	if len(data) == 0 || len(data) > maxPhotoBytes {
		return Fail("La foto debe pesar como máximo 3 MB.")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	types := map[string]string{"jpeg": "image/jpeg", "png": "image/png", "webp": "image/webp"}
	mime, ok := types[format]
	if err != nil || !ok || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 10000 || cfg.Height > 10000 {
		return Fail("Adjuntá una imagen JPG, PNG o WebP válida, de hasta 10.000 píxeles por lado.")
	}
	_, err = tx.ExecContext(r.Context(), `INSERT INTO product_photos(product_id,mime_type,image) VALUES(?,?,?)
		ON CONFLICT(product_id) DO UPDATE SET mime_type=excluded.mime_type,image=excluded.image`, productID, mime, data)
	return err
}
