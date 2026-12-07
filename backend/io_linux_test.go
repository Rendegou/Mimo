package backend

import "testing"

func TestProcIO(t *testing.T) {
	if v := parseIO("rchar: 25\nread_bytes: 4096\nwrite_bytes: 0\ncancelled_write_bytes: 5\n"); v == nil || *v != [2]uint64{4096, 0} {
		t.Fatal(v)
	}
	if parseIO("read_bytes: 5\ncancelled_write_bytes: 2\n") != nil {
		t.Fatal("unreadable was counted as zero")
	}
}
