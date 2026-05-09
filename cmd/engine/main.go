package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"
	
	"github.com/hft/matching-engine/internal/hot"
	"github.com/hft/matching-engine/internal/platform"
	"github.com/hft/matching-engine/internal/risk"
)

const (
	Version = "1.0.0"
)

func main() {
	fmt.Printf("HFT Matching Engine v%s\n", Version)
	fmt.Println("=================================")
	
	// Configuration
	cpuCore := 2  // Isolated core to run on
	symbol := hot.NewSymbol("AAPL")
	
	log.Println("Initializing matching engine...")
	
	// Set GOMAXPROCS to match physical cores
	numCPU := runtime.NumCPU()
	runtime.GOMAXPROCS(numCPU)
	log.Printf("✓ GOMAXPROCS set to %d", numCPU)
	
	// Initialize risk checker
	riskConfig := risk.RiskConfig{
		MaxOrderSize:  1000000,    // Max 1M shares
		MaxOrderValue: 100000000000, // Max $1M (in cents * 1e8)
	}
	riskChecker := risk.NewRiskChecker(riskConfig)
	log.Println("✓ Risk checker initialized")
	
	// Set some sample limits
	riskChecker.SetCreditLimit(1, 1000000000000) // User 1: $10M credit
	riskChecker.SetPositionLimit(1, symbol, 5000000) // User 1: 5M shares position limit
	
	// Create matching engine
	engineConfig := hot.EngineConfig{
		Symbol:     symbol,
		CPUCore:    cpuCore,
		BufferSize: 10000,
	}
	engine := hot.NewEngine(engineConfig)
	log.Printf("✓ Matching engine created for %s", symbol.String())
	
	// Optional: Set up mmap persistence
	if os.Getenv("USE_MMAP") == "1" {
		storage, err := platform.NewMmapStorage("/tmp/orderbook.dat", 1024*1024*100) // 100MB
		if err != nil {
			log.Printf("Warning: Failed to initialize mmap storage: %v", err)
		} else {
			defer storage.Close()
			log.Println("✓ mmap storage initialized")
		}
	}
	
	// Start engine
	if err := engine.Start(); err != nil {
		log.Fatalf("Failed to start engine: %v", err)
	}
	log.Printf("✓ Engine started on CPU core %d", cpuCore)
	
	// Start trade processor (runs on different core)
	go processTrades(engine)
	
	// Start statistics reporter
	go reportStats(engine)
	
	// Start sample order generator (for testing)
	go generateSampleOrders(engine, riskChecker)
	
	// Wait for shutdown signal
	log.Println("\nEngine running. Press Ctrl+C to stop.")
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan
	
	log.Println("\nShutting down...")
	engine.Stop()
	
	// Print final statistics
	printFinalStats(engine)
	
	log.Println("✓ Shutdown complete")
}

func processTrades(engine *hot.Engine) {
	tradeChannel := engine.GetTradeChannel()
	
	for trades := range tradeChannel {
		for _, trade := range trades {
			// In production, would send to trade reporting system
			log.Printf("TRADE: Buy=%d Sell=%d Price=%d Qty=%d",
				trade.BuyOrderID, trade.SellOrderID, trade.Price, trade.Quantity)
		}
	}
}

func reportStats(engine *hot.Engine) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	
	var lastOrders uint64
	var lastTrades uint64
	
	for range ticker.C {
		stats := engine.GetStats()
		
		ordersReceived := stats.OrdersReceived.Load()
		tradesExecuted := stats.TradesExecuted.Load()
		
		ordersPerSec := (ordersReceived - lastOrders) / 5
		tradesPerSec := (tradesExecuted - lastTrades) / 5
		
		bidPrice, bidQty, askPrice, askQty := engine.GetBestBidAsk()
		spread := engine.GetSpread()
		
		log.Printf("STATS: Orders=%d (%d/s) Trades=%d (%d/s) Matched=%d Cancelled=%d Rejected=%d",
			ordersReceived, ordersPerSec,
			tradesExecuted, tradesPerSec,
			stats.OrdersMatched.Load(),
			stats.OrdersCancelled.Load(),
			stats.OrdersRejected.Load())
		
		if bidPrice > 0 && askPrice > 0 {
			log.Printf("BOOK: Bid=%d(%d) Ask=%d(%d) Spread=%d",
				bidPrice, bidQty, askPrice, askQty, spread)
		}
		
		lastOrders = ordersReceived
		lastTrades = tradesExecuted
	}
}

