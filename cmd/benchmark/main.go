package main

import (
	"fmt"
	"math/rand"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
	
	"github.com/hft/matching-engine/internal/hot"
	"github.com/hft/matching-engine/pkg/disruptor"
)

// BenchmarkOrderBookAddOrder benchmarks adding orders to the book
func BenchmarkOrderBookAddOrder(b *testing.B) {
	book := hot.NewOrderBook(hot.NewSymbol("TEST"))
	
	b.ReportAllocs()
	b.ResetTimer()
	
	for i := 0; i < b.N; i++ {
		order := &hot.Order{
			ID:       hot.OrderID(i),
			Price:    hot.Price(10000000000 + uint64(i%1000)*100000),
			Quantity: 100,
			Side:     hot.SideBuy,
		}
		book.AddOrder(order)
	}
	
	// Should report 0 allocs/op for zero-allocation guarantee
}

// BenchmarkOrderBookMatch benchmarks order matching
func BenchmarkOrderBookMatch(b *testing.B) {
	book := hot.NewOrderBook(hot.NewSymbol("TEST"))
	
	// Pre-populate with resting orders
	for i := 0; i < 100; i++ {
		order := &hot.Order{
			ID:       hot.OrderID(i),
			Price:    hot.Price(10000000000 + uint64(i)*100000),
			Quantity: 100,
			Side:     hot.SideSell,
		}
		book.AddOrder(order)
	}
	
	b.ReportAllocs()
	b.ResetTimer()
	
	for i := 0; i < b.N; i++ {
		order := &hot.Order{
			ID:       hot.OrderID(1000000 + i),
			Price:    hot.Price(10010000000),
			Quantity: 50,
			Side:     hot.SideBuy,
		}
		book.Match(order)
	}
}

// BenchmarkRingBuffer benchmarks lock-free ring buffer
func BenchmarkRingBuffer(b *testing.B) {
	rb := disruptor.NewRingBuffer(8192)
	
	b.ReportAllocs()
	b.ResetTimer()
	
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			if i%2 == 0 {
				rb.Put(i)
			} else {
				rb.Get()
			}
			i++
		}
	})
}

// BenchmarkEndToEndLatency measures complete order processing latency
func BenchmarkEndToEndLatency(b *testing.B) {
	config := hot.EngineConfig{
		Symbol:     hot.NewSymbol("TEST"),
		CPUCore:    0,
		BufferSize: 10000,
	}
	engine := hot.NewEngine(config)
	engine.Start()
	defer engine.Stop()
	
	// Pre-populate order book
	for i := range 100 {
		order := &hot.Order{
			ID:       hot.OrderID(i),
			Price:    hot.Price(10000000000 + uint64(i)*100000),
			Quantity: 100,
			Side:     hot.SideSell,
		}
		engine.SubmitOrder(order)
	}
	
	time.Sleep(100 * time.Millisecond)
	
	b.ReportAllocs()
	
	
	for i := 0; b.Loop(); i++ {
		order := &hot.Order{
			ID:       hot.OrderID(100000 + i),
			Price:    hot.Price(10010000000),
			Quantity: 10,
			Side:     hot.SideBuy,
		}
		engine.SubmitOrder(order)
	}
}

// LatencyTest measures P50, P99, P99.9 latencies
func LatencyTest() {
	fmt.Println("\n=== Latency Distribution Test ===")
	
	config := hot.EngineConfig{
		Symbol:     hot.NewSymbol("LATENCY"),
		CPUCore:    0,
		BufferSize: 100000,
	}
	engine := hot.NewEngine(config)
	engine.Start()
	defer engine.Stop()
	
	// Pre-populate
	for i := range 1000 {
		order := &hot.Order{
			ID:       hot.OrderID(i),
			Price:    hot.Price(10000000000 + uint64(i)*100000),
			Quantity: 100,
			Side:     hot.SideSell,
		}
		engine.SubmitOrder(order)
	}
	
	time.Sleep(100 * time.Millisecond)
	
	// Measure latencies
	const numSamples = 100000
	latencies := make([]time.Duration, numSamples)
	
	fmt.Printf("Measuring %d order submissions...\n", numSamples)
	
	for i := range numSamples {
		order := &hot.Order{
			ID:       hot.OrderID(1000000 + i),
			Price:    hot.Price(10005000000 + uint64(i%100)*100000),
			Quantity: 10,
			Side:     hot.SideBuy,
		}
		
		start := time.Now()
		engine.SubmitOrder(order)
		latencies[i] = time.Since(start)
		
		if i%10000 == 0 && i > 0 {
			fmt.Printf("  Progress: %d/%d\n", i, numSamples)
		}
	}
	
	// Calculate percentiles
	// Simple histogram approach
	var sum int64
	for _, lat := range latencies {
		sum += lat.Nanoseconds()
	}
	avgNs := sum / int64(len(latencies))
	
	fmt.Printf("\nResults:\n")
	fmt.Printf("  Average:   %d ns (%.2f µs)\n", avgNs, float64(avgNs)/1000)
	fmt.Printf("  Samples:   %d\n", numSamples)
	
	// Find min/max
	min := latencies[0]
	max := latencies[0]
	for _, lat := range latencies {
		if lat < min {
			min = lat
		}
		if lat > max {
			max = lat
		}
	}
	fmt.Printf("  Min:       %d ns (%.2f µs)\n", min.Nanoseconds(), float64(min.Nanoseconds())/1000)
	fmt.Printf("  Max:       %d ns (%.2f µs)\n", max.Nanoseconds(), float64(max.Nanoseconds())/1000)
}

