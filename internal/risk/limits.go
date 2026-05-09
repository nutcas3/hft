package risk

import (
	"sync"
	"github.com/hft/matching-engine/internal/hot"
)

// RiskChecker performs pre-trade risk checks
type RiskChecker struct {
	mu sync.RWMutex
	
	// Credit limits per user
	creditLimits map[hot.UserID]int64
	
	// Position limits per user per symbol
	positionLimits map[hot.UserID]map[hot.Symbol]int32
	
	// Current positions
	positions map[hot.UserID]map[hot.Symbol]int32
	
	// Maximum order size (fat finger check)
	maxOrderSize hot.Quantity
	
	// Maximum order value
	maxOrderValue uint64
	
	_padding [64]byte // Cache line padding
}

// RiskConfig holds risk configuration
type RiskConfig struct {
	MaxOrderSize  hot.Quantity
	MaxOrderValue uint64
}

// NewRiskChecker creates a new risk checker
func NewRiskChecker(config RiskConfig) *RiskChecker {
	return &RiskChecker{
		creditLimits:   make(map[hot.UserID]int64),
		positionLimits: make(map[hot.UserID]map[hot.Symbol]int32),
		positions:      make(map[hot.UserID]map[hot.Symbol]int32),
		maxOrderSize:   config.MaxOrderSize,
		maxOrderValue:  config.MaxOrderValue,
	}
}

// CheckOrder performs all risk checks on an order
// Returns true if order passes all checks
func (r *RiskChecker) CheckOrder(order *hot.Order) (bool, string) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	
	// Fat finger check - order size
	if order.Quantity > r.maxOrderSize {
		return false, "Order size exceeds maximum"
	}
	
	// Fat finger check - order value
	orderValue := uint64(order.Price) * uint64(order.Quantity)
	if orderValue > r.maxOrderValue {
		return false, "Order value exceeds maximum"
	}
	
	// Check credit limit
	creditLimit, exists := r.creditLimits[order.UserID]
	if exists && int64(orderValue) > creditLimit {
		return false, "Insufficient credit"
	}
	
	// Check position limits
	if posLimits, exists := r.positionLimits[order.UserID]; exists {
		if limit, hasLimit := posLimits[order.Symbol]; hasLimit {
			currentPos := r.getCurrentPosition(order.UserID, order.Symbol)
			
			newPos := currentPos
			if order.Side == hot.SideBuy {
				newPos += int32(order.Quantity)
			} else {
				newPos -= int32(order.Quantity)
			}
			
			if abs(newPos) > limit {
				return false, "Position limit exceeded"
			}
		}
	}
	
	return true, ""
}

// SetCreditLimit sets the credit limit for a user
func (r *RiskChecker) SetCreditLimit(userID hot.UserID, limit int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	r.creditLimits[userID] = limit
}

// SetPositionLimit sets the position limit for a user and symbol
func (r *RiskChecker) SetPositionLimit(userID hot.UserID, symbol hot.Symbol, limit int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if _, exists := r.positionLimits[userID]; !exists {
		r.positionLimits[userID] = make(map[hot.Symbol]int32)
	}
	
	r.positionLimits[userID][symbol] = limit
}

// UpdatePosition updates the position after a trade
func (r *RiskChecker) UpdatePosition(userID hot.UserID, symbol hot.Symbol, qty int32, isBuy bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if _, exists := r.positions[userID]; !exists {
		r.positions[userID] = make(map[hot.Symbol]int32)
	}
	
	if isBuy {
		r.positions[userID][symbol] += qty
	} else {
		r.positions[userID][symbol] -= qty
	}
}

// GetPosition returns the current position for a user and symbol
func (r *RiskChecker) GetPosition(userID hot.UserID, symbol hot.Symbol) int32 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	
	return r.getCurrentPosition(userID, symbol)
}

// getCurrentPosition gets position without locking (must be called with lock held)
func (r *RiskChecker) getCurrentPosition(userID hot.UserID, symbol hot.Symbol) int32 {
	if positions, exists := r.positions[userID]; exists {
		return positions[symbol]
	}
	return 0
}

// Helper function
func abs(x int32) int32 {
	if x < 0 {
		return -x
	}
	return x
}
