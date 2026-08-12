package kv

import (
	"context"
	"errors"
	"math"
	"math/rand"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSet(t *testing.T) {
	tests := []struct {
		name  string
		input string
		ret   bool
	}{
		{name: "Add new 1", input: "1", ret: true},
		{name: "Add existing 1", input: "1", ret: false},
	}

	s := NewStore()

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			ret, err := s.Set(test.input, "", 0)
			if err != nil {
				t.Fatalf("err != nil")
			}
			if ret != test.ret {
				t.Fatalf("%v != %v", ret, test.ret)
			}
		})
	}
}

func TestSetIfVersion(t *testing.T) {
	s := NewStore()
	ret, err := s.SetIfVersion("a", "123", 0, 0)
	if err != nil {
		t.Fatalf("err. expected: nil, actual: %v", err)
	}
	if !ret {
		t.Fatalf("ret. extected: true, actual: %t", ret)
	}

	ret, err = s.SetIfVersion("a", "123", 0, 0)
	if err != ErrVersionConflict {
		t.Fatalf("err. expected: \"version conflict\", actual: %v", err)
	}
	if ret {
		t.Fatalf("ret. extected: false, actual: %t", ret)
	}

	ret, err = s.SetIfVersion("a", "1234", 0, 1)
	if err != nil {
		t.Fatalf("err. expected: nil, actual: %v", err)
	}
	if ret {
		t.Fatalf("ret. extected: false, actual: %t", ret)
	}

	value, _ := s.Get("a")
	if value.Value != "1234" {
		t.Fatalf("value.Value. expected: \"1234\", actual: %s", value.Value)
	}
	if value.Version != 2 {
		t.Fatalf("value.Version. expected: 2, actual: %d", value.Version)
	}

	ret, err = s.SetIfVersion("a", "123", 0, 100)
	if err != ErrVersionConflict {
		t.Fatalf("err. expected: \"version conflict\", actual: %v", err)
	}
	if ret {
		t.Fatalf("ret. extected: false, actual: %t", ret)
	}
	if value, _ := s.Get("a"); value.Value != "1234" {
		t.Fatalf("value.Value. expected: \"1234\", actual: %s", value.Value)
	}

	ret, err = s.SetIfVersion("b", "123", 0, 1)
	if err != ErrVersionConflict {
		t.Fatalf("err. expected: \"version conflict\", actual: %v", err)
	}
	if ret {
		t.Fatalf("ret. extected: false, actual: %t", ret)
	}
	if _, ok := s.Get("b"); ok {
		t.Fatalf("ok. expected: false, actual: %t", ok)
	}
}

func TestSetIfVersionConcurrent(t *testing.T) {
	s := NewStore()
	s.Set("a", "123", 0)

	var (
		counterNilError        atomic.Int32
		counterVersionConflict atomic.Int32
		wg                     sync.WaitGroup
	)

	n := 10
	for i := 0; i < n; i++ {
		wg.Go(func() {
			_, err := s.SetIfVersion("a", "1234", 0, 1)
			if err == nil {
				counterNilError.Add(1)
			} else if errors.Is(err, ErrVersionConflict) {
				counterVersionConflict.Add(1)
			}
		})
	}
	wg.Wait()

	if counterNilError.Load() != 1 {
		t.Fatalf("counter. expected: 1, actual: %d", counterNilError.Load())
	}
	if counterVersionConflict.Load() != int32(n-1) {
		t.Fatalf("counter. expected: %d, actual: %d", n-1, counterVersionConflict.Load())
	}

	value, _ := s.Get("a")
	if value.Value != "1234" {
		t.Fatalf("value.Value. expected: \"1234\", actual: %s", value.Value)
	}
	if value.Version != 2 {
		t.Fatalf("value.Version. expected: 2, actual: %d", value.Version)
	}
}

func TestGet(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		output string
		ret    bool
	}{
		{name: "Get existing 1", input: "1", output: "123", ret: true},
		{name: "Get not-existent 2", input: "2", output: "", ret: false},
	}

	s := NewStore()
	s.Set("1", "123", 0)

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			output, ret := s.Get(test.input)
			if output.Value != test.output || ret != test.ret {
				t.Fatalf("(%v, %v) != (%v, %v)", output, ret, test.output, test.ret)
			}
		})
	}
}

