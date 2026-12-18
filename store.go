package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

var (
	errSlotTaken = errors.New("this server is already booked from that time")
	errChanged   = errors.New("this booking has changed, reload the page")
)

// Store keeps the bookings in a JSON Lines file, one booking per line, in start order.
// Only one process may write to the file.
type Store struct {
	path string
	mu   sync.Mutex
}

// openStore creates the folder of the file if needed. It fails if the file cannot be read and
// written, such as in a container without its volume, rather than at the first booking.
func openStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	store := &Store{path: path}
	noChange := func(bookings []Booking) ([]Booking, error) { return bookings, nil }
	return store, store.update(noChange)
}

// List returns the bookings in start order.
func (s *Store) List() ([]Booking, error) {
	content, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var bookings []Booking
	for decoder := json.NewDecoder(bytes.NewReader(content)); ; {
		var b Booking
		err := decoder.Decode(&b)
		if err == io.EOF {
			return bookings, nil
		}
		if err != nil {
			return nil, err
		}
		bookings = append(bookings, b)
	}
}

func (s *Store) Create(b Booking) error {
	b.ID = rand.Text()
	return s.update(func(bookings []Booking) ([]Booking, error) {
		for _, other := range bookings {
			if other.Server == b.Server && other.EndedAt == nil && other.StartsAt.Equal(b.StartsAt) {
				return nil, errSlotTaken
			}
		}
		return append(bookings, b), nil
	})
}

// MarkDone ends the booking that has the server.
func (s *Store) MarkDone(id string, now time.Time) error {
	return s.update(func(bookings []Booking) ([]Booking, error) {
		i := indexOf(bookings, id)
		if i < 0 || stateOf(bookings, i, now) != Active {
			return nil, errChanged
		}
		bookings[i].EndedAt = &now
		return bookings, nil
	})
}

// Cancel removes a booking that never had the server.
func (s *Store) Cancel(id string, now time.Time) error {
	return s.update(func(bookings []Booking) ([]Booking, error) {
		i := indexOf(bookings, id)
		if i < 0 {
			return nil, errChanged
		}
		if state := stateOf(bookings, i, now); state != Planned && state != Waiting {
			return nil, errChanged
		}
		return slices.Delete(bookings, i, i+1), nil
	})
}

func indexOf(bookings []Booking, id string) int {
	return slices.IndexFunc(bookings, func(b Booking) bool { return b.ID == id })
}

// update applies a change to the file, or leaves it as it is if the change returns an error.
func (s *Store) update(change func([]Booking) ([]Booking, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	bookings, err := s.List()
	if err != nil {
		return err
	}
	bookings, err = change(bookings)
	if err != nil {
		return err
	}
	slices.SortStableFunc(bookings, func(a, b Booking) int { return a.StartsAt.Compare(b.StartsAt) })
	return s.write(bookings)
}

// write replaces the file in one step, so that a crash never leaves half a file.
func (s *Store) write(bookings []Booking) error {
	var content bytes.Buffer
	encoder := json.NewEncoder(&content)
	for _, b := range bookings {
		if err := encoder.Encode(b); err != nil {
			return err
		}
	}

	newPath := s.path + ".new"
	file, err := os.Create(newPath)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(content.Bytes())
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(newPath, s.path)
}
