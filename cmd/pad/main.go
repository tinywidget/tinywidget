// pad shows tinywidget apps in the browser, and builds them again whenever one
// of their files is saved:
//
//	go run github.com/tinywidget/tinywidget/cmd/pad ./myapp
//
// An app is a package with a function New that returns its widget and needs no
// arguments, or a program that calls web.Run. With several, such as with
// ./examples/..., the page has a menu. It needs Go, but not TinyGo.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"
)

func main() {
	log.SetFlags(0)
	addr := flag.String("addr", "localhost:8017", "where the page is; keep it on this computer")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: pad [-addr localhost:8017] [packages]")
		flag.PrintDefaults()
	}
	flag.Parse()
	patterns := flag.Args()
	if len(patterns) == 0 {
		patterns = []string{"."}
	}
	apps, err := find(".", patterns)
	if err != nil {
		log.Fatal(err)
	}
	if len(apps) == 0 {
		log.Fatal("There is no app here: a package with a function New() that returns a widget, or a program that calls web.Run.")
	}
	temp, err := os.MkdirTemp("", "tinywidget-pad")
	if err != nil {
		log.Fatal(err)
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		os.RemoveAll(temp)
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	p := newPad(apps, temp)
	go p.work(ctx, 150*time.Millisecond)
	go func() {
		<-ctx.Done()
		listener.Close()
	}()
	fmt.Printf("Open http://%s\n", listener.Addr())
	err = http.Serve(listener, p.handler())
	stop()
	os.RemoveAll(temp)
	if ctx.Err() == nil {
		log.Fatal(err)
	}
}
