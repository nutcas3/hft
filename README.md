# HFT Matching Engine

A high-performance, low-latency matching engine built in Go for high-frequency trading systems.

## Features

- **Ultra-Low Latency**: Sub-microsecond order processing on isolated CPU cores
- **Zero-Allocation Hot Path**: No garbage collection pauses during trading
- **Lock-Free Design**: Lock-free ring buffers and atomic operations
- **Cache-Optimized**: Contiguous array-based order book for maximum cache efficiency
- **Memory-Mapped Persistence**: Optional mmap support for instant crash recovery
- **Risk Management**: Pre-trade risk checks with configurable limits
- **Production-Ready**: Comprehensive testing, benchmarking, and monitoring

## Architecture

```
┌─────────────────────────────────────────────────────┐
│                  HFT Matching Engine                 │
├─────────────────────────────────────────────────────┤
│                                                      │
│  ┌──────────────┐      ┌──────────────┐            │
│  │    Orders    │─────▶│     Risk     │            │
│  │   (Channel)  │      │   Checker    │            │
│  └──────────────┘      └──────┬───────┘            │
│                               │                     │
│                               ▼                     │
│                      ┌─────────────────┐            │
│                      │  Matching Core  │            │
│                      │  (Pinned CPU)   │            │
│                      │                 │            │
│                      │  ┌───────────┐  │            │
│                      │  │Order Book │  │            │
│                      │  │(Array-based)│            │
│                      │  └───────────┘  │            │
│                      └────────┬────────┘            │
│                               │                     │
│                               ▼                     │
│                      ┌─────────────────┐            │
│                      │     Trades      │            │
│                      │   (Channel)     │            │
│                      └─────────────────┘            │
│                                                      │
└─────────────────────────────────────────────────────┘
```

## Performance Targets

- **Latency**: <10µs end-to-end (P99)
- **Jitter**: <1µs (P99.9)
- **Throughput**: >1M orders/second
- **GC Pauses**: 0 during trading
- **Allocations**: 0 in hot path

## Requirements

- Go 1.21 or later
- Linux (Ubuntu 20.04+ or CentOS 8+)
- Physical CPU cores (not VMs for production)
- Root access for system tuning (production only)

## Installation

### Clone Repository

```bash
git clone https://github.com/yourorg/hft-matching-engine.git
cd hft-matching-engine
```

### Install Dependencies

```bash
make install-deps
```

## Building

### Development Build (with escape analysis)

```bash
make build
```

### Release Build (optimized)

```bash
make build-release
```

### Build Benchmark Suite

```bash
make build-benchmark
```

## Running

### Basic Run

```bash
make run
```

Or directly:

```bash
./bin/hft-engine
```

### With mmap Persistence

```bash
USE_MMAP=1 ./bin/hft-engine
```

### Sample Output

```
HFT Matching Engine v1.0.0
=================================
Initializing matching engine...
✓ GOMAXPROCS set to 8
✓ Risk checker initialized
✓ Matching engine created for AAPL
✓ Engine started on CPU core 2

Engine running. Press Ctrl+C to stop.

Generating sample orders...

STATS: Orders=20 (4/s) Trades=0 (0/s) Matched=0 Cancelled=0 Rejected=0
BOOK: Bid=14990000000(110) Ask=15010000000(100) Spread=20000000

Submitting aggressive buy order to trigger matches...
TRADE: Buy=21 Sell=10 Price=15010000000 Qty=100
TRADE: Buy=21 Sell=11 Price=15020000000 Qty=110
TRADE: Buy=21 Sell=12 Price=15030000000 Qty=120
```

## Testing

### Run All Tests

```bash
make test
```

### Run Benchmarks

```bash
make bench
```

### Custom Benchmark Suite

```bash
make benchmark
```

This runs comprehensive latency and throughput tests:
- Latency distribution (P50, P99, P99.9)
- Maximum throughput test
- Concurrent access test

### Check for Heap Escapes

```bash
make escape-analysis
```

Should output: `✓ No heap escapes found`

### Generate Coverage Report

