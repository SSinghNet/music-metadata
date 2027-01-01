package metadata

import (
	"log"
	"runtime/debug"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func Guard(work func() error) func() error {
	return func() (err error) {
		defer func() {
			if cause := recover(); cause != nil {
				log.Printf("panic: %v\n%s", cause, debug.Stack())
				err = status.Error(codes.Internal, "internal error")
			}
		}()
		return work()
	}
}
