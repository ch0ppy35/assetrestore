package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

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
	days := flag.Int("days", 7, "How long to keep the restored object available")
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

	queued, err := s3util.QueueBucketRestore(
		context.Background(),
		cfg,
		*bucket,
		int32(*days),
		strings.TrimSpace(*tier),
	)
	if err != nil {
		return err
	}

	fmt.Printf("queued %d Glacier objects in %s for restore. Wait for AWS to finish restoring them, then run the migrate command.\n", queued, *bucket)
	return nil
}
