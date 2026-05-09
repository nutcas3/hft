package hot

import (
	"sync/atomic"
	"unsafe"
)

// Core types - no strings, fixed-size only
type Symbol [8]byte
type OrderID uint64
type Price uint64    // Fixed-point: actual price * 1e8
type Quantity uint32
type UserID uint64

type Side uint8

const (
	SideBuy Side = iota
	SideSell
)

type OrderType uint8

const (
	OrderTypeLimit OrderType = iota
	OrderTypeMarket
)

// Order represents a trading order
// Size: 64 bytes (cache-line aligned)
type Order struct {
	ID        OrderID
	UserID    UserID
	Symbol    Symbol
	Price     Price
	Quantity  Quantity
	Side      Side
	Type      OrderType
	Timestamp uint64
	_         [6]byte // Padding to 64 bytes
}

// PriceLevel represents all orders at a specific price
// Fixed-size array, no pointers for cache efficiency
type PriceLevel struct {
	Price      Price
	TotalQty   Quantity
	OrderCount uint16
	_          [2]byte      // Padding
	Orders     [32]OrderID  // Fixed-size, no allocations
}

// Trade represents an executed trade
type Trade struct {
	BuyOrderID  OrderID
	SellOrderID OrderID
	Price       Price
	Quantity    Quantity
	Timestamp   uint64
}

// Message types for communication
type MessageType uint8

const (
	MessageTypeNewOrder MessageType = iota
	MessageTypeCancelOrder
	MessageTypeModifyOrder
)

type Message struct {
	Type      MessageType
	Order     Order
	Timestamp uint64
}

// Statistics tracking (atomic counters)
type EngineStats struct {
	OrdersReceived    atomic.Uint64
	OrdersMatched     atomic.Uint64
	TradesExecuted    atomic.Uint64
	OrdersCancelled   atomic.Uint64
	OrdersRejected    atomic.Uint64
	TotalVolume       atomic.Uint64
	_                 [64]byte // Cache line padding
}

// Helper functions
func NewSymbol(s string) Symbol {
	var sym Symbol
	copy(sym[:], s)
	return sym
}

func (s Symbol) String() string {
	// Find null terminator
	for i, b := range s {
		if b == 0 {
			return string(s[:i])
		}
	}
	return string(s[:])
}

// Ensure structs are properly sized
func init() {
	if unsafe.Sizeof(Order{}) != 64 {
		panic("Order struct must be exactly 64 bytes")
	}
}
