package filemgr

import (
	"os"
	"path/filepath"
	"runtime"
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

func TestFileManagerBlocksSymlinkEscape(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "site")
	outsideDir := filepath.Join(parent, "outside")
	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outsideDir, 0o750); err != nil {
		t.Fatal(err)
	}
	secretFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("TOP-SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}

	// File symlink pointing outside root
	fileLink := filepath.Join(root, "leak.txt")
	if err := os.Symlink(secretFile, fileLink); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation requires elevated privilege on Windows: %v", err)
		}
		t.Fatal(err)
	}
	if _, err := ReadFile(root, "leak.txt"); err == nil {
		t.Fatalf("expected ReadFile via external symlink to be blocked")
	}
	if err := WriteFile(root, "leak.txt", "overwrite"); err == nil {
		t.Fatalf("expected WriteFile via external symlink to be blocked")
	}

	// Directory symlink pointing outside root
	dirLink := filepath.Join(root, "extdir")
	if err := os.Symlink(outsideDir, dirLink); err != nil {
		t.Fatal(err)
	}
	if _, err := SafeJoin(root, "extdir/secret.txt"); err == nil {
		t.Fatalf("expected SafeJoin through external directory symlink to be blocked")
	}
	if err := WriteFile(root, "extdir/newfile.txt", "pwned"); err == nil {
		t.Fatalf("expected WriteFile through external directory symlink to be blocked")
	}

	// Dangling symlink pointing outside root
	danglingLink := filepath.Join(root, "dangling.txt")
	if err := os.Symlink(filepath.Join(outsideDir, "created-outside.txt"), danglingLink); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(root, "dangling.txt", "pwned"); err == nil {
		t.Fatalf("expected WriteFile through dangling external symlink to be blocked")
	}
}
