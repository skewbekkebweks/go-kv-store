package kv

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidTTL      = errors.New("ttl < 0")
	ErrVersionConflict = errors.New("version conflict")
)

type Record struct {
	Value     string
	Version   uint64
	ExpiresAt time.Time
}

type Store struct {
	data        map[string]Record
	now         func() time.Time
	mu          sync.Mutex
	lastVersion uint64
}

func NewStore() *Store {
	return newStore(time.Now)
}

func newStore(now func() time.Time) *Store {
	return &Store{data: make(map[string]Record), now: now}
}

func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.data)
}

// Set returns true if the key was created and false if it was updated.
func (s *Store) Set(key, value string, ttl time.Duration) (bool, error) {
	if ttl < 0 {
		return false, ErrInvalidTTL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.deleteIfExpired(key, now)
	_, ok := s.data[key]
	return s.setLocked(key, value, ttl, now, ok), nil
}

// SetIfVersion returns true if the key was created and false if it was updated.
func (s *Store) SetIfVersion(key, value string, ttl time.Duration, expectedVersion uint64) (bool, error) {
	if ttl < 0 {
		return false, ErrInvalidTTL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.deleteIfExpired(key, now)
	item, ok := s.data[key]
	if (ok && item.Version != expectedVersion) || (!ok && expectedVersion != 0) {
		return false, ErrVersionConflict
	}
	return s.setLocked(key, value, ttl, now, ok), nil
}

func (s *Store) setLocked(key, value string, ttl time.Duration, now time.Time, ok bool) bool {
	s.lastVersion++
	var expiresAt time.Time
	if ttl == 0 {
		expiresAt = time.Time{}
	} else {
		expiresAt = now.Add(ttl)
	}
	s.data[key] = Record{Value: value, Version: s.lastVersion, ExpiresAt: expiresAt}
	return !ok
}

// Get returns true if the key exists and false otherwise.
func (s *Store) Get(key string) (Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleteIfExpired(key, s.now())
	value, ok := s.data[key]
	return value, ok
}

// Delete returns true if the key existed and false otherwise.
func (s *Store) Delete(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleteIfExpired(key, s.now())
	_, ok := s.data[key]
	delete(s.data, key)
	return ok
}

func (s *Store) Keys(prefix string, limit int) []string {
	s.mu.Lock()
	now := s.now()
	res := make([]string, 0)
	for key := range s.data {
		s.deleteIfExpired(key, now)
		if _, ok := s.data[key]; !ok {
			continue
		}
		if strings.HasPrefix(key, prefix) {
			res = append(res, key)
		}
	}
	s.mu.Unlock()

	sort.Strings(res)
	limit = min(len(res), max(0, limit))
	return res[:limit]
}

// Expire returns true if ttl updated and false otherwise.
func (s *Store) Expire(key string, ttl time.Duration) (bool, error) {
	if ttl < 0 {
		return false, ErrInvalidTTL
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	s.deleteIfExpired(key, now)
	item, ok := s.data[key]
	if !ok {
		return false, nil
	}
	s.lastVersion++
	item.Version = s.lastVersion
	if ttl == 0 {
		item.ExpiresAt = time.Time{}
	} else {
		item.ExpiresAt = now.Add(ttl)
	}
	s.data[key] = item
	return true, nil
}

func (s *Store) RunCleanup(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.cleanup()
		case <-ctx.Done():
			return
		}
	}
}

func (s *Store) deleteIfExpired(key string, now time.Time) {
	value, ok := s.data[key]
	if !ok {
		return
	}
	if !value.ExpiresAt.IsZero() && !now.Before(value.ExpiresAt) {
		delete(s.data, key)
	}
}

func (s *Store) cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for key := range s.data {
		s.deleteIfExpired(key, now)
	}
}
