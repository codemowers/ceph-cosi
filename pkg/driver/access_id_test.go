package driver

import (
	"context"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	cosi "sigs.k8s.io/container-object-storage-interface/proto"
	"testing"
)

func TestAccessIDStableBeforeGrant(t *testing.T) {
	s := &provisionerServer{}
	req := &cosi.DriverGenerateBucketAccessIdRequest{AccountName: "ba-123"}
	for i := 0; i < 2; i++ {
		res, err := s.DriverGenerateBucketAccessId(context.Background(), req)
		if err != nil || res.AccountId != "ba-123" {
			t.Fatalf("unstable ID: %v %v", res, err)
		}
	}
	_, err := s.DriverGenerateBucketAccessId(context.Background(), &cosi.DriverGenerateBucketAccessIdRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("empty ID: %v", err)
	}
}
