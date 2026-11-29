package controller

import (
	"net/http"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// handleGRPCError maps a gRPC error to an HTTP response.
// It always writes a response; callers must return afterwards.
func handleGRPCError(w http.ResponseWriter, err error) {
	e, ok := status.FromError(err)
	if !ok {
		InternalError(w)
		return
	}
	m := e.Message()
	switch e.Code() {
	case codes.InvalidArgument:
		BadRequest(w, m)
	case codes.NotFound:
		NotFound(w, m)
	case codes.PermissionDenied:
		Forbidden(w, m)
	case codes.Unauthenticated:
		Unauthorized(w, m)
	case codes.AlreadyExists, codes.FailedPrecondition:
		AlreadyExists(w, m)
	case codes.OutOfRange:
		Gone(w, m)
	case codes.Unavailable:
		ServiceUnavailable(w)
	default:
		InternalError(w)
	}
}
