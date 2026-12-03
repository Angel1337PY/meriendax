package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"meriendax/reports"
)

const (
	reportTimeout = 24 * time.Second
	reportMaxSize = 4 << 20
)

var (
	errReportsBusy  = &HTTPError{Status: http.StatusTooManyRequests, Message: "Hay reportes generándose. Volvé a intentar en unos segundos."}
	errReportFailed = &HTTPError{Status: http.StatusInternalServerError, Message: "No se pudo generar el reporte. Volvé a intentar o avisá al administrador."}
)

// reportRow es un artículo del resumen para el local.
type reportRow struct {
	Name     string `json:"name"`
	Quantity int64  `json:"quantity"`
	Total    int64  `json:"total"`
}

// reportData son los datos que recibe la plantilla Typst.
type reportData struct {
	Venue   string      `json:"venue"`
	Heading string      `json:"heading"`
	Rows    []reportRow `json:"rows"`
}

// typstVersions guarda la salida de "typst --version" por ejecutable.
var typstVersions sync.Map

func (s *Server) typstVersion(ctx context.Context) (string, error) {
	if v, ok := typstVersions.Load(s.Config.Typst); ok {
		return v.(string), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, s.Config.Typst, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("typst --version: %w", err)
	}
	v := strings.TrimSpace(string(out))
	typstVersions.Store(s.Config.Typst, v)
	return v, nil
}

// summaryReportData arma los datos del reporte: todos los artículos de pedidos activos, con nombres y precios históricos.
func (s *Server) summaryReportData(ctx context.Context, round *Round) ([]byte, error) {
	q, args := SummaryQuery(round.ID, "")
	var lines []SummaryLine
	if err := s.DB.SelectContext(ctx, &lines, q, args...); err != nil {
		return nil, err
	}
	d := reportData{
		Venue:   round.VenueName,
		Heading: "Pedido #" + strconv.FormatInt(round.ID, 10) + " · " + FormatDateTime(round.CreatedAt) + " · " + RoundStatusLabels[round.Status],
		Rows:    make([]reportRow, len(lines)),
	}
	for i, l := range lines {
		d.Rows[i] = reportRow{Name: l.ProductName, Quantity: l.Quantity, Total: l.Total}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// validPDF lee un PDF del caché; devuelve nil si no existe o no es válido.
func validPDF(path string) []byte {
	info, err := os.Stat(path)
	if err != nil || info.Size() <= 4 || info.Size() > reportMaxSize {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(b, []byte("%PDF-")) {
		return nil
	}
	return b
}

// SummaryPDF devuelve el PDF del resumen para el local, desde el caché o generado con Typst.
func (s *Server) SummaryPDF(ctx context.Context, round *Round) ([]byte, error) {
	data, err := s.summaryReportData(ctx, round)
	if err != nil {
		return nil, err
	}
	version, err := s.typstVersion(ctx)
	if err != nil {
		s.Log.Error("no se pudo consultar la versión de Typst", "err", err)
		return nil, errReportFailed
	}
	h := sha256.New()
	h.Write(data)
	h.Write([]byte{0})
	h.Write(reports.SummaryTemplate)
	h.Write([]byte{0})
	h.Write([]byte(version))
	cacheDir := filepath.Join(s.Config.DataDir, "reports", "cache")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return nil, err
	}
	cached := filepath.Join(cacheDir, hex.EncodeToString(h.Sum(nil))+".pdf")
	if pdf := validPDF(cached); pdf != nil {
		return pdf, nil
	}

	if !s.reports.TryAcquire() {
		return nil, errReportsBusy
	}
	defer s.reports.Release()
	if pdf := validPDF(cached); pdf != nil {
		return pdf, nil
	}

	pdf, err := s.compileReport(ctx, data)
	if err != nil {
		s.Log.Error("no se pudo generar el reporte", "round", round.ID, "err", err)
		return nil, errReportFailed
	}
	tmp, err := os.CreateTemp(cacheDir, ".tmp-*.pdf")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(pdf); err != nil {
		tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp.Name(), cached); err != nil {
		return nil, err
	}
	return pdf, nil
}

// compileReport ejecuta Typst en una carpeta temporal privada. Solo pasan al comando rutas controladas y opciones constantes.
func (s *Server) compileReport(ctx context.Context, data []byte) ([]byte, error) {
	work, err := os.MkdirTemp("", "meriendax-report-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	if err := os.WriteFile(filepath.Join(work, "data.json"), data, 0o600); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(work, "resumen.typ"), reports.SummaryTemplate, 0o600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()
	out := filepath.Join(work, "out.pdf")
	cmd := exec.CommandContext(ctx, s.Config.Typst, "compile", "--root", work, "--ignore-system-fonts",
		"--input", "data=data.json", filepath.Join(work, "resumen.typ"), out)
	cmd.Dir = work
	cmd.Env = []string{"HOME=" + work, "TMPDIR=" + work}
	cmd.WaitDelay = 2 * time.Second
	var stderr limitedBuffer
	cmd.Stdout, cmd.Stderr = &stderr, &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("typst superó el tiempo límite: %w", err)
		}
		return nil, fmt.Errorf("typst: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	pdf := validPDF(out)
	if pdf == nil {
		return nil, errors.New("typst no devolvió un PDF válido")
	}
	return pdf, nil
}

// limitedBuffer conserva hasta 8 KiB de la salida del proceso para el registro.
type limitedBuffer struct{ bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := 8192 - b.Len(); room > 0 {
		b.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
