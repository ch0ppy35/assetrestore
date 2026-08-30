# AssetRestore

Small Go utility for a two-step S3 lifecycle change:

1. restore archived Glacier objects in a bucket
2. after AWS finishes the restore, migrate them to `GLACIER_IR`

## Why this is split into two phases

S3 Glacier restore requests are asynchronous. AWS can take several hours to fulfill them depending on object size, restore tier, and bucket load. A single command that waits in-process is not practical for an operator-driven workflow.

This tool intentionally separates the work:

- Phase 1: queue restore requests for all Glacier objects in the bucket
- Phase 2: once the objects are restored, run a follow-up command to move them to `GLACIER_IR`

## Commands

### Phase 1: restore all Glacier objects in a bucket

```bash
cd /workspaces/assetrestore
/usr/local/go/bin/go run ./cmd/restore \
  --bucket my-bucket \
  --region us-east-1 \
  --days 7 \
  --tier Standard
```

This scans the bucket, submits restore requests for archived objects, and exits immediately.

### Phase 2: migrate restored objects to Glacier Instant Retrieval

```bash
cd /workspaces/assetrestore
/usr/local/go/bin/go run ./cmd/migrate \
  --bucket my-bucket \
  --region us-east-1
```

This scans the bucket again and only copies objects that are already restored and still in a Glacier storage class to `GLACIER_IR`.

## Flags

- `-bucket`: S3 bucket name
- `-region`: AWS region; optional if already configured
- `-profile`: AWS profile to use; optional
- `-days`: restore retention window in days
- `-tier`: restore tier (`Standard`, `Bulk`, or `Expedited`)

## AWS setup

The tool uses the AWS SDK default config chain, so it will pick up credentials and config from:

- environment variables
- shared AWS config/profile files
- IAM roles

Example:

```bash
export AWS_PROFILE=my-profile
export AWS_REGION=us-east-1
```

## Notes

- Restoring archived objects incurs S3 restore charges.
- `GLACIER_IR` is a permanent storage-class change.
- Only objects that are actually restored are migrated in phase 2.
- The script skips objects that are already not in Glacier storage classes.