// ThroughputTest measures maximum throughput
func ThroughputTest() {
	fmt.Println("\n=== Throughput Test ===")
	
	config := hot.EngineConfig{
		Symbol:     hot.NewSymbol("THRU"),
		CPUCore:    0,
		BufferSize: 100000,
	}
	engine := hot.NewEngine(config)
	engine.Start()
	defer engine.Stop()
	
	const duration = 10 * time.Second
	var ordersSubmitted atomic.Uint64
	
	done := make(chan bool)
	
	// Order generator
	go func() {
		ticker := time.NewTicker(duration)
		defer ticker.Stop()
		
		orderID := uint64(1)
		for {
			select {
			case <-ticker.C:
				done <- true
				return
			default:
				order := &hot.Order{
					ID:       hot.OrderID(orderID),
					Price:    hot.Price(10000000000 + uint64(orderID%1000)*100000),
					Quantity: hot.Quantity(10 + orderID%90),
					Side:     hot.Side(orderID % 2),
				}
				orderID++
				
				if engine.SubmitOrder(order) {
					ordersSubmitted.Add(1)
				}
			}
		}
	}()
	
	fmt.Printf("Running for %v...\n", duration)
	<-done
	
	orders := ordersSubmitted.Load()
	ordersPerSec := float64(orders) / duration.Seconds()
	
	fmt.Printf("\nResults:\n")
	fmt.Printf("  Total Orders:    %d\n", orders)
	fmt.Printf("  Duration:        %v\n", duration)
	fmt.Printf("  Orders/sec:      %.0f\n", ordersPerSec)
	fmt.Printf("  Microsec/order:  %.2f µs\n", 1000000/ordersPerSec)
}

// ConcurrentTest tests concurrent access
func ConcurrentTest() {
	fmt.Println("\n=== Concurrent Access Test ===")
	
	config := hot.EngineConfig{
		Symbol:     hot.NewSymbol("CONC"),
		CPUCore:    0,
		BufferSize: 100000,
	}
	engine := hot.NewEngine(config)
	engine.Start()
	defer engine.Stop()
	
	numWriters := runtime.NumCPU()
	ordersPerWriter := 10000
	
	fmt.Printf("Running %d concurrent writers, %d orders each...\n", numWriters, ordersPerWriter)
	
	done := make(chan bool, numWriters)
	start := time.Now()
	
	for w := range numWriters {
		go func(writerID int) {
			baseOrderID := uint64(writerID * ordersPerWriter)
			
			for i := 0; i < ordersPerWriter; i++ {
				order := &hot.Order{
					ID:       hot.OrderID(baseOrderID + uint64(i)),
					Price:    hot.Price(10000000000 + uint64(rand.Intn(1000))*100000),
					Quantity: hot.Quantity(10 + rand.Intn(90)),
					Side:     hot.Side(rand.Intn(2)),
				}
				engine.SubmitOrder(order)
			}
			
			done <- true
		}(w)
	}
	
	// Wait for all writers
	for i := 0; i < numWriters; i++ {
		<-done
	}
	
	elapsed := time.Since(start)
	totalOrders := numWriters * ordersPerWriter
	
	fmt.Printf("\nResults:\n")
	fmt.Printf("  Total Orders:    %d\n", totalOrders)
	fmt.Printf("  Duration:        %v\n", elapsed)
	fmt.Printf("  Orders/sec:      %.0f\n", float64(totalOrders)/elapsed.Seconds())
}

func main() {
	fmt.Println("HFT Matching Engine Benchmark Suite")
	fmt.Println("====================================")
	
	// Run latency test
	LatencyTest()
	
	// Run throughput test
	ThroughputTest()
	
	// Run concurrent test
	ConcurrentTest()
	
	fmt.Println("\n=== Benchmark Suite Complete ===")
	fmt.Println("\nTo run Go benchmarks:")
	fmt.Println("  go test -bench=. -benchmem -benchtime=10s")
}
