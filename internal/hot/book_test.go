package hot

import (
	"testing"
)

func TestOrderBook_NewOrderBook(t *testing.T) {
	symbol := NewSymbol("TEST")
	book := NewOrderBook(symbol)
	
	if book.Symbol != symbol {
		t.Errorf("Expected symbol %v, got %v", symbol, book.Symbol)
	}
	
	// Check initial indices
	if book.MinBidIdx.Load() != MaxPriceLevels {
		t.Errorf("MinBidIdx should be MaxPriceLevels initially")
	}
	if book.MaxBidIdx.Load() != -1 {
		t.Errorf("MaxBidIdx should be -1 initially")
	}
}

func TestOrderBook_AddBuyOrder(t *testing.T) {
	book := NewOrderBook(NewSymbol("TEST"))
	
	order := &Order{
		ID:       1,
		Price:    10000000000, // $100.00
		Quantity: 100,
		Side:     SideBuy,
	}
	
	if !book.AddOrder(order) {
		t.Fatal("Failed to add order")
	}
	
	// Check that order was added
	idx := book.priceToIndex(order.Price)
	level := &book.BidLevels[idx]
	
	if level.OrderCount != 1 {
		t.Errorf("Expected 1 order, got %d", level.OrderCount)
	}
	if level.TotalQty != 100 {
		t.Errorf("Expected quantity 100, got %d", level.TotalQty)
	}
	if level.Price != order.Price {
		t.Errorf("Expected price %d, got %d", order.Price, level.Price)
	}
}

func TestOrderBook_AddSellOrder(t *testing.T) {
	book := NewOrderBook(NewSymbol("TEST"))
	
	order := &Order{
		ID:       1,
		Price:    10100000000, // $101.00
		Quantity: 200,
		Side:     SideSell,
	}
	
	if !book.AddOrder(order) {
		t.Fatal("Failed to add order")
	}
	
	idx := book.priceToIndex(order.Price)
	level := &book.AskLevels[idx]
	
	if level.OrderCount != 1 {
		t.Errorf("Expected 1 order, got %d", level.OrderCount)
	}
	if level.TotalQty != 200 {
		t.Errorf("Expected quantity 200, got %d", level.TotalQty)
	}
}

func TestOrderBook_Match_FullFill(t *testing.T) {
	book := NewOrderBook(NewSymbol("TEST"))
	
	// Add a sell order
	sellOrder := &Order{
		ID:       1,
		Price:    10000000000,
		Quantity: 100,
		Side:     SideSell,
	}
	book.AddOrder(sellOrder)
	
	// Add a matching buy order
	buyOrder := &Order{
		ID:       2,
		Price:    10000000000,
		Quantity: 100,
		Side:     SideBuy,
	}
	
	trades := book.Match(buyOrder)
	
	if len(trades) != 1 {
		t.Fatalf("Expected 1 trade, got %d", len(trades))
	}
	
	trade := trades[0]
	if trade.BuyOrderID != 2 {
		t.Errorf("Expected buy order ID 2, got %d", trade.BuyOrderID)
	}
	if trade.SellOrderID != 1 {
		t.Errorf("Expected sell order ID 1, got %d", trade.SellOrderID)
	}
	if trade.Quantity != 100 {
		t.Errorf("Expected quantity 100, got %d", trade.Quantity)
	}
	if trade.Price != 10000000000 {
		t.Errorf("Expected price 10000000000, got %d", trade.Price)
	}
	
	// Buy order should be fully filled
	if buyOrder.Quantity != 0 {
		t.Errorf("Buy order should be fully filled, remaining: %d", buyOrder.Quantity)
	}
}

func TestOrderBook_Match_PartialFill(t *testing.T) {
	book := NewOrderBook(NewSymbol("TEST"))
	
	// Add a sell order
	sellOrder := &Order{
		ID:       1,
		Price:    10000000000,
		Quantity: 50,
		Side:     SideSell,
	}
	book.AddOrder(sellOrder)
	
	// Add a larger buy order
	buyOrder := &Order{
		ID:       2,
		Price:    10000000000,
		Quantity: 100,
		Side:     SideBuy,
	}
	
	trades := book.Match(buyOrder)
	
	if len(trades) != 1 {
		t.Fatalf("Expected 1 trade, got %d", len(trades))
	}
	
	if trades[0].Quantity != 50 {
		t.Errorf("Expected trade quantity 50, got %d", trades[0].Quantity)
	}
	
	// Buy order should have 50 remaining
	if buyOrder.Quantity != 50 {
		t.Errorf("Expected 50 remaining, got %d", buyOrder.Quantity)
	}
}

