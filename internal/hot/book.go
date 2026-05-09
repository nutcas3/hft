package hot

import (
	"sync/atomic"
)

const (
	MaxPriceLevels = 100000  // Support 100k price levels
	TickSize       = 100     // 0.01 if using fixed-point * 1e8
	MaxOrders      = 1000000 // 1M max active orders
)

// OrderBook - Cache-optimized, zero-allocation design
type OrderBook struct {
	Symbol Symbol
	
	// Contiguous arrays for cache efficiency
	BidLevels [MaxPriceLevels]PriceLevel
	AskLevels [MaxPriceLevels]PriceLevel
	
	// Index tracking (atomic for lock-free reads)
	MinBidIdx atomic.Int32
	MaxBidIdx atomic.Int32
	MinAskIdx atomic.Int32
	MaxAskIdx atomic.Int32
	
	// Order storage - fixed-size hash map (order ID mod array size)
	Orders [MaxOrders]Order
	
	// Trade buffer (pre-allocated, reused)
	tradeBuffer [1000]Trade
	tradeCount  int
	
	_padding [64]byte // Cache line padding
}

// NewOrderBook creates a new order book
func NewOrderBook(symbol Symbol) *OrderBook {
	book := &OrderBook{
		Symbol: symbol,
	}
	book.MinBidIdx.Store(MaxPriceLevels)
	book.MaxBidIdx.Store(-1)
	book.MinAskIdx.Store(MaxPriceLevels)
	book.MaxAskIdx.Store(-1)
	return book
}

// priceToIndex converts price to array index (O(1))
func (b *OrderBook) priceToIndex(price Price) int32 {
	return int32(price / TickSize)
}

// AddOrder adds an order to the book (zero allocation)
func (b *OrderBook) AddOrder(order *Order) bool {
	idx := b.priceToIndex(order.Price)
	
	if idx < 0 || idx >= MaxPriceLevels {
		return false // Price out of range
	}
	
	if order.Side == SideBuy {
		level := &b.BidLevels[idx]
		
		// Check if level is full
		if level.OrderCount >= uint16(len(level.Orders)) {
			return false
		}
		
		// Add order to level
		level.Orders[level.OrderCount] = order.ID
		level.OrderCount++
		level.TotalQty += order.Quantity
		level.Price = order.Price
		
		// Update indices
		if idx < b.MinBidIdx.Load() {
			b.MinBidIdx.Store(idx)
		}
		if idx > b.MaxBidIdx.Load() {
			b.MaxBidIdx.Store(idx)
		}
		
	} else {
		level := &b.AskLevels[idx]
		
		if level.OrderCount >= uint16(len(level.Orders)) {
			return false
		}
		
		level.Orders[level.OrderCount] = order.ID
		level.OrderCount++
		level.TotalQty += order.Quantity
		level.Price = order.Price
		
		if idx < b.MinAskIdx.Load() {
			b.MinAskIdx.Store(idx)
		}
		if idx > b.MaxAskIdx.Load() {
			b.MaxAskIdx.Store(idx)
		}
	}
	
	// Store order in hash map
	orderSlot := order.ID % MaxOrders
	b.Orders[orderSlot] = *order
	
	return true
}

// Match attempts to match a new order against the book
// Returns slice of trades (from pre-allocated buffer)
func (b *OrderBook) Match(newOrder *Order) []Trade {
	b.tradeCount = 0
	
	if newOrder.Side == SideBuy {
		// Match against asks (selling orders)
		minAsk := b.MinAskIdx.Load()
		maxAsk := b.MaxAskIdx.Load()
		
		for idx := minAsk; idx <= maxAsk && newOrder.Quantity > 0; idx++ {
			level := &b.AskLevels[idx]
			
			if level.OrderCount == 0 {
				continue
			}
			
			// For market orders or when price crosses
			if newOrder.Type == OrderTypeMarket || newOrder.Price >= level.Price {
				b.matchLevel(newOrder, level, true)
			} else {
				break // Price doesn't cross, stop matching
			}
		}
		
		// Update min ask index if level exhausted
		if b.AskLevels[minAsk].OrderCount == 0 {
			b.updateMinAskIdx()
		}
		
	} else {
		// Match against bids (buying orders)
		maxBid := b.MaxBidIdx.Load()
		minBid := b.MinBidIdx.Load()
		
		for idx := maxBid; idx >= minBid && newOrder.Quantity > 0; idx-- {
			level := &b.BidLevels[idx]
			
			if level.OrderCount == 0 {
				continue
			}
			
			if newOrder.Type == OrderTypeMarket || newOrder.Price <= level.Price {
				b.matchLevel(newOrder, level, false)
			} else {
				break
			}
		}
		
		if b.BidLevels[maxBid].OrderCount == 0 {
			b.updateMaxBidIdx()
		}
	}
	
	return b.tradeBuffer[:b.tradeCount]
}

