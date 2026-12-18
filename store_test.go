package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	store, err := openStore(filepath.Join(t.TempDir(), "data", "bookings.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestBookingLifecycle(t *testing.T) {
	store := openTestStore(t)
	now := time.Now().Truncate(time.Hour)

	create := func(user string, start time.Time) error {
		return store.Create(booking(user, start))
	}
	idOf := func(user string) string {
		t.Helper()
		bookings, err := store.List()
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range bookings {
			if b.Username == user {
				return b.ID
			}
		}
		t.Fatalf("no booking of %s", user)
		return ""
	}
	expect := func(step string, got, want error) {
		t.Helper()
		if !errors.Is(got, want) {
			t.Fatalf("%s: got %v, want %v", step, got, want)
		}
	}

	// Created out of order on purpose
	expect("book a later time", create("second", now.Add(-time.Hour)), nil)
	expect("book", create("first", now.Add(-2*time.Hour)), nil)
	expect("book the same time", create("other", now.Add(-2*time.Hour)), errSlotTaken)

	expect("end a waiting booking", store.MarkDone(idOf("second"), now), errChanged)
	expect("cancel the active booking", store.Cancel(idOf("first"), now), errChanged)

	expect("end the active booking", store.MarkDone(idOf("first"), now), nil)
	expect("end it twice", store.MarkDone(idOf("first"), now), errChanged)
	expect("cancel the next one, now active", store.Cancel(idOf("second"), now), errChanged)
	expect("end the next one", store.MarkDone(idOf("second"), now), nil)

	expect("book tomorrow", create("third", now.AddDate(0, 0, 1)), nil)
	expect("end a planned booking", store.MarkDone(idOf("third"), now), errChanged)
	expect("cancel a planned booking", store.Cancel(idOf("third"), now), nil)

	bookings, err := store.List()
	if err != nil || len(bookings) != 2 {
		t.Errorf("got %d bookings (%v), want the 2 done ones", len(bookings), err)
	}
}
