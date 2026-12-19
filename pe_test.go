package main

import (
	"debug/pe"
	"encoding/binary"
	"os"
	"testing"
)

// Verify the actual release executable, not just the presence of the source icon.
func TestBuiltExecutableResources(t *testing.T) {
	path := os.Getenv("S3DRIVE_TEST_EXE")
	if path == "" {
		t.Skip("set S3DRIVE_TEST_EXE to the built executable")
	}
	f, err := pe.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h, ok := f.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || h.Subsystem != 2 {
		t.Fatal("not a Windows x64 GUI executable")
	}
	sec := f.Section(".rsrc")
	if sec == nil {
		t.Fatal("missing resources")
	}
	b, err := sec.Data()
	if err != nil {
		t.Fatal(err)
	}
	read16 := func(n uint32) uint16 { return binary.LittleEndian.Uint16(b[n : n+2]) }
	read32 := func(n uint32) uint32 { return binary.LittleEndian.Uint32(b[n : n+4]) }
	find := func(dir, id uint32) uint32 {
		t.Helper()
		n := uint32(read16(dir+12)) + uint32(read16(dir+14))
		for i := uint32(0); i < n; i++ {
			p := dir + 16 + 8*i
			if read32(p) == id {
				return read32(p+4) & 0x7fffffff
			}
		}
		t.Fatalf("missing resource ID %d", id)
		return 0
	}
	group := find(find(find(0, 14), 1), 1033)
	off := read32(group) - sec.VirtualAddress
	count := read16(off + 4)
	if count != 7 {
		t.Fatalf("expected seven icons, got %d", count)
	}
	icons := find(0, 3)
	for i := uint16(0); i < count; i++ {
		p := off + 6 + uint32(i)*14
		id := uint32(read16(p + 12))
		entry := find(find(icons, id), 1033)
		if read32(entry+4) != read32(p+8) {
			t.Fatal("icon size mismatch")
		}
		start := read32(entry) - sec.VirtualAddress
		if string(b[start:start+8]) != "\x89PNG\r\n\x1a\n" {
			t.Fatal("invalid PNG icon")
		}
	}
}