func TestDelete(t *testing.T) {
	tests := []struct {
		name  string
		input string
		ret   bool
	}{
		{name: "Del existing 1", input: "1", ret: true},
		{name: "Del not-existent 2", input: "2", ret: false},
	}

	s := NewStore()
	s.Set("1", "123", 0)

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			ret := s.Delete(test.input)
			if ret != test.ret {
				t.Fatalf("%v != %v", ret, test.ret)
			}
			_, ok := s.Get(test.input)
			if ok {
				t.Fatalf("%v is existing after Delete", test.input)
			}
		})
	}
}

func TestKeys(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		limit  int
		output []string
	}{
		{name: "Get all sorted", prefix: "", limit: math.MaxInt, output: []string{"aaa", "abcaa", "abcbb", "abcde", "abdef"}},
		{name: "Get 0", prefix: "", limit: 0, output: []string{}},
		{name: "Get with prefix abc", prefix: "abc", limit: 2, output: []string{"abcaa", "abcbb"}},
	}

	s := NewStore()
	s.Set("aaa", "", 0)
	s.Set("abcde", "", 0)
	s.Set("abcaa", "", 0)
	s.Set("abcbb", "", 0)
	s.Set("abdef", "", 0)

	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			output := s.Keys(test.prefix, test.limit)
			if !slices.Equal(test.output, output) {
				t.Fatalf("expected: %v, actual: %v", test.output, output)
			}
		})
	}
}

func TestTTL(t *testing.T) {
	i := 0
	now := func() time.Time {
		return time.Time{}.Add(time.Duration(i) * time.Second)
	}
	s := newStore(now)

	s.Set("a", "123", time.Second)
	_, ok := s.Get("a")
	if !ok {
		t.Fatal("expected: exist, actual: !exist")
	}
	i += 1
	_, ok = s.Get("a")
	if ok {
		t.Fatal("expected: !exist, actual: exist")
	}
}

func TestExpire(t *testing.T) {
	i := 0
	now := func() time.Time {
		return time.Time{}.Add(time.Duration(i) * time.Second)
	}
	s := newStore(now)

	s.Set("a", "123", 2*time.Second)
	_, ok := s.Get("a")
	if !ok {
		t.Fatal("expected: exist, actual: !exist")
	}
	i += 1
	updated, err := s.Expire("a", 2*time.Second)
	if err != nil {
		t.Fatal("expected err == nil")
	}
	if !updated {
		t.Fatal("expected updated == true")
	}
	i += 2
	_, ok = s.Get("a")
	if ok {
		t.Fatal("expected: !exist, actual: exist")
	}
	updated, err = s.Expire("a", time.Second)
	if err != nil {
		t.Fatal("expected err == nil")
	}
	if updated {
		t.Fatal("expected updated == false")
	}
}

func TestConcurrentAccess(t *testing.T) {
	s := NewStore()

	keys := []string{"a", "b", "c", "d"}
	values := []string{"1", "2", "3", "4"}
	nGoroutines := 10

	var wg sync.WaitGroup

	for i := 0; i < nGoroutines; i++ {
		wg.Go(func() {
			for j := 0; j < 100; j++ {
				_, err := s.Set(keys[rand.Intn(len(keys))], values[rand.Intn(len(values))], 0)
				if err != nil {
					t.Errorf("expected err == nil. err=%v", err)
					return
				}
				s.Get(keys[rand.Intn(len(keys))])
				s.Delete(keys[rand.Intn(len(keys))])
				s.Keys(keys[rand.Intn(len(keys))], 1)
				s.Expire(keys[rand.Intn(len(keys))], 0)
			}
		})
	}

	wg.Wait()
}

func TestRunCleanupStopsOnCancel(t *testing.T) {
	s := NewStore()

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		s.RunCleanup(ctx, time.Second)
		close(done)
	}()

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatalf("RunCleanup didn't stop")
	}
}

func TestCleanup(t *testing.T) {
	i := 0
	now := func() time.Time {
		return time.Time{}.Add(time.Duration(i) * time.Second)
	}
	s := newStore(now)

	s.Set("a", "123", time.Second)
	s.Set("b", "123", 2*time.Second)
	s.Set("c", "123", 3*time.Second)
	i += 1
	s.cleanup()
	if len(s.data) != 2 {
		t.Fatalf("len(s.data). expected: 2, actual: %d", len(s.data))
	}
	i += 1
	s.cleanup()
	if len(s.data) != 1 {
		t.Fatalf("len(s.data). expected: 1, actual: %d", len(s.data))
	}
}
