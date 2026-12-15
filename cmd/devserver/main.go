// The browser dev server: serves frontend/dist and the app's methods as POST /api/<Method> with the arguments as a JSON
// array, so the UI can run in a browser without the native window (docs/CONTRACTS.md §3).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"reflect"
	"strings"

	"github.com/wowsims/forever-desktop/internal/app"
	"github.com/wowsims/forever-desktop/internal/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:34115", "where to listen")
	state := flag.String("state", "", "the state file; the app's own when empty")
	dist := flag.String("dist", "frontend/dist", "the built UI")
	flag.Parse()

	a := app.New(store.Open(*state))
	app.Start(a, make(chan struct{}))

	http.Handle("/", http.FileServer(http.Dir(*dist)))
	http.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		result, err := call(a, strings.TrimPrefix(r.URL.Path, "/api/"), r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
	log.Printf("WoWSims dev server on http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}

// Calls the method of a with the JSON array of arguments in body, as Wails does.
func call(a *app.App, name string, body io.Reader) (any, error) {
	m := reflect.ValueOf(a).MethodByName(name)
	if !m.IsValid() || name == "" || strings.ToUpper(name[:1]) != name[:1] {
		return nil, fmt.Errorf("no method %s", name)
	}
	var raw []json.RawMessage
	if err := json.NewDecoder(body).Decode(&raw); err != nil && err != io.EOF {
		return nil, fmt.Errorf("the body is not a JSON array: %w", err)
	}
	t := m.Type()
	if len(raw) != t.NumIn() {
		return nil, fmt.Errorf("%s takes %d arguments, got %d", name, t.NumIn(), len(raw))
	}
	args := make([]reflect.Value, t.NumIn())
	for i := range args {
		v := reflect.New(t.In(i))
		if err := json.Unmarshal(raw[i], v.Interface()); err != nil {
			return nil, fmt.Errorf("argument %d: %w", i+1, err)
		}
		args[i] = v.Elem()
	}
	out := m.Call(args)
	if n := len(out); n > 0 && t.Out(n-1) == reflect.TypeOf((*error)(nil)).Elem() {
		if err, _ := out[n-1].Interface().(error); err != nil {
			return nil, err
		}
		out = out[:n-1]
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out[0].Interface(), nil
}
