package memory

import (
	"sync"
	"testing"
)

// TestAllocFreeCycle is the headline test: a single Alloc + Free
// round trip must succeed without panicking.
func TestAllocFreeCycle(t *testing.T) {
	Reset()

	addr, err := Alloc(64)
	if err != nil {
		t.Fatalf("Alloc(64): unexpected error: %v", err)
	}
	if addr == 0 {
		t.Fatalf("Alloc(64): got address 0, want non-zero")
	}
	if !IsAllocated(addr) {
		t.Errorf("Alloc(64): block at %d is not marked allocated", addr)
	}

	if err := Free(addr); err != nil {
		t.Fatalf("Free(addr): unexpected error: %v", err)
	}
	if IsAllocated(addr) {
		t.Errorf("Free(addr): block at %d still marked allocated", addr)
	}
}

// TestAllocZeroSize verifies that requesting zero bytes is rejected
// rather than silently returning a useless block.
func TestAllocZeroSize(t *testing.T) {
	Reset()
	if _, err := Alloc(0); err == nil {
		t.Errorf("Alloc(0): expected error, got nil")
	}
}

// TestAllocOOM verifies that asking for more memory than RAM can
// hold fails cleanly with ErrOOM.
func TestAllocOOM(t *testing.T) {
	Reset()
	if _, err := Alloc(uint32(RAMSize)); err == nil {
		t.Errorf("Alloc(RAMSize): expected error, got nil")
	}
}

// TestAllocRemainderSmallerThanHeaderPreservesChain verifies that
// reusing a free block whose leftover is smaller than HeaderSize does
// not shrink the block's recorded size and corrupt the heap chain.
func TestAllocRemainderSmallerThanHeaderPreservesChain(t *testing.T) {
	Reset()

	a, err := Alloc(10)
	if err != nil {
		t.Fatalf("Alloc(10): %v", err)
	}
	b, err := Alloc(16)
	if err != nil {
		t.Fatalf("Alloc(16): %v", err)
	}
	// Fill B with sentinel bytes to ensure later allocations do not overlap it.
	for i := uint32(0); i < 16; i++ {
		RAM[b+i] = 0xAA
	}

	if err := Free(a); err != nil {
		t.Fatalf("Free(a): %v", err)
	}

	// Reallocate 8 bytes into the 10-byte free slot (remainder = 2 < HeaderSize).
	a2, err := Alloc(8)
	if err != nil {
		t.Fatalf("Alloc(8): %v", err)
	}
	if a2 != a {
		t.Fatalf("expected first-fit reuse of %d, got %d", a, a2)
	}

	// Allocate C after B: walking the chain must step cleanly past B.
	c, err := Alloc(24)
	if err != nil {
		t.Fatalf("Alloc(24): %v", err)
	}
	if c < b+16+HeaderSize {
		t.Fatalf("Alloc(24) overlapped block B: c=%d, b_end=%d", c, b+16)
	}
	if !IsAllocated(b) {
		t.Errorf("block B at %d should still be allocated", b)
	}
	for i := uint32(0); i < 16; i++ {
		if RAM[b+i] != 0xAA {
			t.Fatalf("block B corrupted at offset %d: got 0x%02x", i, RAM[b+i])
		}
	}
}

// TestFreeInvalidAddressAndDoubleFree verifies heap safety errors.
func TestFreeInvalidAddressAndDoubleFree(t *testing.T) {
	Reset()

	if err := Free(0); err == nil {
		t.Errorf("Free(0): expected invalid address error, got nil")
	}
	if err := Free(RAMSize); err == nil {
		t.Errorf("Free(RAMSize): expected invalid address error, got nil")
	}

	addr, err := Alloc(16)
	if err != nil {
		t.Fatalf("Alloc(16): %v", err)
	}
	if err := Free(addr); err != nil {
		t.Fatalf("first Free: %v", err)
	}
	if err := Free(addr); err == nil {
		t.Errorf("second Free: expected double free error, got nil")
	}
}

// TestHeap_IsolatedInstances verifies that independent Heap instances
// do not share state or interfere with each other or the package-level RAM.
func TestHeap_IsolatedInstances(t *testing.T) {
	h1 := NewHeap()
	h2 := NewHeap()

	a1, err := h1.Alloc(32)
	if err != nil {
		t.Fatalf("h1.Alloc(32): %v", err)
	}
	a2, err := h2.Alloc(32)
	if err != nil {
		t.Fatalf("h2.Alloc(32): %v", err)
	}
	if a1 != a2 {
		t.Fatalf("expected identical first-block address on fresh heaps, got %d vs %d", a1, a2)
	}

	h1.RAM[a1] = 0x11
	h2.RAM[a2] = 0x22

	if h1.RAM[a1] != 0x11 {
		t.Errorf("h1.RAM[%d] corrupted by h2 write: got 0x%02x, want 0x11", a1, h1.RAM[a1])
	}
	if err := h1.Free(a1); err != nil {
		t.Fatalf("h1.Free: %v", err)
	}
	if !h2.IsAllocated(a2) {
		t.Errorf("h1.Free affected h2 allocation state")
	}
}

// TestHeap_ConcurrentIndependentHeaps exercises multiple Heap instances
// concurrently across goroutines to verify race-free isolation.
func TestHeap_ConcurrentIndependentHeaps(t *testing.T) {
	const workers = 16
	const iters = 100

	var wg sync.WaitGroup
	wg.Add(workers)
	for id := 0; id < workers; id++ {
		id := id
		go func() {
			defer wg.Done()
			h := NewHeap()
			sentinel := byte(id + 1)
			for i := 0; i < iters; i++ {
				addr, err := h.Alloc(64)
				if err != nil {
					t.Errorf("worker %d iter %d: Alloc failed: %v", id, i, err)
					return
				}
				for j := uint32(0); j < 64; j++ {
					h.RAM[addr+j] = sentinel
				}
				for j := uint32(0); j < 64; j++ {
					if h.RAM[addr+j] != sentinel {
						t.Errorf("worker %d iter %d: byte %d corrupted: got 0x%02x want 0x%02x", id, i, j, h.RAM[addr+j], sentinel)
						return
					}
				}
				if err := h.Free(addr); err != nil {
					t.Errorf("worker %d iter %d: Free failed: %v", id, i, err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
