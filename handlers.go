package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"time"
)

//go:embed templates/portal.html
var templateFS embed.FS

var pageTmpl = template.Must(template.ParseFS(templateFS, "templates/portal.html"))

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}

func registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		zip, num := extractParams(r)
		data := buildPortalView(r, zip, num)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := pageTmpl.Execute(w, data); err != nil {
			log.Printf("template render error: %v", err)
		}
	})

	mux.HandleFunc("/partials/schedule", func(w http.ResponseWriter, r *http.Request) {
		zip, num := extractParams(r)
		data := buildPortalView(r, zip, num)
		w.Header().Set("HX-Push-Url", fmt.Sprintf("/?zip=%s&number=%s", url.QueryEscape(zip), url.QueryEscape(num)))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := pageTmpl.ExecuteTemplate(w, "schedulePartial", data); err != nil {
			log.Printf("partial render error: %v", err)
		}
	})

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("/calendar", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		zip, num := extractParams(r)
		cal, err := fetchCalendar(zip, num)
		if err != nil {
			log.Printf("GET /calendar error: %v", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, cal)
	})

	mux.HandleFunc("/waste/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		zip, num := extractParams(r)
		cal, err := fetchCalendar(zip, num)
		if err != nil {
			log.Printf("GET /waste/status fetch error: %v", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		status, err := buildWasteStatus(cal, time.Now())
		if err != nil {
			log.Printf("GET /waste/status parse error: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, status)
	})
}
