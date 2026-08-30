package s3util

import "testing"

func TestIsGlacierStorageClass(t *testing.T) {
	if !IsGlacierStorageClass("GLACIER") {
		t.Fatal("expected GLACIER to be recognized")
	}

	if IsGlacierStorageClass("GLACIER_IR") {
		t.Fatal("GLACIER_IR should not be treated as archived GLACIER")
	}

	if IsGlacierStorageClass("STANDARD") {
		t.Fatal("STANDARD should not be treated as archived GLACIER")
	}
}

func TestShouldRestoreObject(t *testing.T) {
	if !ShouldRestoreObject(Object{Key: "a.txt", StorageClass: "GLACIER"}) {
		t.Fatal("GLACIER object should be restored")
	}

	if ShouldRestoreObject(Object{Key: "a.txt", StorageClass: "GLACIER_IR"}) {
		t.Fatal("GLACIER_IR object should not be restored")
	}
}

func TestShouldMigrateObject(t *testing.T) {
	if !ShouldMigrateObject(Object{Key: "a.txt", StorageClass: "GLACIER"}, RestoreStatus{Restored: true}) {
		t.Fatal("restored Glacier object should be eligible for migration")
	}

	if ShouldMigrateObject(Object{Key: "a.txt", StorageClass: "GLACIER"}, RestoreStatus{}) {
		t.Fatal("not-yet-restored Glacier object should not be migrated")
	}

	if ShouldMigrateObject(Object{Key: "a.txt", StorageClass: "GLACIER_IR"}, RestoreStatus{Restored: true}) {
		t.Fatal("GLACIER_IR object should not be migrated again")
	}
}
