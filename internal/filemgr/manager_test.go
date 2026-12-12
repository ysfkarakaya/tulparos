package filemgr

import (
	"path/filepath"
	"testing"
)

func TestFileManagerCRUDZipAndTraversalGuard(t *testing.T) {
	root := t.TempDir()

	if err := WriteFile(root, "public_html/index.html", "<h1>TulparOS</h1>"); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	content, err := ReadFile(root, "public_html/index.html")
	if err != nil || content != "<h1>TulparOS</h1>" {
		t.Fatalf("ReadFile mismatch: %q err=%v", content, err)
	}

	// Path traversal attempt must resolve safely inside root, never outside.
	escaped, err := SafeJoin(root, "../../../../Windows/System32/drivers/etc/hosts")
	if err != nil {
		t.Fatalf("SafeJoin returned unexpected err: %v", err)
	}
	absRoot, _ := filepath.Abs(root)
	if len(escaped) <= len(absRoot) || escaped[:len(absRoot)] != absRoot {
		t.Fatalf("Path traversal escaped root! got=%s root=%s", escaped, absRoot)
	}

	// Zip & Unzip round-trip
	if err := Zip(root, "public_html", "site-backup.zip"); err != nil {
		t.Fatalf("Zip failed: %v", err)
	}
	if err := Unzip(root, "site-backup.zip", "restored"); err != nil {
		t.Fatalf("Unzip failed: %v", err)
	}
	restored, err := ReadFile(root, "restored/public_html/index.html")
	if err != nil || restored != "<h1>TulparOS</h1>" {
		t.Fatalf("Unzip content mismatch: %q err=%v", restored, err)
	}

	if err := Delete(root, ""); err == nil {
		t.Fatalf("must refuse deleting site root")
	}
}
