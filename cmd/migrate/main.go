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
	days := flag.Int("days", 7, "How long to keep the restored object available")
	tier := flag.String("tier", "Standard", "Restore tier: Standard, Bulk, Expedited")
	maxPolls := flag.Int("max-polls", 120, "Max number of restore-status polls")
	pollInterval := flag.Duration("poll-interval", 30*time.Second, "Delay between restore-status polls")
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

	processed, restored, err := s3util.RunBucketRestore(
		context.Background(),
		cfg,
		*bucket,
		int32(*days),
		strings.TrimSpace(*tier),
		*maxPolls,
		*pollInterval,
	)
	if err != nil {
		return err
	}

	fmt.Printf("scanned bucket %s, processed %d Glacier objects, migrated %d to %s\n", *bucket, processed, restored, s3util.GlacierInstantRetrieval)
	return nil
}
