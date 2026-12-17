package rpckit

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// TimestampOrNil returns a proto timestamp, or nil for the zero time.
func TimestampOrNil(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

// TimestampPtrOrNil returns a proto timestamp from a *time.Time, or nil.
func TimestampPtrOrNil(t *time.Time) *timestamppb.Timestamp {
	if t == nil || t.IsZero() {
		return nil
	}
	return timestamppb.New(*t)
}

// TimePtrFromProto converts a proto timestamp to a *time.Time (nil when unset).
func TimePtrFromProto(ts *timestamppb.Timestamp) *time.Time {
	if ts == nil {
		return nil
	}
	t := ts.AsTime()
	return &t
}
