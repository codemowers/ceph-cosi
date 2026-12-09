package s3client

import (
	cosi "sigs.k8s.io/container-object-storage-interface/proto"
	"testing"
)

func TestReadOnlyDoesNotGrantWrites(t *testing.T) {
	actions, err := AccessActions(&cosi.DriverGrantBucketAccessRequest_AccessRequestedBucket{ObjectDataAccessMode: &cosi.AccessMode{Mode: cosi.AccessMode_READ_ONLY}})
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 4 {
		t.Fatalf("unexpected read actions: %v", actions)
	}
	for _, a := range actions {
		if a != GetObject && a != GetObjectVersion && a != ListBucket && a != ListBucketVersions {
			t.Fatalf("unexpected permission: %s", a)
		}
	}
}
func TestUnknownAccessModeRejected(t *testing.T) {
	_, err := AccessActions(&cosi.DriverGrantBucketAccessRequest_AccessRequestedBucket{ObjectDataAccessMode: &cosi.AccessMode{Mode: cosi.AccessMode_UNKNOWN}})
	if err == nil {
		t.Fatal("unknown mode accepted")
	}
}
func TestPolicyRetryReplacesStatement(t *testing.T) {
	p := NewBucketPolicy(*NewPolicyStatement().WithSID("access").Actions(GetObject))
	p.ModifyBucketPolicy(*NewPolicyStatement().WithSID("access").Actions(PutObject))
	if len(p.Statement) != 1 || p.Statement[0].Action[0] != PutObject {
		t.Fatalf("retry duplicated policy: %+v", p)
	}
}
