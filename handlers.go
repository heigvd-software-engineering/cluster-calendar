package main

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // the container image has no time zones
	"unicode/utf8"
)

//go:embed web
var web embed.FS

const maxPurposeLength = 200

type App struct {
	config   Config
	store    *Store
	location *time.Location
	page     *template.Template
}

// pageData is what the templates read.
type pageData struct {
	Calendar
	Config           Config
	MaxPurposeLength int
	PlayLogo         bool
}

func newApp(config Config, store *Store) (*App, error) {
	location, err := time.LoadLocation("Europe/Zurich")
	if err != nil {
		return nil, err
	}
	page, err := template.New("index.html").Funcs(template.FuncMap{
		"local": func(t time.Time) time.Time { return t.In(location) },
	}).ParseFS(web, "web/templates/*")
	if err != nil {
		return nil, err
	}
	return &App{config, store, location, page}, nil
}

func (a *App) routes() http.Handler {
	static, err := fs.Sub(web, "web")
	if err != nil {
		panic(err) // the folder is in the program
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.showCalendar)
	mux.HandleFunc("POST /bookings", a.createBooking)
	mux.HandleFunc("POST /bookings/{id}/done", a.changeBooking("done", (*Store).MarkDone))
	mux.HandleFunc("DELETE /bookings/{id}", a.changeBooking("cancelled", (*Store).Cancel))
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	mux.Handle("GET /static/", http.FileServerFS(static))
	// Refuses changes sent by other websites
	return http.NewCrossOriginProtection().Handler(mux)
}

func (a *App) showCalendar(w http.ResponseWriter, r *http.Request) {
	now := time.Now().In(a.location)
	week := r.FormValue("week")
	shown, err := time.ParseInLocation(dayFormat, week, a.location)
	if err != nil {
		shown = now // no week, or "today"
	}
	firstDay := mondayOf(shown)

	bookings, err := a.store.List()
	if err != nil {
		a.fail(w, err)
		return
	}
	var html bytes.Buffer
	err = a.page.Execute(&html, pageData{
		Calendar:         newCalendar(firstDay, now, a.config.Servers, bookings),
		Config:           a.config,
		MaxPurposeLength: maxPurposeLength,
		PlayLogo:         week == "", // when opening the calendar, not when changing week
	})
	if err != nil {
		a.fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	html.WriteTo(w)
}

func (a *App) createBooking(w http.ResponseWriter, r *http.Request) {
	booking, err := a.parseBooking(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	if err := a.store.Create(booking); err != nil {
		a.fail(w, err)
		return
	}
	slog.Info("booking created", "server", booking.Server, "user", booking.Username, "starts_at", booking.StartsAt)
	w.WriteHeader(http.StatusCreated)
}

// parseBooking reads the form. Its errors are shown to the user.
func (a *App) parseBooking(r *http.Request) (Booking, error) {
	booking := Booking{
		Server:   r.PostFormValue("server"),
		Username: r.PostFormValue("username"),
		Image:    r.PostFormValue("image"),
		Purpose:  strings.TrimSpace(r.PostFormValue("purpose")),
	}
	switch {
	case !slices.Contains(a.config.Servers, booking.Server):
		return booking, errors.New("unknown server")
	case !slices.Contains(a.config.Users, booking.Username):
		return booking, errors.New("unknown user")
	case !slices.Contains(a.config.Images, booking.Image):
		return booking, errors.New("unknown image")
	case booking.Purpose == "":
		return booking, errors.New("say what the server is for")
	case utf8.RuneCountInString(booking.Purpose) > maxPurposeLength:
		return booking, errors.New("the purpose is too long")
	}

	day := r.PostFormValue("day")
	startsAt, err := time.ParseInLocation(dayFormat+" 15:04", day+" "+r.PostFormValue("time"), a.location)
	if err != nil || startsAt.Minute() != 0 {
		return booking, errors.New("choose a day and a full hour")
	}
	currentHour := time.Now().Truncate(time.Hour)
	if startsAt.Before(currentHour) {
		return booking, errors.New("the start is in the past")
	}
	booking.StartsAt = startsAt

	if lastDay := r.PostFormValue("expected_end"); lastDay != "" {
		expectedEnd, err := time.ParseInLocation(dayFormat, lastDay, a.location)
		if err != nil {
			return booking, errors.New("choose a valid expected end")
		}
		if lastDay < day {
			return booking, errors.New("the expected end is before the start")
		}
		booking.ExpectedEnd = &expectedEnd
	}
	return booking, nil
}

func (a *App) changeBooking(newState string, change func(*Store, string, time.Time) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := change(a.store, id, time.Now()); err != nil {
			a.fail(w, err)
			return
		}
		slog.Info("booking "+newState, "id", id)
		w.WriteHeader(http.StatusNoContent)
	}
}

// fail explains a conflict to the user, and hides any other error.
func (a *App) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, errSlotTaken) || errors.Is(err, errChanged) {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	slog.Error("request failed", "error", err)
	http.Error(w, "something went wrong, try again", http.StatusInternalServerError)
}
