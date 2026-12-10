package s3client

import (
	"fmt"
	cosi "sigs.k8s.io/container-object-storage-interface/proto"
)

// AccessActions maps v1alpha2 modes to data/tag actions, never administrative rights.
// ANY grants nothing. All three access modes are required by the v1alpha2 RPC.
func AccessActions(b *cosi.DriverGrantBucketAccessRequest_AccessRequestedBucket) ([]action, error) {
	var out []action
	add := func(mode *cosi.AccessMode, read, write []action) error {
		if mode == nil {
			return fmt.Errorf("access mode is required")
		}
		switch mode.Mode {
		case cosi.AccessMode_ANY:
		case cosi.AccessMode_READ_ONLY:
			out = append(out, read...)
		case cosi.AccessMode_WRITE_ONLY:
			out = append(out, write...)
		case cosi.AccessMode_READ_WRITE:
			out = append(out, read...)
			out = append(out, write...)
		default:
			return fmt.Errorf("unsupported access mode %v", mode.Mode)
		}
		return nil
	}
	if err := add(b.GetObjectDataAccessMode(), []action{GetObject, GetObjectVersion, ListBucket, ListBucketVersions}, []action{PutObject, DeleteObject, DeleteObjectVersion, AbortMultipartUpload, ListMultipartUploadParts, "s3:ListBucketMultipartUploads"}); err != nil {
		return nil, err
	}
	if err := add(b.GetObjectMetadataAccessMode(), []action{"s3:GetObjectTagging", "s3:GetObjectVersionTagging"}, []action{"s3:PutObjectTagging", "s3:PutObjectVersionTagging", "s3:DeleteObjectTagging", "s3:DeleteObjectVersionTagging"}); err != nil {
		return nil, err
	}
	if err := add(b.GetBucketMetadataAccessMode(), []action{GetBucketTagging}, []action{PutBucketTagging}); err != nil {
		return nil, err
	}
	return out, nil
}