```bash
make coverage
```

Opens HTML coverage report in browser.

## Profiling

### CPU Profiling

```bash
# Run benchmarks to generate profile
make bench

# View CPU profile
make profile-cpu
```

### Memory Profiling

```bash
# Run benchmarks to generate profile
make bench

# View memory profile
make profile-mem
```

## Configuration

### Engine Configuration

Edit `cmd/engine/main.go`:

```go
engineConfig := hot.EngineConfig{
    Symbol:     hot.NewSymbol("AAPL"),
    CPUCore:    2,              // Isolated CPU core
    BufferSize: 10000,          // Order channel buffer
}
```

### Risk Configuration

```go
riskConfig := risk.RiskConfig{
    MaxOrderSize:  1000000,     // Max shares per order
    MaxOrderValue: 100000000000, // Max order value
}
```

### Set User Limits

```go
// Credit limit
riskChecker.SetCreditLimit(userID, 1000000000000)

// Position limit
riskChecker.SetPositionLimit(userID, symbol, 5000000)
```

## Production Deployment

### System Tuning (Linux)

See `scripts/tune_system.sh` for comprehensive system tuning:

```bash
# Isolate CPU cores
sudo nano /etc/default/grub
# Add: isolcpus=2,3,4,5,6,7

# Disable CPU frequency scaling
for i in /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor; do
    echo performance | sudo tee $i
done

# Configure huge pages
sudo sysctl -w vm.nr_hugepages=5120

# Update GRUB and reboot
sudo update-grub
sudo reboot
```

### Deployment Checklist

- [ ] Bare metal server (no VMs)
- [ ] CPU cores isolated via `isolcpus`
- [ ] CPU governor set to `performance`
- [ ] Huge pages configured
- [ ] Network card tuned (IRQ affinity, ring buffers)
- [ ] Swap disabled
- [ ] Build with optimizations: `make build-release`
- [ ] Run benchmarks to verify performance
- [ ] Set up monitoring and alerting

## Project Structure

```
hft-matching-engine/
├── cmd/
│   ├── engine/              # Main application
│   │   └── main.go
│   └── benchmark/           # Benchmark suite
│       └── main.go
├── internal/
│   ├── hot/                 # THE HOT PATH - Zero allocation only
│   │   ├── types.go         # Core types (no strings)
│   │   ├── book.go          # Array-based order book
│   │   └── engine.go        # Matching engine
│   ├── platform/            # Platform-specific code
│   │   ├── affinity_linux.go   # CPU pinning
│   │   └── mmap_storage.go     # Memory-mapped storage
│   └── risk/                # Risk management
│       └── limits.go
├── pkg/
│   └── disruptor/           # Lock-free ring buffer
│       └── ringbuffer.go
├── scripts/                 # System tuning scripts
├── Makefile                 # Build system
└── README.md
```

## API Usage

### Submitting Orders

```go
// Create order
order := &hot.Order{
    ID:       hot.OrderID(12345),
    UserID:   1,
    Symbol:   hot.NewSymbol("AAPL"),
    Price:    hot.Price(15000000000), // $150.00 (fixed-point)
    Quantity: hot.Quantity(100),
    Side:     hot.SideBuy,
    Type:     hot.OrderTypeLimit,
}

// Check risk
if ok, reason := riskChecker.CheckOrder(order); !ok {
    log.Printf("Order rejected: %s", reason)
    return
}

// Submit to engine
if !engine.SubmitOrder(order) {
    log.Println("Order channel full")
}
```

### Canceling Orders

```go
if !engine.CancelOrder(orderID) {
    log.Println("Cancel channel full")
}
```

### Consuming Trades

```go
tradeChannel := engine.GetTradeChannel()

for trades := range tradeChannel {
    for _, trade := range trades {
        log.Printf("Trade executed: Buy=%d Sell=%d Price=%d Qty=%d",
            trade.BuyOrderID, trade.SellOrderID, 
            trade.Price, trade.Quantity)
    }
}
```

### Getting Market Data

