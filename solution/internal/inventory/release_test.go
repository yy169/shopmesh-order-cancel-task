package inventory

import (
	"errors"
	"testing"
)

func TestReleaseActiveAndCommittedOnce(t *testing.T) {
	s := NewStore(seed())
	r, _, _ := s.Reserve("o1", []Line{{"A", 2}})
	for i := 0; i < 2; i++ {
		got, err := s.Release(r.ID)
		if err != nil || got.Status != StatusReleased || got.ReleasedFrom != StatusActive {
			t.Fatalf("release %d: %+v %v", i, got, err)
		}
	}
	if a, _ := s.Item("A"); a.Reserved != 0 || a.OnHand != 5 {
		t.Fatalf("after active release: %+v", a)
	}
	if _, err := s.Commit(r.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("commit after release: %v", err)
	}
	r2, _, _ := s.Reserve("o2", []Line{{"A", 3}})
	s.Commit(r2.ID)
	s.Release(r2.ID)
	s.Release(r2.ID)
	if a, _ := s.Item("A"); a.Reserved != 0 || a.OnHand != 5 {
		t.Fatalf("after committed release: %+v", a)
	}
	if _, err := s.Release("nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
