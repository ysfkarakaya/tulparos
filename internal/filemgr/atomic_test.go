package filemgr

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestAtomicReplacement(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "original")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, r := range []io.Reader{strings.NewReader("excess"), iotest.ErrReader(io.ErrUnexpectedEOF)} {
		if _, err := SaveUpload(root, "", "original", r, 4); err == nil {
			t.Fatal("failed upload accepted")
		}
	}
	if _, err := replaceStream(path, strings.NewReader("x"), 4, 2); err == nil {
		t.Fatal("short member accepted")
	}
	z, err := os.Create(filepath.Join(root, "large.zip"))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(z)
	w, err := zw.Create("original")
	if err != nil {
		t.Fatal(err)
	}
	block := make([]byte, 1024*1024)
	for i := 0; i < 51; i++ {
		if _, err := w.Write(block); err != nil {
			t.Fatal(err)
		}
	}
	if zw.Close() != nil || z.Close() != nil || Unzip(root, "large.zip", "") == nil {
		t.Fatal("expected archive size rejection")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "old" {
		t.Fatal("original lost", err)
	}
	if _, err := replaceStream(path, strings.NewReader("abcd"), 4, 4); err != nil {
		t.Fatal(err)
	}
}
