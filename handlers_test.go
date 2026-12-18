package main

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func newTestApp(t *testing.T) http.Handler {
	config := Config{
		Servers: []string{"server-1"},
		Users:   []string{"alice"},
		Images:  []string{"debian-13"},
	}
	app, err := newApp(config, openTestStore(t))
	if err != nil {
		t.Fatal(err)
	}
	return app.routes()
}

func request(app http.Handler, method, path string, form url.Values, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	return w
}

func tomorrow() time.Time { return time.Now().In(zurich).AddDate(0, 0, 1) }

func validForm() url.Values {
	return url.Values{
		"server":   {"server-1"},
		"username": {"alice"},
		"image":    {"debian-13"},
		"purpose":  {"<b>tests</b>"},
		"day":      {tomorrow().Format(dayFormat)},
		"time":     {"09:00"},
	}
}

func TestBookAndShow(t *testing.T) {
	app := newTestApp(t)

	if w := request(app, "POST", "/bookings", validForm()); w.Code != http.StatusCreated {
		t.Fatalf("book: got %d %s", w.Code, w.Body)
	}
	if w := request(app, "POST", "/bookings", validForm()); w.Code != http.StatusConflict {
		t.Errorf("book the same time: got %d, want a conflict", w.Code)
	}

	w := request(app, "GET", "/?week="+tomorrow().Format(dayFormat), nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "&lt;b&gt;tests&lt;/b&gt;") {
		t.Errorf("got %d, want a page with the purpose as plain text", w.Code)
	}
}

func TestRefusedForms(t *testing.T) {
	app := newTestApp(t)
	tests := map[string]url.Values{
		"unknown server":       {"server": {"other"}},
		"unknown user":         {"username": {"other"}},
		"unknown image":        {"image": {"other"}},
		"no purpose":           {"purpose": {"  "}},
		"long purpose":         {"purpose": {strings.Repeat("é", maxPurposeLength+1)}},
		"no day":               {"day": {""}},
		"not a full hour":      {"time": {"09:30"}},
		"start in the past":    {"day": {"2020-01-01"}},
		"end before the start": {"expected_end": {"2020-01-01"}},
	}
	for name, changes := range tests {
		t.Run(name, func(t *testing.T) {
			form := validForm()
			maps.Copy(form, changes)
			if w := request(app, "POST", "/bookings", form); w.Code != http.StatusUnprocessableEntity {
				t.Errorf("got %d %s", w.Code, w.Body)
			}
		})
	}
}

func TestOtherSitesCannotBook(t *testing.T) {
	w := request(newTestApp(t), "POST", "/bookings", validForm(), "Sec-Fetch-Site", "cross-site")
	if w.Code != http.StatusForbidden {
		t.Errorf("got %d, want it refused", w.Code)
	}
}

func TestOnlyStaticFilesAreServed(t *testing.T) {
	app := newTestApp(t)
	if w := request(app, "GET", "/static/style.css", nil); w.Code != http.StatusOK {
		t.Errorf("style: got %d", w.Code)
	}
	if w := request(app, "GET", "/templates/index.html", nil); w.Code != http.StatusNotFound {
		t.Errorf("template: got %d, want it hidden", w.Code)
	}
}
