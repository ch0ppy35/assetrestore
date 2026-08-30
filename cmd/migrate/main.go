package main

import (
	"context"
	"flag"
	"fmt"
	"os"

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

	processed, migrated, err := s3util.MigrateRestoredBucket(context.Background(), cfg, *bucket)
	if err != nil {
		return err
	}

	fmt.Printf("scanned %s, found %d Glacier objects eligible for migration, migrated %d to %s\n", *bucket, processed, migrated, s3util.GlacierInstantRetrieval)
	return nil
}
