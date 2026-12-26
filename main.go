package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	addr, err := address()
	if err != nil {
		return err
	}
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		return runMCP(context.Background(), addr)
	}
	state := &service{game: newGame()}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	server := &http.Server{
		Handler: state.handler(), ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout: 5 * time.Second, WriteTimeout: 8 * time.Second,
	}
	fmt.Println("Cube-Unmix HTTP:", "http://"+addr)
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		return server.Serve(listener)
	}
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	defer server.Close()
	ui, err := newWindow(state)
	if err != nil {
		return err
	}
	ebiten.SetWindowSize(1040, 720)
	ebiten.SetWindowSizeLimits(720, 500, -1, -1)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowTitle("Cube-Unmix")
	return ebiten.RunGame(ui)
}