func TestOrderBook_Match_MultipleLevels(t *testing.T) {
	book := NewOrderBook(NewSymbol("TEST"))
	
	// Add multiple sell orders at different prices
	book.AddOrder(&Order{ID: 1, Price: 10000000000, Quantity: 50, Side: SideSell})
	book.AddOrder(&Order{ID: 2, Price: 10010000000, Quantity: 50, Side: SideSell})
	book.AddOrder(&Order{ID: 3, Price: 10020000000, Quantity: 50, Side: SideSell})
	
	// Add aggressive buy order
	buyOrder := &Order{
		ID:       100,
		Price:    10020000000, // Will match all three levels
		Quantity: 150,
		Side:     SideBuy,
	}
	
	trades := book.Match(buyOrder)
	
	if len(trades) != 3 {
		t.Fatalf("Expected 3 trades, got %d", len(trades))
	}
	
	// Should be fully filled
	if buyOrder.Quantity != 0 {
		t.Errorf("Expected order to be fully filled, remaining: %d", buyOrder.Quantity)
	}
}

func TestOrderBook_CancelOrder(t *testing.T) {
	book := NewOrderBook(NewSymbol("TEST"))
	
	order := &Order{
		ID:       1,
		Price:    10000000000,
		Quantity: 100,
		Side:     SideBuy,
	}
	book.AddOrder(order)
	
	// Cancel the order
	if !book.CancelOrder(1) {
		t.Fatal("Failed to cancel order")
	}
	
	// Verify order was removed
	idx := book.priceToIndex(order.Price)
	level := &book.BidLevels[idx]
	
	if level.OrderCount != 0 {
		t.Errorf("Expected 0 orders after cancel, got %d", level.OrderCount)
	}
	if level.TotalQty != 0 {
		t.Errorf("Expected 0 quantity after cancel, got %d", level.TotalQty)
	}
}

func TestOrderBook_GetBestBidAsk(t *testing.T) {
	book := NewOrderBook(NewSymbol("TEST"))
	
	// Add orders
	book.AddOrder(&Order{ID: 1, Price: 9990000000, Quantity: 100, Side: SideBuy})
	book.AddOrder(&Order{ID: 2, Price: 10000000000, Quantity: 200, Side: SideBuy})
	book.AddOrder(&Order{ID: 3, Price: 10010000000, Quantity: 150, Side: SideSell})
	book.AddOrder(&Order{ID: 4, Price: 10020000000, Quantity: 100, Side: SideSell})
	
	bidPrice, bidQty := book.GetBestBid()
	askPrice, askQty := book.GetBestAsk()
	
	// Best bid should be highest buy price
	if bidPrice != 10000000000 {
		t.Errorf("Expected best bid 10000000000, got %d", bidPrice)
	}
	if bidQty != 200 {
		t.Errorf("Expected best bid qty 200, got %d", bidQty)
	}
	
	// Best ask should be lowest sell price
	if askPrice != 10010000000 {
		t.Errorf("Expected best ask 10010000000, got %d", askPrice)
	}
	if askQty != 150 {
		t.Errorf("Expected best ask qty 150, got %d", askQty)
	}
}

func TestOrderBook_GetSpread(t *testing.T) {
	book := NewOrderBook(NewSymbol("TEST"))
	
	book.AddOrder(&Order{ID: 1, Price: 10000000000, Quantity: 100, Side: SideBuy})
	book.AddOrder(&Order{ID: 2, Price: 10010000000, Quantity: 100, Side: SideSell})
	
	spread := book.GetSpread()
	expectedSpread := Price(10000000) // 0.10
	
	if spread != expectedSpread {
		t.Errorf("Expected spread %d, got %d", expectedSpread, spread)
	}
}

// Benchmark tests
func BenchmarkOrderBook_AddOrder(b *testing.B) {
	book := NewOrderBook(NewSymbol("BENCH"))
	
	b.ReportAllocs()
	b.ResetTimer()
	
	for i := 0; i < b.N; i++ {
		order := &Order{
			ID:       OrderID(i),
			Price:    Price(10000000000 + uint64(i%1000)*100000),
			Quantity: 100,
			Side:     SideBuy,
		}
		book.AddOrder(order)
	}
}

func BenchmarkOrderBook_Match(b *testing.B) {
	book := NewOrderBook(NewSymbol("BENCH"))
	
	// Pre-populate with sell orders
	for i := 0; i < 100; i++ {
		order := &Order{
			ID:       OrderID(i),
			Price:    Price(10000000000 + uint64(i)*100000),
			Quantity: 100,
			Side:     SideSell,
		}
		book.AddOrder(order)
	}
	
	b.ReportAllocs()
	b.ResetTimer()
	
	for i := 0; i < b.N; i++ {
		order := &Order{
			ID:       OrderID(1000000 + i),
			Price:    Price(10050000000),
			Quantity: 50,
			Side:     SideBuy,
		}
		book.Match(order)
	}
}
