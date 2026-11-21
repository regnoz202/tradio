package engine

import (
	"math/rand/v2"
	"testing"
)

func TestSplitPicksLargestRemaining(t *testing.T) {
	set := NewSegmentSet(100 << 20)
	first := set.Claim(1)
	if first == nil || first.Start != 0 || first.End != 100<<20 {
		t.Fatalf("first claim %+v", first)
	}
	second := set.Claim(2)
	if second.Start != 50<<20 || first.End != 50<<20 {
		t.Fatalf("split at %d", second.Start)
	}
	set.Commit(first, 0, 40<<20)
	third := set.Claim(3)
	if third.Start != 75<<20 {
		t.Fatalf("expected split of second segment, got start %d", third.Start)
	}
	if err := set.Check(); err != nil {
		t.Fatal(err)
	}
}

func TestSplitAlignment(t *testing.T) {
	set := NewSegmentSet(10<<20 + 12345)
	set.Claim(1)
	second := set.Claim(2)
	if second.Start%splitAlignment != 0 {
		t.Fatalf("split point %d not aligned", second.Start)
	}
}

func TestNoSplitBelowTwiceMinimum(t *testing.T) {
	set := NewSegmentSet(2*MinSplitSize - 1)
	set.Claim(1)
	if seg := set.Claim(2); seg != nil {
		t.Fatalf("unexpected split %+v", seg)
	}
	set = NewSegmentSet(2 * MinSplitSize)
	set.Claim(1)
	if seg := set.Claim(2); seg == nil || seg.End-seg.Start != MinSplitSize {
		t.Fatalf("expected split of exactly %d, got %+v", MinSplitSize, seg)
	}
}

func TestSplitAccountsForInflightBytes(t *testing.T) {
	set := NewSegmentSet(4 << 20)
	seg := set.Claim(1)
	offset, granted := set.Reserve(seg, 256<<10)
	if offset != 0 || granted != 256<<10 {
		t.Fatalf("reserve %d %d", offset, granted)
	}
	other := set.Claim(2)
	if other.Start < 256<<10 {
		t.Fatalf("split inside in-flight write: %d", other.Start)
	}
	set.Commit(seg, granted, granted)
	if seg.Current != 256<<10 {
		t.Fatalf("current %d", seg.Current)
	}
}

func TestReleasedSegmentIsClaimedFirst(t *testing.T) {
	set := NewSegmentSet(8 << 20)
	a := set.Claim(1)
	set.Claim(2)
	set.Release(a)
	if got := set.Claim(3); got != a || got.Owner() != 3 {
		t.Fatalf("released segment not reused: %+v", got)
	}
	if !set.HasUnownedWork() == true && set.largestUnowned() != nil {
		t.Fatal("unexpected unowned work")
	}
}

func TestRestoreSegmentSetValidates(t *testing.T) {
	if _, err := RestoreSegmentSet(10, []SegmentRange{{0, 5, 5}, {5, 7, 10}}); err != nil {
		t.Fatal(err)
	}
	bad := [][]SegmentRange{
		{{0, 5, 5}, {6, 6, 10}},
		{{0, 6, 5}, {5, 5, 10}},
		{{0, 0, 5}},
		{},
	}
	for _, ranges := range bad {
		if _, err := RestoreSegmentSet(10, ranges); err == nil {
			t.Fatalf("accepted %+v", ranges)
		}
	}
}

func FuzzSegmentSet(f *testing.F) {
	f.Add(uint64(1), int64(64<<20), 200)
	f.Add(uint64(7), int64(3<<20+5), 50)
	f.Add(uint64(9), int64(1), 10)
	f.Fuzz(func(t *testing.T, seed uint64, size int64, steps int) {
		if size <= 0 || size > 1<<40 || steps <= 0 || steps > 2000 {
			t.Skip()
		}
		runSegmentOperations(t, seed, size, steps)
	})
}

func runSegmentOperations(t *testing.T, seed uint64, size int64, steps int) {
	rng := rand.New(rand.NewPCG(seed, 3))
	set := NewSegmentSet(size)
	owned := map[int]*Segment{}
	previous := map[*Segment]int64{}
	for step := 0; step < steps; step++ {
		worker := 1 + rng.IntN(8)
		seg := owned[worker]
		switch op := rng.IntN(4); {
		case op == 0 && seg == nil:
			if claimed := set.Claim(worker); claimed != nil {
				owned[worker] = claimed
			}
		case op == 1 && seg != nil:
			_, granted := set.Reserve(seg, 1+rng.Int64N(512<<10))
			written := granted
			if rng.IntN(5) == 0 {
				written = granted / 2
			}
			set.Commit(seg, granted, written)
		case op == 2 && seg != nil:
			set.Release(seg)
			delete(owned, worker)
		case op == 3 && seg != nil && seg.Done():
			delete(owned, worker)
			set.Release(seg)
		}
		assertSegmentInvariants(t, set, previous)
	}
}

func assertSegmentInvariants(t *testing.T, set *SegmentSet, previous map[*Segment]int64) {
	t.Helper()
	if err := set.Check(); err != nil {
		t.Fatal(err)
	}
	owners := map[int]bool{}
	for _, seg := range set.Segments() {
		if seg.owner != noOwner {
			if owners[seg.owner] {
				t.Fatalf("worker %d owns two segments", seg.owner)
			}
			owners[seg.owner] = true
		}
		if seg.Current < previous[seg] {
			t.Fatalf("current moved backwards")
		}
		previous[seg] = seg.Current
	}
}
