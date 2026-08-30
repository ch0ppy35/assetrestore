package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"

	"assetrestore/internal/s3util"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	bucket := flag.String("bucket", "", "S3 bucket to scan")
	region := flag.String("region", "", "AWS region; optional if configured in your environment")
	profile := flag.String("profile", "", "AWS shared config profile; optional")
	key := flag.String("key", "", "Single object key to restore and migrate")
	days := flag.Int("days", 7, "The number of days to keep the restored object available")
	tier := flag.String("tier", "Standard", "Restore tier: Standard, Bulk, Expedited")
	flag.Parse()

	if *bucket == "" {
		return fmt.Errorf("-bucket is required")
	}

	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion(*region),
		config.WithSharedConfigProfile(*profile),
	)
	if err != nil {
		return fmt.Errorf("load aws config: %w", err)
	}

	client := s3util.NewClient(cfg)
	if *key == "" {
		return fmt.Errorf("-key is required unless you are using the bucket-wide migrate command")
	}

	status, err := s3util.GetRestoreStatus(context.Background(), client, *bucket, *key)
	if err != nil {
		return fmt.Errorf("check restore status: %w", err)
	}

	if !status.Restored && !status.Ongoing {
		if err := s3util.RestoreObject(context.Background(), client, *bucket, *key, int32(*days), strings.TrimSpace(*tier)); err != nil {
			return fmt.Errorf("restore object: %w", err)
		}
		fmt.Printf("requested restore for %s/%s\n", *bucket, *key)
	}

	for i := 0; i < 120; i++ {
		status, err = s3util.GetRestoreStatus(context.Background(), client, *bucket, *key)
		if err != nil {
			return fmt.Errorf("poll restore status: %w", err)
		}
		if status.Restored {
			break
		}
		if i == 119 {
			return fmt.Errorf("restore for %s/%s did not finish within expected time", *bucket, *key)
		}
		time.Sleep(30 * time.Second)
	}

	if err := s3util.CopyToGlacierInstant(context.Background(), client, *bucket, *key); err != nil {
		return fmt.Errorf("migrate object to %s: %w", s3util.GlacierInstantRetrieval, err)
	}

	fmt.Printf("completed migration for %s/%s to %s\n", *bucket, *key, s3util.GlacierInstantRetrieval)
	return nil
}
