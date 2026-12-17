package rpckit

import (
	"errors"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/structpb"
)

// Request and response field helpers shared by the ConnectRPC adapters of every
// domain, so request parsing behaves identically.

// errInvalidID is the client-facing message of a malformed UUID field.
var errInvalidID = errors.New("invalid id")

// ParseUUID parses a required UUID request field, returning a Connect
// InvalidArgument error on failure.
func ParseUUID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, connect.NewError(connect.CodeInvalidArgument, errInvalidID)
	}
	return id, nil
}

// OptionalUUID parses an optional UUID request field: an empty string yields
// nil, a malformed one a Connect InvalidArgument error.
func OptionalUUID(raw string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	id, err := ParseUUID(raw)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// StructFromMap converts a map to a proto Struct, returning nil for an empty or
// non-JSON-representable map.
func StructFromMap(m map[string]any) *structpb.Struct {
	if len(m) == 0 {
		return nil
	}
	s, err := structpb.NewStruct(m)
	if err != nil {
		return nil
	}
	return s
}

// StructToMap converts a proto Struct to a Go map; nil stays nil.
func StructToMap(s *structpb.Struct) map[string]any {
	if s == nil {
		return nil
	}
	return s.AsMap()
}

// UUIDPtrString renders an optional id for the wire; nil becomes "".
func UUIDPtrString(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}