func generateSampleOrders(engine *hot.Engine, riskChecker *risk.RiskChecker) {
	// Wait a bit before starting
	time.Sleep(2 * time.Second)
	
	symbol := hot.NewSymbol("AAPL")
	orderID := uint64(1)
	
	// Generate some initial limit orders
	log.Println("\nGenerating sample orders...")
	
	// Add some buy orders
	for i := 0; i < 10; i++ {
		order := &hot.Order{
			ID:       hot.OrderID(orderID),
			UserID:   1,
			Symbol:   symbol,
			Price:    hot.Price(15000000000 - uint64(i)*10000000), // $150.00 down
			Quantity: hot.Quantity(100 + i*10),
			Side:     hot.SideBuy,
			Type:     hot.OrderTypeLimit,
		}
		orderID++
		
		// Check risk
		if ok, reason := riskChecker.CheckOrder(order); !ok {
			log.Printf("Order rejected: %s", reason)
			continue
		}
		
		engine.SubmitOrder(order)
	}
	
	// Add some sell orders
	for i := 0; i < 10; i++ {
		order := &hot.Order{
			ID:       hot.OrderID(orderID),
			UserID:   1,
			Symbol:   symbol,
			Price:    hot.Price(15010000000 + uint64(i)*10000000), // $150.10 up
			Quantity: hot.Quantity(100 + i*10),
			Side:     hot.SideSell,
			Type:     hot.OrderTypeLimit,
		}
		orderID++
		
		if ok, reason := riskChecker.CheckOrder(order); !ok {
			log.Printf("Order rejected: %s", reason)
			continue
		}
		
		engine.SubmitOrder(order)
	}
	
	time.Sleep(2 * time.Second)
	
	// Generate a matching order to trigger trades
	log.Println("\nSubmitting aggressive buy order to trigger matches...")
	
	matchingOrder := &hot.Order{
		ID:       hot.OrderID(orderID),
		UserID:   1,
		Symbol:   symbol,
		Price:    hot.Price(15050000000), // $150.50 - crosses the spread
		Quantity: hot.Quantity(500),
		Side:     hot.SideBuy,
		Type:     hot.OrderTypeLimit,
	}
	orderID++
	
	if ok, reason := riskChecker.CheckOrder(matchingOrder); ok {
		engine.SubmitOrder(matchingOrder)
	} else {
		log.Printf("Matching order rejected: %s", reason)
	}
	
	// Continue generating random orders
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	
	for range ticker.C {
		// Random buy or sell
		side := hot.SideBuy
		if orderID%2 == 0 {
			side = hot.SideSell
		}
		
		basePrice := uint64(15000000000)
		var price hot.Price
		if side == hot.SideBuy {
			price = hot.Price(basePrice - uint64(orderID%10)*10000000)
		} else {
			price = hot.Price(basePrice + uint64(orderID%10)*10000000 + 10000000)
		}
		
		order := &hot.Order{
			ID:       hot.OrderID(orderID),
			UserID:   1,
			Symbol:   symbol,
			Price:    price,
			Quantity: hot.Quantity(50 + (orderID % 100)),
			Side:     side,
			Type:     hot.OrderTypeLimit,
		}
		orderID++
		
		if ok, _ := riskChecker.CheckOrder(order); ok {
			engine.SubmitOrder(order)
		}
	}
}

func printFinalStats(engine *hot.Engine) {
	stats := engine.GetStats()
	
	fmt.Println("\n=================================")
	fmt.Println("Final Statistics:")
	fmt.Println("=================================")
	fmt.Printf("Orders Received:  %d\n", stats.OrdersReceived.Load())
	fmt.Printf("Orders Matched:   %d\n", stats.OrdersMatched.Load())
	fmt.Printf("Trades Executed:  %d\n", stats.TradesExecuted.Load())
	fmt.Printf("Orders Cancelled: %d\n", stats.OrdersCancelled.Load())
	fmt.Printf("Orders Rejected:  %d\n", stats.OrdersRejected.Load())
	fmt.Printf("Total Volume:     %d\n", stats.TotalVolume.Load())
	fmt.Println("=================================")
}
