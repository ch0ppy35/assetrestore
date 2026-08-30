# AssetRestore

Small Go utility for restoring S3 objects archived in Glacier and moving them to the `GLACIER_IR` storage class.

## What it does

- scans a target S3 bucket for archived objects
- submits restore requests for `GLACIER` / `DEEP_ARCHIVE` objects
- waits for the restore to finish
- copies each restored object back into the same bucket with `GLACIER_IR`

This is useful when you want a lower-cost archive tier for old objects without losing the quick retrieval behavior of Glacier Instant Retrieval.

## Commands

### Bucket-wide migration

```bash
cd /workspaces/assetrestore
/usr/local/go/bin/go run ./cmd/migrate \
  --bucket my-bucket \
  --region us-east-1 \
  --days 7 \
  --tier Standard
```

### Single object restore

```bash
cd /workspaces/assetrestore
/usr/local/go/bin/go run ./cmd/restore \
  --bucket my-bucket \
  --key path/to/object.txt \
  --region us-east-1 \
  --days 7 \
  --tier Standard
```

## Flags

- `-bucket`: S3 bucket name
- `-region`: AWS region; optional if already configured
- `-profile`: AWS profile to use; optional
- `-days`: Restore retention window in days
- `-tier`: restore tier (`Standard`, `Bulk`, or `Expedited`)
- `-max-polls`: bucket-wide restore poll limit
- `-poll-interval`: delay between restore checks
- `-key`: object key for the single-file command

## AWS setup

The tool uses the AWS SDK default config chain, so it will pick up credentials and config from any of the usual sources:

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
- `GLACIER_IR` is a permanent storage-class change, so this is a migration step rather than a temporary copy.
- The bucket-wide command will skip objects that are already not in an archived storage class.
