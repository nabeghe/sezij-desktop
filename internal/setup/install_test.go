package setup

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"sezji/internal/win32"
)

func TestExtractPayloadFromFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "setup.exe")
	dst := filepath.Join(dir, "sezji.exe")

	stub := []byte("SETUP_STUB_BYTES")
	payload := append([]byte{'M', 'Z'}, bytes.Repeat([]byte{0xAB}, 128*1024+17)...)
	var sizeBuf [8]byte
	binary.LittleEndian.PutUint64(sizeBuf[:], uint64(len(payload)))

	combined := make([]byte, 0, len(stub)+len(payload)+PayloadTrailerSize)
	combined = append(combined, stub...)
	combined = append(combined, payload...)
	combined = append(combined, []byte(PayloadMagic)...)
	combined = append(combined, sizeBuf[:]...)

	if err := os.WriteFile(src, combined, 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}

	var lastProgress float32
	ok := ExtractPayloadFromFile(src, dst, 0.80, func(p float32) {
		if p < lastProgress {
			t.Errorf("progress went backwards: %f < %f", p, lastProgress)
		}
		lastProgress = p
	})
	if !ok {
		t.Fatalf("ExtractPayloadFromFile failed")
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read dst: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("extracted payload mismatch: len %d vs %d", len(got), len(payload))
	}
	if lastProgress < 0.799 {
		t.Errorf("final progress = %f, want ~0.80", lastProgress)
	}
}

func TestSplashWindowRender(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	splash := NewSplashWindow()
	if !splash.Create(win32.GetModuleHandle()) {
		t.Fatalf("SplashWindow.Create failed")
	}
	defer splash.Destroy()

	splash.alpha = 255.0
	splash.displayProgress = 0.65
	splash.updateWindowImage()
}

