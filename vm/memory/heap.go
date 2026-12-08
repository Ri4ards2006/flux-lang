// Package memory implements the flux VM's byte-level heap.
//
// Each Heap owns a fixed 1MB byte slice plus a tiny manual first-fit
// allocator with a 6-byte block header:
//
//	[0..4)   block data length (big-endian uint32)
//	[4]      IsAllocated flag (0 = free, 1 = allocated)
//	[5]      reserved / padding
//
// NewHeap installs a single free block at address 0 that covers every
// byte after the header. After that, Alloc walks the chain looking for
// the first free block big enough, splits off any leftover into a new
// free block, and returns the address that immediately follows the
// block's header.
//
// Package-level functions (Reset, Alloc, Free, IsAllocated) and RAM
// operate on a default Heap instance for backward compatibility.
package memory

import (
	"encoding/binary"
	"errors"
)

// RAMSize is the VM's virtual address space: 1 MB.
const RAMSize = 1024 * 1024

// HeaderSize is the per-block metadata preamble.
const HeaderSize = 6

// RAM is the default package-level virtual address space, backed by
// defaultHeap for backward-compatible callers.
var RAM [RAMSize]byte

// Heap encapsulates an isolated virtual address space for a single VM.
type Heap struct {
	RAM []byte
}

var defaultHeap = &Heap{RAM: RAM[:]}

func init() {
	defaultHeap.Reset()
}

// Errors returned by Alloc / Free.
var (
	ErrZeroAlloc = errors.New("memory: zero-size allocation is not allowed")
	ErrOOM       = errors.New("memory: out of memory")
)

// NewHeap allocates and initializes a fresh, isolated 1MB Heap.
func NewHeap() *Heap {
	h := &Heap{RAM: make([]byte, RAMSize)}
	h.Reset()
	return h
}

// Reset wipes the heap's RAM and installs a single free block at offset 0
// that covers every byte after the header.
func (h *Heap) Reset() {
	if len(h.RAM) < HeaderSize {
		h.RAM = make([]byte, RAMSize)
	}
	clear(h.RAM)
	binary.BigEndian.PutUint32(h.RAM[0:4], uint32(len(h.RAM))-HeaderSize)
	h.RAM[4] = 0 // free
}

// Alloc returns the address of the first byte of a freshly allocated
// block of the requested size. The address sits immediately after
// the block's 6-byte header. The call writes a new free block into
// any leftover large enough to host another header.
//
// Errors:
//   - ErrZeroAlloc when size == 0
//   - ErrOOM when no free block is large enough
func (h *Heap) Alloc(size uint32) (uint32, error) {
	if size == 0 {
		return 0, ErrZeroAlloc
	}
	if len(h.RAM) < HeaderSize {
		h.Reset()
	}

	ramSize := uint32(len(h.RAM))
	cursor := uint32(0)
	for cursor+HeaderSize <= ramSize {
		blkSize := binary.BigEndian.Uint32(h.RAM[cursor : cursor+4])
		blkAlloc := h.RAM[cursor+4]

		if blkAlloc == 0 && blkSize >= size {
			addr := cursor + HeaderSize

			// If there's leftover room for at least one more header,
			// shrink this block to the requested size and install a
			// fresh free block immediately after it. Otherwise keep
			// blkSize intact so the block chain stays aligned.
			if blkSize > size && blkSize-size >= HeaderSize {
				remainder := blkSize - size
				binary.BigEndian.PutUint32(h.RAM[cursor:cursor+4], size)
				newHdr := addr + size
				binary.BigEndian.PutUint32(h.RAM[newHdr:newHdr+4], remainder-HeaderSize)
				h.RAM[newHdr+4] = 0 // free
			}
			h.RAM[cursor+4] = 1
			return addr, nil
		}

		// Step forward to the next block in the chain.
		step := uint64(cursor) + uint64(HeaderSize) + uint64(blkSize)
		if step > uint64(ramSize) {
			break
		}
		cursor = uint32(step)
	}
	return 0, ErrOOM
}

// Free marks the block whose data starts at addr as free. The caller
// must pass back the same address Alloc returned; passing an address
// that doesn't lie just past a 6-byte header returns an invalid address
// error.
//
// An error is returned if the block has already been freed.
func (h *Heap) Free(addr uint32) error {
	if addr < HeaderSize || addr >= uint32(len(h.RAM)) {
		return errors.New("memory: invalid address")
	}
	hdr := addr - HeaderSize
	if h.RAM[hdr+4] == 0 {
		return errors.New("memory: double free")
	}
	h.RAM[hdr+4] = 0
	return nil
}

// IsAllocated reports whether the block at addr is currently marked
// allocated. Useful from tests and from VM debug paths.
func (h *Heap) IsAllocated(addr uint32) bool {
	if addr < HeaderSize || addr >= uint32(len(h.RAM)) {
		return false
	}
	return h.RAM[addr-HeaderSize+4] == 1
}

// Reset wipes the default package-level RAM and installs a single free
// block at offset 0. Kept for backward compatibility.
func Reset() {
	defaultHeap.Reset()
}

// Alloc allocates a block from the default package-level heap.
// Kept for backward compatibility.
func Alloc(size uint32) (uint32, error) {
	return defaultHeap.Alloc(size)
}

// Free frees a block in the default package-level heap.
// Kept for backward compatibility.
func Free(addr uint32) error {
	return defaultHeap.Free(addr)
}

// IsAllocated reports whether addr is allocated in the default
// package-level heap. Kept for backward compatibility.
func IsAllocated(addr uint32) bool {
	return defaultHeap.IsAllocated(addr)
}
