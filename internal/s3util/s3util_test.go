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
