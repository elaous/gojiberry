//go:build ignore

// serve is a static file server for sealed-bundle fixtures: S3-like metadata
// headers, Range, and the CORS headers of PLAN.md section 2.1.
//
//	go run serve.go -root OUT -addr 127.0.0.1:PORT
//
// OUT/routes.json maps URL paths to files under OUT and extra headers. Paths
// under /store/ serve OUT/store with the x-amz-meta-* headers recorded by the
// local seal backend in .NAME.seal.json; /nometa/ serves the same files
// without those headers and /t/ serves OUT/t (tampered copies) without them.
// Nothing else is served.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type route struct {
	File    string            `json:"file"`
	Headers map[string]string `json:"headers"`
}

var exposed = []string{
	"Content-Length", "Content-Range", "Accept-Ranges", "Content-Type", "ETag",
	"x-amz-meta-evidence-manifest", "x-amz-meta-evidence-signature", "x-amz-meta-evidence-timestamp",
	"x-amz-meta-evidence-pubkey", "x-amz-meta-evidence-chunks", "x-amz-meta-evidence-version",
}

func main() {
	root := flag.String("root", "", "fixture directory")
	addr := flag.String("addr", "127.0.0.1:0", "listen address")
	flag.Parse()
	if *root == "" {
		log.Fatal("-root is required")
	}
	routes := map[string]route{}
	if raw, err := os.ReadFile(filepath.Join(*root, "routes.json")); err == nil {
		if err := json.Unmarshal(raw, &routes); err != nil {
			log.Fatal(err)
		}
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("http://" + ln.Addr().String())
	log.Fatal(http.Serve(ln, handler(*root, routes)))
}

func handler(root string, routes map[string]route) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Range")
		h.Set("Access-Control-Expose-Headers", strings.Join(exposed, ", "))
		h.Set("Cache-Control", "no-store")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "read only", http.StatusMethodNotAllowed)
			return
		}
		file, extra, withMeta, ok := resolve(root, routes, r.URL.Path)
		if !ok {
			http.NotFound(w, r)
			return
		}
		if withMeta {
			for k, v := range metadata(file) {
				h.Set("x-amz-meta-"+k, v)
			}
		}
		for k, v := range extra {
			h.Set(k, v)
		}
		f, err := os.Open(file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, filepath.Base(file), info.ModTime(), f)
	})
}

func resolve(root string, routes map[string]route, urlPath string) (file string, headers map[string]string, withMeta, ok bool) {
	if rt, found := routes[urlPath]; found {
		return filepath.Join(root, filepath.FromSlash(rt.File)), rt.Headers, false, true
	}
	for _, m := range []struct {
		prefix, dir string
		meta        bool
	}{{"/store/", "store", true}, {"/nometa/", "store", false}, {"/t/", "t", false}} {
		rest, found := strings.CutPrefix(urlPath, m.prefix)
		if !found {
			continue
		}
		clean := filepath.Clean("/" + filepath.FromSlash(rest))
		for _, part := range strings.Split(clean, string(filepath.Separator)) {
			if strings.HasPrefix(part, ".") {
				return "", nil, false, false
			}
		}
		return filepath.Join(root, m.dir, clean), nil, m.meta, true
	}
	return "", nil, false, false
}

func metadata(file string) map[string]string {
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(file), "."+filepath.Base(file)+".seal.json"))
	if err != nil {
		return nil
	}
	var rec struct {
		Metadata map[string]string `json:"metadata"`
	}
	if json.Unmarshal(raw, &rec) != nil {
		return nil
	}
	return rec.Metadata
}
