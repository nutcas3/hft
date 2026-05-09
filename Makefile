.PHONY: build build-release test bench escape-analysis clean run benchmark profile-cpu profile-mem install-deps help

# Build configuration
BINARY_NAME=hft-engine
BENCHMARK_NAME=hft-benchmark
BUILD_DIR=bin
PROFILE_DIR=profiles

# Go build flags
GCFLAGS=-gcflags="-m -m"
LDFLAGS=-ldflags="-s -w"

help: ## Show this help message
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Available targets:'
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-20s %s\n", $$1, $$2}'

install-deps: ## Install Go dependencies
	go mod download
	go mod tidy

build: ## Build with escape analysis (development)
	@echo "Building with escape analysis..."
	@mkdir -p $(BUILD_DIR)
	go build $(GCFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/engine

build-release: ## Build optimized release binary
	@echo "Building release binary..."
	@mkdir -p $(BUILD_DIR)
	go build $(LDFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/engine
	@echo "✓ Binary: $(BUILD_DIR)/$(BINARY_NAME)"

build-benchmark: ## Build benchmark binary
	@echo "Building benchmark binary..."
	@mkdir -p $(BUILD_DIR)
	go build -o $(BUILD_DIR)/$(BENCHMARK_NAME) ./cmd/benchmark
	@echo "✓ Binary: $(BUILD_DIR)/$(BENCHMARK_NAME)"

test: ## Run all tests
	@echo "Running tests..."
	go test -v -race ./...

bench: ## Run Go benchmarks
	@echo "Running benchmarks..."
	@mkdir -p $(PROFILE_DIR)
	go test -bench=. -benchmem -benchtime=10s \
		-cpuprofile=$(PROFILE_DIR)/cpu.prof \
		-memprofile=$(PROFILE_DIR)/mem.prof \
		./cmd/benchmark/

escape-analysis: ## Check for heap escapes in hot path
	@echo "Checking for heap escapes in hot path..."
	@go build -gcflags="-m -m" ./internal/hot/ 2>&1 | grep "escapes to heap" || echo "✓ No heap escapes found"

profile-cpu: ## View CPU profile
	@echo "Opening CPU profile in browser..."
	go tool pprof -http=:8080 $(PROFILE_DIR)/cpu.prof

profile-mem: ## View memory profile
	@echo "Opening memory profile in browser..."
	go tool pprof -http=:8080 $(PROFILE_DIR)/mem.prof

run: build-release ## Run the matching engine
	@echo "Starting HFT Matching Engine..."
	$(BUILD_DIR)/$(BINARY_NAME)

benchmark: build-benchmark ## Run custom benchmark suite
	@echo "Running custom benchmark suite..."
	$(BUILD_DIR)/$(BENCHMARK_NAME)

clean: ## Clean build artifacts
	@echo "Cleaning..."
	rm -rf $(BUILD_DIR) $(PROFILE_DIR)
	go clean

format: ## Format code
	go fmt ./...
	gofmt -s -w .

lint: ## Run linter (requires golangci-lint)
	@which golangci-lint > /dev/null || (echo "Install golangci-lint first" && exit 1)
	golangci-lint run ./...

vet: ## Run go vet
	go vet ./...

coverage: ## Generate test coverage report
	@mkdir -p $(PROFILE_DIR)
	go test -coverprofile=$(PROFILE_DIR)/coverage.out ./...
	go tool cover -html=$(PROFILE_DIR)/coverage.out -o $(PROFILE_DIR)/coverage.html
	@echo "✓ Coverage report: $(PROFILE_DIR)/coverage.html"

all: clean install-deps build-release build-benchmark test ## Build everything

stats: ## Show code statistics
	@echo "Code Statistics:"
	@echo "================"
	@find . -name "*.go" -not -path "./vendor/*" | xargs wc -l | tail -1
	@echo ""
	@echo "Files by package:"
	@find . -name "*.go" -not -path "./vendor/*" | sed 's|/[^/]*$$||' | sort | uniq -c | sort -rn
