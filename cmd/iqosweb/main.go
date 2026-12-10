// Command iqosweb serves the IQOS gate page on localhost for Chrome (WebHID needs a secure context).
package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/DreamsAreReal/go-iqos/web"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8766", "listen address (keep it on localhost)")
	flag.Parse()
	log.Printf("open http://%s in Chrome", *addr)
	log.Fatal(http.ListenAndServe(*addr, http.FileServerFS(web.Files)))
}
