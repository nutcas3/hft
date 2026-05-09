package disruptor

import (
	"sync/atomic"
	"runtime"
)

// RingBuffer is a lock-free, fixed-size ring buffer
// Based on LMAX Disruptor pattern
type RingBuffer struct {
	buffer   []interface{}
	size     int64
	mask     int64
	
	// Sequence counters (atomic)
	writerSeq atomic.Int64
	readerSeq atomic.Int64
	
	_padding1 [56]byte // Cache line padding after writerSeq
	_padding2 [56]byte // Cache line padding after readerSeq
}

// NewRingBuffer creates a new ring buffer
// size must be a power of 2
func NewRingBuffer(size int) *RingBuffer {
	if size <= 0 || (size&(size-1)) != 0 {
		panic("size must be a power of 2")
	}
	
	rb := &RingBuffer{
		buffer: make([]interface{}, size),
		size:   int64(size),
		mask:   int64(size - 1),
	}
	
	rb.writerSeq.Store(-1)
	rb.readerSeq.Store(-1)
	
	return rb
}

// Put adds an item to the buffer
// Returns true if successful, false if buffer is full
func (rb *RingBuffer) Put(item interface{}) bool {
	// Get current writer sequence
	currentWrite := rb.writerSeq.Load()
	nextWrite := currentWrite + 1
	
	// Check if buffer is full
	if nextWrite-rb.readerSeq.Load() >= rb.size {
		return false // Buffer full
	}
	
	// Try to claim the sequence
	if !rb.writerSeq.CompareAndSwap(currentWrite, nextWrite) {
		return false // Someone else claimed it
	}
	
	// Write to buffer
	index := nextWrite & rb.mask
	rb.buffer[index] = item
	
	return true
}

// Get retrieves an item from the buffer
// Returns nil if buffer is empty
func (rb *RingBuffer) Get() interface{} {
	// Get current reader sequence
	currentRead := rb.readerSeq.Load()
	nextRead := currentRead + 1
	
	// Check if buffer is empty
	if nextRead > rb.writerSeq.Load() {
		return nil // Buffer empty
	}
	
	// Try to claim the sequence
	if !rb.readerSeq.CompareAndSwap(currentRead, nextRead) {
		return nil // Someone else claimed it
	}
	
	// Read from buffer
	index := nextRead & rb.mask
	item := rb.buffer[index]
	rb.buffer[index] = nil // Clear reference
	
	return item
}

// TryGet attempts to get an item with spinning
func (rb *RingBuffer) TryGet(maxSpins int) interface{} {
	for i := 0; i < maxSpins; i++ {
		if item := rb.Get(); item != nil {
			return item
		}
		runtime.Gosched()
	}
	return nil
}

// Size returns the buffer size
func (rb *RingBuffer) Size() int {
	return int(rb.size)
}

// Available returns the number of items available to read
func (rb *RingBuffer) Available() int {
	write := rb.writerSeq.Load()
	read := rb.readerSeq.Load()
	return int(write - read)
}

// Remaining returns the remaining capacity
func (rb *RingBuffer) Remaining() int {
	return int(rb.size) - rb.Available()
}

// IsEmpty returns true if buffer is empty
func (rb *RingBuffer) IsEmpty() bool {
	return rb.writerSeq.Load() <= rb.readerSeq.Load()
}

// IsFull returns true if buffer is full
func (rb *RingBuffer) IsFull() bool {
	return rb.writerSeq.Load()-rb.readerSeq.Load() >= rb.size
}

// MultiWriterRingBuffer is a ring buffer supporting multiple concurrent writers
type MultiWriterRingBuffer struct {
	*RingBuffer
	claimSeq atomic.Int64
}

// NewMultiWriterRingBuffer creates a new multi-writer ring buffer
func NewMultiWriterRingBuffer(size int) *MultiWriterRingBuffer {
	return &MultiWriterRingBuffer{
		RingBuffer: NewRingBuffer(size),
	}
}

// Put adds an item with multiple writer support
func (rb *MultiWriterRingBuffer) Put(item interface{}) bool {
	for {
		// Claim a sequence
		currentClaim := rb.claimSeq.Load()
		nextClaim := currentClaim + 1
		
		// Check if buffer would be full
		if nextClaim-rb.readerSeq.Load() >= rb.size {
			return false
		}
		
		// Try to claim
		if !rb.claimSeq.CompareAndSwap(currentClaim, nextClaim) {
			continue // Retry
		}
		
		// Wait for previous writes to complete
		for rb.writerSeq.Load() < currentClaim {
			runtime.Gosched()
		}
		
		// Write to buffer
		index := nextClaim & rb.mask
		rb.buffer[index] = item
		
		// Publish
		rb.writerSeq.Store(nextClaim)
		
		return true
	}
}