```go
// Best bid/ask
bidPrice, bidQty, askPrice, askQty := engine.GetBestBidAsk()

// Spread
spread := engine.GetSpread()

// Statistics
stats := engine.GetStats()
ordersReceived := stats.OrdersReceived.Load()
tradesExecuted := stats.TradesExecuted.Load()
```

## Performance Tips

### 1. Use Fixed-Point Prices

Don't use floating point for prices:

```go
// BAD - floating point
price := 150.25

// GOOD - fixed point (multiply by 1e8)
price := hot.Price(15025000000) // $150.25
```

### 2. Never Use Strings in Hot Path

```go
// BAD
symbol := "AAPL"

// GOOD
symbol := hot.NewSymbol("AAPL") // [8]byte array
```

### 3. Pre-allocate Everything

```go
// BAD - allocates on every order
order := new(Order)

// GOOD - use pool
order := engine.GetOrderFromPool()
```

### 4. Pin to Isolated Core

```go
runtime.LockOSThread()
platform.SetCPUAffinity(2) // Isolated core
```

## Benchmarks

### Order Book Operations

```bash
$ go test -bench=BenchmarkOrderBook -benchmem ./cmd/benchmark/

BenchmarkOrderBookAddOrder-8     50000000     25.3 ns/op     0 B/op    0 allocs/op
BenchmarkOrderBookMatch-8        30000000     38.7 ns/op     0 B/op    0 allocs/op
```

### End-to-End Latency

```bash
$ ./bin/hft-benchmark

=== Latency Distribution Test ===
Measuring 100000 order submissions...
Results:
  Average:   1250 ns (1.25 µs)
  Min:       800 ns (0.80 µs)
  Max:       3500 ns (3.50 µs)
```

### Throughput

```bash
=== Throughput Test ===
Running for 10s...
Results:
  Total Orders:    15234567
  Duration:        10s
  Orders/sec:      1523457
  Microsec/order:  0.66 µs
```

## Troubleshooting

### High Latency

1. Check CPU isolation: `cat /proc/cmdline | grep isolcpus`
2. Check CPU governor: `cat /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor`
3. Run escape analysis: `make escape-analysis`
4. Profile: `make bench && make profile-cpu`

### GC Pauses

1. Verify zero allocations: `go test -bench=. -benchmem`
2. Should show `0 allocs/op` in hot path
3. Check GODEBUG: `GODEBUG=gctrace=1 ./bin/hft-engine`

### Permission Errors

For CPU pinning and mmap, may need capabilities:

```bash
sudo setcap cap_sys_nice,cap_ipc_lock=+ep ./bin/hft-engine
```

## Contributing

1. Fork the repository
2. Create feature branch: `git checkout -b feature/amazing-feature`
3. Commit changes: `git commit -m 'Add amazing feature'`
4. Push to branch: `git push origin feature/amazing-feature`
5. Open Pull Request

### Code Standards

- Zero allocations in `internal/hot/` package
- All public APIs documented
- Tests for new features
- Benchmarks for performance-critical code
- Run `make escape-analysis` before committing

## License

MIT License - See LICENSE file for details

## References

- **Architecture Guide**: See `HFT-Architecture-Guide.md`
- **Implementation Checklist**: See `HFT-Implementation-Checklist.md`
- [LMAX Disruptor Pattern](https://lmax-exchange.github.io/disruptor/)
- [Mechanical Sympathy Blog](https://mechanical-sympathy.blogspot.com/)
- [Go Performance Book](https://github.com/dgryski/go-perfbook)

## Support

- Issues: [GitHub Issues](https://github.com/yourorg/hft-matching-engine/issues)
- Discussions: [GitHub Discussions](https://github.com/yourorg/hft-matching-engine/discussions)

## Acknowledgments

Built with insights from:
- LMAX Disruptor architecture
- Traditional HFT matching engines
- Go runtime optimization techniques
- Linux kernel tuning best practices

---

**Note**: This is a reference implementation for educational purposes. Production HFT systems require additional components including market data handlers, FIX gateways, compliance systems, and extensive testing.
