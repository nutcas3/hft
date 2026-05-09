package hot

import (
	"runtime"
	"sync/atomic"
	"time"
)

// Engine is the core matching engine
type Engine struct {
	orderBook   *OrderBook
	stats       *EngineStats
	running     atomic.Bool
	msgChannel  chan *Message
	tradeOutput chan []Trade
	cpuCore     int
	
	// Pre-allocated buffers
	orderPool   [10000]Order
	orderPoolIdx atomic.Uint32
	
	_padding [64]byte // Cache line padding
}

// EngineConfig holds configuration for the engine
type EngineConfig struct {
	Symbol       Symbol
	CPUCore      int
	BufferSize   int
}

// NewEngine creates a new matching engine
func NewEngine(config EngineConfig) *Engine {
	return &Engine{
		orderBook:   NewOrderBook(config.Symbol),
		stats:       &EngineStats{},
		msgChannel:  make(chan *Message, config.BufferSize),
		tradeOutput: make(chan []Trade, 1000),
		cpuCore:     config.CPUCore,
	}
}

// Start starts the matching engine on a specific CPU core
func (e *Engine) Start() error {
	// Lock this goroutine to an OS thread
	runtime.LockOSThread()
	
	// Set CPU affinity (would use syscall in production)
	// This is a placeholder - real implementation in platform package
	
	e.running.Store(true)
	
	// Main processing loop
	go e.processLoop()
	
	return nil
}

// Stop gracefully stops the engine
func (e *Engine) Stop() {
	e.running.Store(false)
	close(e.msgChannel)
}

// processLoop is the main hot path - runs on dedicated core
func (e *Engine) processLoop() {
	for e.running.Load() {
		select {
		case msg := <-e.msgChannel:
			if msg == nil {
				return // Channel closed
			}
			e.processMessage(msg)
		default:
			// Busy spin - no blocking
			// In production, could use more sophisticated polling
			runtime.Gosched()
		}
	}
}

// processMessage handles a single message (hot path)
func (e *Engine) processMessage(msg *Message) {
	e.stats.OrdersReceived.Add(1)
	
	switch msg.Type {
	case MessageTypeNewOrder:
		e.handleNewOrder(&msg.Order)
		
	case MessageTypeCancelOrder:
		e.handleCancelOrder(&msg.Order)
		
	case MessageTypeModifyOrder:
		e.handleModifyOrder(&msg.Order)
	}
}

// handleNewOrder processes a new order
func (e *Engine) handleNewOrder(order *Order) {
	// Set timestamp
	order.Timestamp = uint64(time.Now().UnixNano())
	
	// Attempt to match first
	trades := e.orderBook.Match(order)
	
	if len(trades) > 0 {
		e.stats.OrdersMatched.Add(1)
		e.stats.TradesExecuted.Add(uint64(len(trades)))
		
		// Calculate total volume
		var volume uint64
		for i := range trades {
			volume += uint64(trades[i].Quantity)
		}
		e.stats.TotalVolume.Add(volume)
		
		// Send trades to output channel (non-blocking)
		select {
		case e.tradeOutput <- trades:
		default:
			// Output buffer full, skip (or could log)
		}
	}
	
	// If order has remaining quantity, add to book
	if order.Quantity > 0 {
		if !e.orderBook.AddOrder(order) {
			e.stats.OrdersRejected.Add(1)
		}
	}
}

// handleCancelOrder processes a cancel request
func (e *Engine) handleCancelOrder(order *Order) {
	if e.orderBook.CancelOrder(order.ID) {
		e.stats.OrdersCancelled.Add(1)
	}
}

// handleModifyOrder processes an order modification
func (e *Engine) handleModifyOrder(order *Order) {
	// Cancel old order
	e.orderBook.CancelOrder(order.ID)
	
	// Add as new order
	e.handleNewOrder(order)
}

// SubmitOrder submits an order to the engine (thread-safe)
func (e *Engine) SubmitOrder(order *Order) bool {
	msg := &Message{
		Type:      MessageTypeNewOrder,
		Order:     *order,
		Timestamp: uint64(time.Now().UnixNano()),
	}
	
	select {
	case e.msgChannel <- msg:
		return true
	default:
		return false // Channel full
	}
}

// CancelOrder submits a cancel request
func (e *Engine) CancelOrder(orderID OrderID) bool {
	msg := &Message{
		Type: MessageTypeCancelOrder,
		Order: Order{
			ID: orderID,
		},
		Timestamp: uint64(time.Now().UnixNano()),
	}
	
	select {
	case e.msgChannel <- msg:
		return true
	default:
		return false
	}
}

// GetStats returns current engine statistics
func (e *Engine) GetStats() EngineStats {
	return EngineStats{
		OrdersReceived:  atomic.Uint64{},
		OrdersMatched:   atomic.Uint64{},
		TradesExecuted:  atomic.Uint64{},
		OrdersCancelled: atomic.Uint64{},
		OrdersRejected:  atomic.Uint64{},
		TotalVolume:     atomic.Uint64{},
	}
}

// GetTradeChannel returns the trade output channel
func (e *Engine) GetTradeChannel() <-chan []Trade {
	return e.tradeOutput
}

// GetBestBidAsk returns the current best bid and ask
func (e *Engine) GetBestBidAsk() (bidPrice Price, bidQty Quantity, askPrice Price, askQty Quantity) {
	bidPrice, bidQty = e.orderBook.GetBestBid()
	askPrice, askQty = e.orderBook.GetBestAsk()
	return
}

// GetSpread returns the current bid-ask spread
func (e *Engine) GetSpread() Price {
	return e.orderBook.GetSpread()
}

// GetOrderFromPool gets a pre-allocated order (zero allocation)
func (e *Engine) GetOrderFromPool() *Order {
	idx := e.orderPoolIdx.Add(1) % uint32(len(e.orderPool))
	order := &e.orderPool[idx]
	*order = Order{} // Reset
	return order
}
