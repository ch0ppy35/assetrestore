package s3util

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

const GlacierInstantRetrieval = "GLACIER_IR"

var (
	ErrRestoreAlreadyInProgress = errors.New("restore already in progress")
	ErrObjectAlreadyRestored    = errors.New("object already restored")
)

type Object struct {
	Key          string
	Size         int64
	StorageClass string
	ETag         string
}

type RestoreStatus struct {
	Restored       bool
	Ongoing        bool
	RestoreExpires string
}

func IsGlacierStorageClass(storageClass string) bool {
	switch strings.ToUpper(strings.TrimSpace(storageClass)) {
	case "GLACIER", "DEEP_ARCHIVE":
		return true
	default:
		return false
	}
}

func ShouldRestoreObject(obj Object) bool {
	return IsGlacierStorageClass(obj.StorageClass)
}

func ShouldMigrateObject(obj Object, status RestoreStatus) bool {
	if IsGlacierStorageClass(obj.StorageClass) && status.Restored {
		return true
	}
	return false
}

// NewClient creates an S3 client using the supplied AWS configuration.
func NewClient(cfg aws.Config) *s3.Client {
	return s3.NewFromConfig(cfg)
}

// ListObjects returns all objects in a bucket.
//
// S3 returns objects in pages, so pagination is handled internally.
func ListObjects(
	ctx context.Context,
	client *s3.Client,
	bucket string,
) ([]Object, error) {
	var objects []Object

	paginator := s3.NewListObjectsV2Paginator(
		client,
		&s3.ListObjectsV2Input{
			Bucket: aws.String(bucket),
		},
	)

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("list objects: %w", err)
		}

		for _, obj := range page.Contents {
			objects = append(objects, Object{
				Key:          aws.ToString(obj.Key),
				Size:         aws.ToInt64(obj.Size),
				StorageClass: string(obj.StorageClass),
				ETag:         aws.ToString(obj.ETag),
			})
		}
	}

	return objects, nil
}

// HeadObject retrieves metadata for an object.
func HeadObject(
	ctx context.Context,
	client *s3.Client,
	bucket string,
	key string,
) (*s3.HeadObjectOutput, error) {
	output, err := client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("head object %q: %w", key, err)
	}

	return output, nil
}

// GetRestoreStatus checks the restore state of an archived object.
//
// S3 exposes restore information through the x-amz-restore header,
// which the Go SDK exposes as the Restore field.
//
// Examples:
//
//	ongoing-request="true"
//	ongoing-request="false", expiry-date="Fri, 29 Aug 2026 12:00:00 GMT"
func GetRestoreStatus(
	ctx context.Context,
	client *s3.Client,
	bucket string,
	key string,
) (RestoreStatus, error) {
	output, err := HeadObject(ctx, client, bucket, key)
	if err != nil {
		return RestoreStatus{}, err
	}

	if output.Restore == nil {
		return RestoreStatus{}, nil
	}

	restore := *output.Restore

	status := RestoreStatus{}

	if strings.Contains(restore, `ongoing-request="true"`) {
		status.Ongoing = true
		return status, nil
	}

	if strings.Contains(restore, `ongoing-request="false"`) {
		status.Restored = true
	}

	if idx := strings.Index(restore, `expiry-date="`); idx >= 0 {
		start := idx + len(`expiry-date="`)

		if end := strings.Index(restore[start:], `"`); end >= 0 {
			status.RestoreExpires = restore[start : start+end]
		}
	}

	return status, nil
}

// RestoreObject requests a temporary restore of an archived object.
func RestoreObject(
	ctx context.Context,
	client *s3.Client,
	bucket string,
	key string,
	days int32,
	tier string,
) error {
	input := &s3.RestoreObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		RestoreRequest: &types.RestoreRequest{
			Days: aws.Int32(days),
			GlacierJobParameters: &types.GlacierJobParameters{
				Tier: types.Tier(tier),
			},
		},
	}

	_, err := client.RestoreObject(ctx, input)
	if err == nil {
		return nil
	}

	var apiErr smithy.APIError

	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "RestoreAlreadyInProgress":
			return fmt.Errorf(
				"%w: %v",
				ErrRestoreAlreadyInProgress,
				err,
			)

		case "InvalidObjectState":
			return fmt.Errorf(
				"%w: %v",
				ErrObjectAlreadyRestored,
				err,
			)
		}
	}

	return fmt.Errorf("restore object %q: %w", key, err)
}

// CopyToGlacierInstant copies an object over itself while changing
// its storage class to Glacier Instant Retrieval.
//
// This performs the permanent migration:
//
//	GLACIER -> GLACIER_IR
func CopyToGlacierInstant(
	ctx context.Context,
	client *s3.Client,
	bucket string,
	key string,
) error {
	copySource := url.PathEscape(bucket + "/" + key)

	_, err := client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),

		CopySource: aws.String(copySource),

		StorageClass:      GlacierInstantRetrieval,
		MetadataDirective: "COPY",
	})
	if err != nil {
		return fmt.Errorf(
			"copy object %q to %s: %w",
			key,
			GlacierInstantRetrieval,
			err,
		)
	}

	return nil
}

// QueueBucketRestore lists Glacier-archived objects in a bucket and requests a
// restore for each one. This is phase 1: restore the objects and wait for AWS to
// finish the restore operation before moving to phase 2.
func QueueBucketRestore(
	ctx context.Context,
	cfg aws.Config,
	bucket string,
	restoreDays int32,
	restoreTier string,
) (int, error) {
	client := NewClient(cfg)
	objects, err := ListObjects(ctx, client, bucket)
	if err != nil {
		return 0, fmt.Errorf("list bucket %q: %w", bucket, err)
	}

	queued := 0
	for _, obj := range objects {
		if !ShouldRestoreObject(obj) {
			continue
		}

		status, err := GetRestoreStatus(ctx, client, bucket, obj.Key)
		if err != nil {
			return queued, fmt.Errorf("check restore status for %q: %w", obj.Key, err)
		}

		if status.Restored || status.Ongoing {
			continue
		}

		if err := RestoreObject(ctx, client, bucket, obj.Key, restoreDays, restoreTier); err != nil &&
			!errors.Is(err, ErrRestoreAlreadyInProgress) &&
			!errors.Is(err, ErrObjectAlreadyRestored) {
			return queued, fmt.Errorf("restore %q: %w", obj.Key, err)
		}

		queued++
	}

	return queued, nil
}

// MigrateRestoredBucket copies all objects in a bucket that are in Glacier storage
// class and already restored to Glacier Instant Retrieval. This is phase 2 and is
// meant to run only after the restore requests have completed.
func MigrateRestoredBucket(
	ctx context.Context,
	cfg aws.Config,
	bucket string,
) (int, int, error) {
	client := NewClient(cfg)
	objects, err := ListObjects(ctx, client, bucket)
	if err != nil {
		return 0, 0, fmt.Errorf("list bucket %q: %w", bucket, err)
	}

	processed := 0
	migrated := 0
	for _, obj := range objects {
		if !ShouldRestoreObject(obj) {
			continue
		}

		processed++
		status, err := GetRestoreStatus(ctx, client, bucket, obj.Key)
		if err != nil {
			return processed, migrated, fmt.Errorf("check restore status for %q: %w", obj.Key, err)
		}

		if !ShouldMigrateObject(obj, status) {
			continue
		}

		if err := CopyToGlacierInstant(ctx, client, bucket, obj.Key); err != nil {
			return processed, migrated, fmt.Errorf("migrate %q to %s: %w", obj.Key, GlacierInstantRetrieval, err)
		}
		migrated++
	}

	return processed, migrated, nil
}
