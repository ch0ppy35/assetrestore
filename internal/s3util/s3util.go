package s3util

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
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
		RestoreRequest: &s3.RestoreObjectRequest{
			Days: aws.Int32(days),
			GlacierJobParameters: &s3.GlacierJobParameters{
				Tier: tier,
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
