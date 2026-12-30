package internal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"strings"

	"github.com/kovey/debug-go/debug"
	c "github.com/kovey/kom/context"
)

func withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				debug.Erro("admin handler panic: %v", rec)
				writeText(w, http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func writeText(w http.ResponseWriter, code int, body string) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(code)
	_, _ = io.WriteString(w, body)
}

func renderTemplate(w http.ResponseWriter, tpl *template.Template, data any) {
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, data); err != nil {
		debug.Erro("render template error: %s", err)
		writeText(w, http.StatusInternalServerError, http.StatusText(http.StatusInternalServerError))
		return
	}

	w.Header().Set("Content-Type", "text/html")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func handleIndex(w http.ResponseWriter, _ *http.Request, s *Serv) {
	renderTemplate(w, indexTpl, s.snapshot())
}

func handleList(w http.ResponseWriter, r *http.Request, s *Serv) {
	_ = r.ParseForm()
	query := r.Form.Get("q")
	snap := s.snapshot()
	if query == "" {
		renderTemplate(w, listTpl, snap)
		return
	}

	filtered := &Serv{Version: snap.Version}
	lower := strings.ToLower(query)
	for _, str := range snap.Structs {
		if strings.Contains(strings.ToLower(str.Name), lower) {
			filtered.Structs = append(filtered.Structs, str)
		}
	}
	renderTemplate(w, listTpl, filtered)
}

func handleInterface(w http.ResponseWriter, r *http.Request, s *Serv) {
	_ = r.ParseForm()
	servName := r.Form.Get("q")
	funcName := r.Form.Get("m")

	snap := s.snapshot()
	str := snap.Get(servName)
	if str == nil {
		writeText(w, http.StatusNotFound, fmt.Sprintf("service[%s] not found", servName))
		return
	}
	method := str.Get(funcName)
	if method == nil {
		writeText(w, http.StatusNotFound, fmt.Sprintf("method[%s] of service[%s] not found", funcName, servName))
		return
	}

	renderTemplate(w, interfaceTpl, method.DoHtml(servName, funcName, snap.Version))
}

func handleDo(w http.ResponseWriter, r *http.Request, s *Serv, limit int64) {
	_ = r.ParseForm()
	servName := r.Form.Get("q")
	funcName := r.Form.Get("m")

	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		writeText(w, http.StatusBadRequest, err.Error())
		return
	}
	if int64(len(body)) > limit {
		writeText(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}

	snap := s.snapshot()
	str := snap.Get(servName)
	if str == nil {
		writeText(w, http.StatusNotFound, fmt.Sprintf("service[%s] not found", servName))
		return
	}
	method := str.Get(funcName)
	if method == nil {
		writeText(w, http.StatusNotFound, fmt.Sprintf("method[%s] of service[%s] not found", funcName, servName))
		return
	}

	var data map[string]string
	if err := json.Unmarshal(body, &data); err != nil {
		writeText(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx := c.NewContext(context.Background(), "")
	args, err := method.ParseArgs(ctx, data)
	if err != nil {
		writeText(w, http.StatusBadRequest, err.Error())
		return
	}

	outs, err := method.Call(args)
	if err != nil {
		writeText(w, http.StatusInternalServerError, err.Error())
		return
	}

	content, err := json.Marshal(outs)
	if err != nil {
		writeText(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}
