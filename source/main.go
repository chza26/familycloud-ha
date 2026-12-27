// FamilyCloud: the family's photos and videos, from the iPhone to the NAS.
package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/chza26/familycloud-ha/internal/server"
	"github.com/chza26/familycloud-ha/internal/storage"
	"github.com/chza26/familycloud-ha/internal/store"
	"github.com/chza26/familycloud-ha/internal/supervisor"
	"github.com/chza26/familycloud-ha/internal/webui"
)

// version is set at build time: -ldflags "-X main.version=2026.12.1".
var version = "dev"

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	dir := env("FAMILYCLOUD_DATA_DIR", "/data")
	for _, d := range []string{"tmp", "thumbs"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			log.Fatal(err)
		}
	}
	st, err := store.Open(dir)
	if err != nil {
		log.Fatalf("Datenbank: %v", err)
	}
	assets, err := webui.Assets()
	if err != nil {
		log.Fatal(err)
	}
	nas := storage.New(st.Meta("root"), st.Meta("library"))
	go nas.Run()

	ha := supervisor.New(os.Getenv("SUPERVISOR_TOKEN"))
	srv := server.New(server.Config{
		DataDir: dir,
		Bases:   strings.Split(env("FAMILYCLOUD_BASES", "/share:/media"), ":"),
		Version: version,
		BaseURL: ha.BaseURL,
	}, st, nas, assets)
	srv.Resume()
	go func() {
		for {
			srv.Housekeeping(time.Now())
			time.Sleep(time.Hour)
		}
	}()

	serve := func(name, addr string, h http.Handler) {
		s := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 20 * time.Second, IdleTimeout: 2 * time.Minute}
		log.Printf("%s auf %s", name, addr)
		log.Fatal(s.ListenAndServe())
	}
	log.Printf("FamilyCloud %s startet", version)
	go serve("Admin-Bereich", env("FAMILYCLOUD_INGRESS_ADDR", ":8099"), srv.IngressHandler())
	serve("Familienansicht", env("FAMILYCLOUD_ADDR", ":8090"), srv.Handler())
}
