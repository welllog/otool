package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/welllog/otool/internal/app"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const AppName = "otool"

func main() {
	application := app.NewApp()
	defer application.ShutdownMounts()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sigCh
		application.ShutdownMounts()
		os.Exit(0)
	}()

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     AppName + " " + app.AppVersion,
			Width:     1080,
			Height:    760,
			MinWidth:  840,
			MinHeight: 600,
			Content:   ui.View(application.View),
		})
		application.SetWindow(win)
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
