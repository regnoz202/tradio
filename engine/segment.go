package engine

import (
	"errors"
	"fmt"
	"sort"
)

const (
	MinSplitSize   int64 = 1 << 20
	splitAlignment int64 = 64 << 10
	noOwner              = 0
)

type Segment struct {
	Start    int64
	Current  int64
	End      int64
	owner    int
	inflight int64
}

func (s *Segment) Remaining() int64 { return s.End - s.Current }

func (s *Segment) Done() bool { return s.Current >= s.End }

func (s *Segment) Owner() int { return s.owner }

type SegmentSet struct {
	size     int64
	segments []*Segment
}

type SegmentRange struct {
	Start   int64 `json:"start"`
	Current int64 `json:"current"`
	End     int64 `json:"end"`
}

func NewSegmentSet(size int64) *SegmentSet {
	return &SegmentSet{size: size, segments: []*Segment{{Start: 0, Current: 0, End: size}}}
}

func RestoreSegmentSet(size int64, ranges []SegmentRange) (*SegmentSet, error) {
	set := &SegmentSet{size: size}
	for _, r := range ranges {
		set.segments = append(set.segments, &Segment{Start: r.Start, Current: r.Current, End: r.End})
	}
	sort.Slice(set.segments, func(i, j int) bool { return set.segments[i].Start < set.segments[j].Start })
	if err := set.Check(); err != nil {
		return nil, fmt.Errorf("restore segments: %w", err)
	}
	return set, nil
}

func (s *SegmentSet) Segments() []*Segment { return s.segments }

func (s *SegmentSet) Claim(worker int) *Segment {
	if free := s.largestUnowned(); free != nil {
		free.owner = worker
		return free
	}
	return s.split(worker)
}

func (s *SegmentSet) largestUnowned() *Segment {
	var best *Segment
	for _, seg := range s.segments {
		if seg.owner == noOwner && !seg.Done() && (best == nil || seg.Remaining() > best.Remaining()) {
			best = seg
		}
	}
	return best
}

func (s *SegmentSet) split(worker int) *Segment {
	victimIndex, remaining := -1, int64(0)
	for i, seg := range s.segments {
		if r := seg.End - seg.Current - seg.inflight; r > remaining {
			victimIndex, remaining = i, r
		}
	}
	if victimIndex < 0 || remaining < 2*MinSplitSize {
		return nil
	}
	victim := s.segments[victimIndex]
	point := alignDown(victim.Current+victim.inflight+remaining/2, splitAlignment)
	created := &Segment{Start: point, Current: point, End: victim.End, owner: worker}
	victim.End = point
	s.segments = append(s.segments, nil)
	copy(s.segments[victimIndex+2:], s.segments[victimIndex+1:])
	s.segments[victimIndex+1] = created
	return created
}

func alignDown(value, alignment int64) int64 {
	return value - value%alignment
}

func (s *SegmentSet) Release(seg *Segment) {
	seg.owner = noOwner
	seg.inflight = 0
}

func (s *SegmentSet) Reserve(seg *Segment, n int64) (offset int64, granted int64) {
	granted = min(n, seg.End-seg.Current-seg.inflight)
	if granted <= 0 {
		return seg.Current + seg.inflight, 0
	}
	offset = seg.Current + seg.inflight
	seg.inflight += granted
	return offset, granted
}

func (s *SegmentSet) Commit(seg *Segment, reserved, written int64) {
	seg.inflight -= reserved
	seg.Current += written
}

func (s *SegmentSet) Downloaded() int64 {
	var total int64
	for _, seg := range s.segments {
		total += seg.Current - seg.Start
	}
	return total
}

func (s *SegmentSet) Done() bool {
	for _, seg := range s.segments {
		if !seg.Done() {
			return false
		}
	}
	return true
}

func (s *SegmentSet) HasUnownedWork() bool {
	return s.largestUnowned() != nil
}

func (s *SegmentSet) Ranges() []SegmentRange {
	out := make([]SegmentRange, len(s.segments))
	for i, seg := range s.segments {
		out[i] = SegmentRange{Start: seg.Start, Current: seg.Current, End: seg.End}
	}
	return out
}

var errSegmentInvariant = errors.New("segment invariant violated")

func (s *SegmentSet) Check() error {
	if len(s.segments) == 0 {
		return fmt.Errorf("%w: no segments", errSegmentInvariant)
	}
	expectedStart := int64(0)
	for i, seg := range s.segments {
		if seg.Start != expectedStart {
			return fmt.Errorf("%w: segment %d starts at %d, expected %d", errSegmentInvariant, i, seg.Start, expectedStart)
		}
		if seg.Start > seg.Current || seg.Current > seg.End {
			return fmt.Errorf("%w: segment %d has start %d current %d end %d", errSegmentInvariant, i, seg.Start, seg.Current, seg.End)
		}
		expectedStart = seg.End
	}
	if expectedStart != s.size {
		return fmt.Errorf("%w: segments end at %d, size is %d", errSegmentInvariant, expectedStart, s.size)
	}
	return nil
}
