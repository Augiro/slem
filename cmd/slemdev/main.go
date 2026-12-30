// Command slemdev serves SLEM's page to a normal browser, for working on the
// interface without the Windows window. It listens on localhost only.
package main

import (
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/Augiro/slem/internal/app"
	"github.com/Augiro/slem/internal/device"
	"github.com/Augiro/slem/internal/web"
)

type host struct{}

func (host) PickFiles([]string) ([]string, error) {
	if s := os.Getenv("SLEM_PICK_FILES"); s != "" {
		return strings.Split(s, string(os.PathListSeparator)), nil
	}
	return nil, errors.New("set SLEM_PICK_FILES to use Import here")
}
func (host) PickFolder(string) (string, error) { return os.Getenv("SLEM_PICK_FOLDER"), nil }
func (host) OpenURL(u string) error            { log.Println("open", u); return nil }

func main() {
	addr := flag.String("addr", "127.0.0.1:8737", "address to listen on")
	data := flag.String("data", "", "data folder")
	flag.Parse()
	if *data == "" {
		log.Fatal("-data is required")
	}

	au, err := device.New()
	if err != nil {
		log.Fatal(err)
	}
	a, err := app.New(app.Options{DataDir: *data, Audio: au})
	if err != nil {
		log.Fatal(err)
	}
	a.Run()

	h := web.Handler(a, host{}, web.Info{Version: "dev", DataDir: *data})
	log.Println("http://" + *addr)
	log.Fatal(http.ListenAndServe(*addr, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Refuse other host names so a web page cannot reach this server
		// through DNS rebinding.
		if r.Host != *addr {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})))
}
