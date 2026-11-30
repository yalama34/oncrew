package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/yalama34/orchestrator/internal/dockerpreview"
)

func main() {
	if len(os.Args) == 4 && os.Args[1] == "bridge" {
		log.Fatal(dockerpreview.Bridge(os.Args[2], os.Args[3]))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runner, err := dockerpreview.NewRunner(ctx, os.Getenv("RUNNER_IMAGE"), os.Getenv("BRIDGE_VOLUME"), os.Getenv("ONCREW_ORIGIN"))
	if err != nil {
		log.Fatal(err)
	}
	control := server(":8084", runner.ControlHandler())
	public := server(":8083", runner.PublicHandler())
	go listen(control, stop)
	go listen(public, stop)
	<-ctx.Done()
	_ = control.Close()
	_ = public.Close()
	runner.Wait()
}

func server(address string, handler http.Handler) *http.Server {
	return &http.Server{Addr: address, Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 25 * time.Second, WriteTimeout: 50 * time.Second, IdleTimeout: 30 * time.Second}
}

func listen(server *http.Server, stop context.CancelFunc) {
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Print(err)
		stop()
	}
}
