package app

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// Proxy inverso de confianza: cuando la conexión llega desde una de sus direcciones,
// se toman de sus encabezados el esquema original (HTTPS), la dirección real del
// cliente y el host pedido. De cualquier otro origen esos encabezados se ignoran.

type httpsKey struct{}

// privateNetworks: la propia máquina y las redes privadas (Docker, red local). Es lo que se
// confía por defecto, así un proxy en el mismo equipo o en la red funciona sin configurar nada.
const privateNetworks = "127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,169.254.0.0/16,fc00::/7,fe80::/10"

// ParseTrustedProxies lee una lista de direcciones IP o redes CIDR separadas por comas.
// Vacía equivale a las redes privadas; "none" no confía en ningún proxy.
func ParseTrustedProxies(spec string) ([]netip.Prefix, error) {
	switch strings.ToLower(strings.TrimSpace(spec)) {
	case "":
		spec = privateNetworks
	case "none":
		return nil, nil
	}
	var out []netip.Prefix
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("proxy de confianza inválido: %q", part)
		}
		out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
	}
	return out, nil
}

func trusted(list []netip.Prefix, a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range list {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

func remoteAddr(r *http.Request) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	a, err := netip.ParseAddr(host)
	return a.Unmap(), err == nil
}

// forwardedClient recorre X-Forwarded-For de derecha a izquierda y devuelve la primera
// dirección que no es un proxy de confianza.
func forwardedClient(list []netip.Prefix, header string) (netip.Addr, bool) {
	hops := strings.Split(header, ",")
	var last netip.Addr
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		last = a.Unmap()
		if !trusted(list, last) {
			return last, true
		}
	}
	return last, last.IsValid()
}

func (s *Server) behindProxy(next http.Handler) http.Handler {
	if len(s.proxies) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, ok := remoteAddr(r)
		if !ok || !trusted(s.proxies, peer) {
			next.ServeHTTP(w, r)
			return
		}
		if client, ok := forwardedClient(s.proxies, r.Header.Get("X-Forwarded-For")); ok {
			r.RemoteAddr = netip.AddrPortFrom(client, 0).String()
		}
		if host := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); host != "" && !strings.ContainsAny(host, ", /") {
			r.Host = host
		}
		if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
			r = r.WithContext(context.WithValue(r.Context(), httpsKey{}, true))
		}
		next.ServeHTTP(w, r)
	})
}

// IsHTTPS indica si el navegador llegó por HTTPS, directo o a través del proxy de confianza.
func IsHTTPS(r *http.Request) bool {
	on, _ := r.Context().Value(httpsKey{}).(bool)
	return r.TLS != nil || on
}