// matchLevel matches order against a specific price level
func (b *OrderBook) matchLevel(newOrder *Order, level *PriceLevel, isBuy bool) {
	for i := uint16(0); i < level.OrderCount && newOrder.Quantity > 0; i++ {
		restingOrderID := level.Orders[i]
		orderSlot := restingOrderID % MaxOrders
		restingOrder := &b.Orders[orderSlot]
		
		// Skip if order was already filled
		if restingOrder.Quantity == 0 {
			continue
		}
		
		// Calculate match quantity
		matchQty := newOrder.Quantity
		if restingOrder.Quantity < matchQty {
			matchQty = restingOrder.Quantity
		}
		
		// Create trade (from pre-allocated buffer)
		if b.tradeCount < len(b.tradeBuffer) {
			trade := &b.tradeBuffer[b.tradeCount]
			if isBuy {
				trade.BuyOrderID = newOrder.ID
				trade.SellOrderID = restingOrder.ID
			} else {
				trade.BuyOrderID = restingOrder.ID
				trade.SellOrderID = newOrder.ID
			}
			trade.Price = level.Price
			trade.Quantity = matchQty
			trade.Timestamp = newOrder.Timestamp
			b.tradeCount++
		}
		
		// Update quantities
		newOrder.Quantity -= matchQty
		restingOrder.Quantity -= matchQty
		level.TotalQty -= matchQty
	}
	
	// Clean up fully filled orders from level
	b.compactLevel(level)
}

// compactLevel removes filled orders from a price level
func (b *OrderBook) compactLevel(level *PriceLevel) {
	writeIdx := uint16(0)
	
	for readIdx := uint16(0); readIdx < level.OrderCount; readIdx++ {
		orderID := level.Orders[readIdx]
		orderSlot := orderID % MaxOrders
		order := &b.Orders[orderSlot]
		
		if order.Quantity > 0 {
			level.Orders[writeIdx] = orderID
			writeIdx++
		}
	}
	
	level.OrderCount = writeIdx
}

// CancelOrder cancels an order by ID
func (b *OrderBook) CancelOrder(orderID OrderID) bool {
	orderSlot := orderID % MaxOrders
	order := &b.Orders[orderSlot]
	
	if order.ID != orderID || order.Quantity == 0 {
		return false // Order not found or already filled
	}
	
	idx := b.priceToIndex(order.Price)
	
	var level *PriceLevel
	if order.Side == SideBuy {
		level = &b.BidLevels[idx]
	} else {
		level = &b.AskLevels[idx]
	}
	
	// Remove from level
	for i := uint16(0); i < level.OrderCount; i++ {
		if level.Orders[i] == orderID {
			// Shift orders down
			for j := i; j < level.OrderCount-1; j++ {
				level.Orders[j] = level.Orders[j+1]
			}
			level.OrderCount--
			level.TotalQty -= order.Quantity
			break
		}
	}
	
	// Mark order as cancelled
	order.Quantity = 0
	
	return true
}

// updateMinAskIdx finds the new minimum ask index
func (b *OrderBook) updateMinAskIdx() {
	maxIdx := b.MaxAskIdx.Load()
	for idx := b.MinAskIdx.Load(); idx <= maxIdx; idx++ {
		if b.AskLevels[idx].OrderCount > 0 {
			b.MinAskIdx.Store(idx)
			return
		}
	}
	// No asks remaining
	b.MinAskIdx.Store(MaxPriceLevels)
	b.MaxAskIdx.Store(-1)
}

// updateMaxBidIdx finds the new maximum bid index
func (b *OrderBook) updateMaxBidIdx() {
	minIdx := b.MinBidIdx.Load()
	for idx := b.MaxBidIdx.Load(); idx >= minIdx; idx-- {
		if b.BidLevels[idx].OrderCount > 0 {
			b.MaxBidIdx.Store(idx)
			return
		}
	}
	// No bids remaining
	b.MinBidIdx.Store(MaxPriceLevels)
	b.MaxBidIdx.Store(-1)
}

// GetBestBid returns the best bid price and quantity
func (b *OrderBook) GetBestBid() (Price, Quantity) {
	idx := b.MaxBidIdx.Load()
	if idx < 0 {
		return 0, 0
	}
	level := &b.BidLevels[idx]
	return level.Price, level.TotalQty
}

// GetBestAsk returns the best ask price and quantity
func (b *OrderBook) GetBestAsk() (Price, Quantity) {
	idx := b.MinAskIdx.Load()
	if idx >= MaxPriceLevels {
		return 0, 0
	}
	level := &b.AskLevels[idx]
	return level.Price, level.TotalQty
}

// GetSpread returns the bid-ask spread
func (b *OrderBook) GetSpread() Price {
	bestBid, _ := b.GetBestBid()
	bestAsk, _ := b.GetBestAsk()
	
	if bestBid == 0 || bestAsk == 0 {
		return 0
	}
	
	return bestAsk - bestBid
}
