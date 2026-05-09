// +build linux

package platform

import (
	"fmt"
	"os"
	"unsafe"
	
	"golang.org/x/sys/unix"
)

// MmapStorage provides memory-mapped file storage
type MmapStorage struct {
	file *os.File
	data []byte
	size int64
}

// NewMmapStorage creates a new memory-mapped storage
func NewMmapStorage(path string, size int64) (*MmapStorage, error) {
	// Create or open file
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	
	// Get current file size
	stat, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}
	
	// Extend file if needed
	if stat.Size() < size {
		if err := file.Truncate(size); err != nil {
			file.Close()
			return nil, fmt.Errorf("failed to truncate file: %w", err)
		}
	}
	
	// Memory map the file
	data, err := unix.Mmap(
		int(file.Fd()),
		0,
		int(size),
		unix.PROT_READ|unix.PROT_WRITE,
		unix.MAP_SHARED,
	)
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to mmap file: %w", err)
	}
	
	// Advise kernel to keep in RAM
	if err := unix.Madvise(data, unix.MADV_WILLNEED); err != nil {
		unix.Munmap(data)
		file.Close()
		return nil, fmt.Errorf("failed to madvise: %w", err)
	}
	
	// Lock pages in memory (requires CAP_IPC_LOCK)
	_ = unix.Mlock(data) // Ignore error if no permission
	
	return &MmapStorage{
		file: file,
		data: data,
		size: size,
	}, nil
}

// Close unmaps and closes the storage
func (m *MmapStorage) Close() error {
	var firstErr error
	
	if m.data != nil {
		if err := unix.Munmap(m.data); err != nil && firstErr == nil {
			firstErr = err
		}
		m.data = nil
	}
	
	if m.file != nil {
		if err := m.file.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		m.file = nil
	}
	
	return firstErr
}

// Sync flushes changes to disk
func (m *MmapStorage) Sync() error {
	return unix.Msync(m.data, unix.MS_SYNC)
}

// SyncAsync flushes changes asynchronously
func (m *MmapStorage) SyncAsync() error {
	return unix.Msync(m.data, unix.MS_ASYNC)
}

// Data returns the raw byte slice
func (m *MmapStorage) Data() []byte {
	return m.data
}

// AsPointer returns an unsafe pointer to the mapped region
func (m *MmapStorage) AsPointer() unsafe.Pointer {
	if len(m.data) == 0 {
		return nil
	}
	return unsafe.Pointer(&m.data[0])
}

// Size returns the size of the mapped region
func (m *MmapStorage) Size() int64 {
	return m.size
}

// OverlayStruct overlays a struct onto the mmap region
// WARNING: This uses unsafe and requires exact size match
func OverlayStruct[T any](m *MmapStorage, offset int64) *T {
	if offset < 0 || offset >= m.size {
		return nil
	}
	
	ptr := unsafe.Pointer(&m.data[offset])
	return (*T)(ptr)
}

// UseHugePages attempts to use huge pages for the mapping
// This should be called before mmap
func UseHugePages(size int) ([]byte, error) {
	// MAP_HUGETLB requires huge pages to be configured
	data, err := unix.Mmap(
		-1,
		0,
		size,
		unix.PROT_READ|unix.PROT_WRITE,
		unix.MAP_PRIVATE|unix.MAP_ANONYMOUS|unix.MAP_HUGETLB,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to mmap with huge pages: %w", err)
	}
	
	return data, nil
}
