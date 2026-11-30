package dockerpreview

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"
)

func socketTransport(socket string) *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", socket)
		},
		DisableKeepAlives:      true,
		ResponseHeaderTimeout:  15 * time.Second,
		MaxResponseHeaderBytes: 128 << 10,
	}
}

func appProxy(socket, origin, appOrigin string) *httputil.ReverseProxy {
	base, _ := url.Parse(origin)
	return &httputil.ReverseProxy{
		Transport: socketTransport(socket),
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(base)
			p.Out.Host = base.Host
			p.Out.Header.Del("Cookie")
			p.Out.Header.Del("Proxy-Authorization")
		},
		ModifyResponse: func(resp *http.Response) error {
			if resp.StatusCode == http.StatusSwitchingProtocols {
				return errors.New("protocol upgrades are unsupported")
			}
			if location := resp.Header.Get("Location"); location != "" {
				target, err := url.Parse(location)
				if err != nil || target.User != nil || strings.ContainsAny(location, "\\\r\n") {
					return errors.New("invalid app redirect")
				}
				target = base.ResolveReference(target)
				if target.Scheme != base.Scheme || !strings.EqualFold(target.Host, base.Host) {
					return errors.New("external app redirect blocked")
				}
			}
			for key := range resp.Header {
				switch key {
				case "Content-Type", "Content-Length", "Content-Encoding", "Location", "Accept-Ranges", "Content-Range":
				default:
					resp.Header.Del(key)
				}
			}
			resp.Trailer = nil
			appHeaders(resp.Header, appOrigin)
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "Приложение недоступно или вернуло неподдерживаемый ответ", http.StatusBadGateway)
		},
	}
}

func appHeaders(h http.Header, appOrigin string) {
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
	h.Set("Content-Security-Policy", "sandbox allow-scripts allow-same-origin allow-forms; "+
		"default-src 'none'; script-src 'self' 'unsafe-inline' blob:; style-src 'self' 'unsafe-inline'; "+
		"img-src 'self' data: blob:; font-src 'self' data:; media-src 'self' blob:; "+
		"connect-src 'self'; worker-src 'none'; form-action 'self'; base-uri 'none'; frame-ancestors "+appOrigin)
}

// Bridge connects a private Unix socket to the app's loopback inside its network namespace.
func Bridge(socket, address string) error {
	l, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer l.Close()
	active := make(chan struct{}, 32)
	for {
		local, err := l.Accept()
		if err != nil {
			return err
		}
		select {
		case active <- struct{}{}:
			go func() {
				defer func() { <-active }()
				defer local.Close()
				app, err := net.DialTimeout("tcp4", address, 2*time.Second)
				if err != nil {
					return
				}
				defer app.Close()
				deadline := time.Now().Add(45 * time.Second)
				_ = app.SetDeadline(deadline)
				_ = local.SetDeadline(deadline)
				done := make(chan struct{})
				go func() {
					_, _ = io.Copy(app, local)
					_ = app.(*net.TCPConn).CloseWrite()
					close(done)
				}()
				_, _ = io.Copy(local, app)
				_ = local.Close()
				<-done
			}()
		default:
			_ = local.Close()
		}
	}
}
