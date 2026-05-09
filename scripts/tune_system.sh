#!/bin/bash
# System Tuning Script for HFT Matching Engine
# Run with sudo privileges

set -e

echo "============================================"
echo "HFT Matching Engine - System Tuning Script"
echo "============================================"
echo ""

# Check if running as root
if [ "$EUID" -ne 0 ]; then 
   echo "ERROR: Please run as root (sudo)"
   exit 1
fi

echo "[1/10] Setting CPU governor to performance mode..."
for gov in /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor; do
    if [ -f "$gov" ]; then
        echo performance > "$gov"
    fi
done
echo "✓ CPU governor set to performance"

echo ""
echo "[2/10] Disabling CPU turbo boost (for consistent latency)..."
if [ -f /sys/devices/system/cpu/intel_pstate/no_turbo ]; then
    echo 1 > /sys/devices/system/cpu/intel_pstate/no_turbo
    echo "✓ Intel turbo boost disabled"
elif [ -f /sys/devices/system/cpu/cpufreq/boost ]; then
    echo 0 > /sys/devices/system/cpu/cpufreq/boost
    echo "✓ AMD boost disabled"
else
    echo "⚠ Could not find turbo boost control"
fi

echo ""
echo "[3/10] Configuring huge pages..."
HUGEPAGES=5120  # 10GB with 2MB pages
sysctl -w vm.nr_hugepages=$HUGEPAGES
echo "✓ Huge pages configured: $HUGEPAGES"

echo ""
echo "[4/10] Disabling swap..."
swapoff -a
echo "✓ Swap disabled"

echo ""
echo "[5/10] Setting kernel parameters..."
sysctl -w kernel.sched_rt_runtime_us=-1
sysctl -w kernel.sched_migration_cost_ns=5000000
sysctl -w kernel.numa_balancing=0
sysctl -w vm.swappiness=0
echo "✓ Kernel parameters set"

echo ""
echo "[6/10] Optimizing network stack..."
sysctl -w net.core.rmem_max=134217728
sysctl -w net.core.wmem_max=134217728
sysctl -w net.core.netdev_max_backlog=300000
sysctl -w net.ipv4.tcp_rmem="4096 87380 134217728"
sysctl -w net.ipv4.tcp_wmem="4096 65536 134217728"
echo "✓ Network stack optimized"

echo ""
echo "[7/10] Checking for isolated CPU cores..."
if grep -q "isolcpus" /proc/cmdline; then
    ISOLATED=$(grep -oP 'isolcpus=\K[^ ]+' /proc/cmdline)
    echo "✓ Isolated cores found: $ISOLATED"
else
    echo "⚠ No isolated cores configured"
    echo "  To isolate cores, edit /etc/default/grub and add:"
    echo "  GRUB_CMDLINE_LINUX=\"isolcpus=2,3,4,5,6,7 nohz_full=2,3,4,5,6,7 rcu_nocbs=2,3,4,5,6,7\""
    echo "  Then run: update-grub && reboot"
fi

echo ""
echo "[8/10] Configuring network interface (eth0)..."
NIC="eth0"
if ip link show $NIC &> /dev/null; then
    # Disable interrupt coalescing
    ethtool -C $NIC rx-usecs 0 tx-usecs 0 2>/dev/null || echo "⚠ Could not disable interrupt coalescing"
    
    # Set ring buffer sizes
    ethtool -G $NIC rx 4096 tx 4096 2>/dev/null || echo "⚠ Could not set ring buffer sizes"
    
    # Disable offloading
    ethtool -K $NIC tso off gso off gro off lro off 2>/dev/null || echo "⚠ Could not disable offloading"
    
    echo "✓ Network interface $NIC configured"
else
    echo "⚠ Network interface $NIC not found"
fi

echo ""
echo "[9/10] Setting process limits..."
cat >> /etc/security/limits.conf << 'EOF'
# HFT matching engine limits
* soft rtprio 99
* hard rtprio 99
* soft memlock unlimited
* hard memlock unlimited
* soft nofile 1048576
* hard nofile 1048576
EOF
echo "✓ Process limits configured"

echo ""
echo "[10/10] Verifying configuration..."
echo "  CPU Governor: $(cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor)"
echo "  Huge Pages Total: $(grep HugePages_Total /proc/meminfo | awk '{print $2}')"
echo "  Huge Pages Free: $(grep HugePages_Free /proc/meminfo | awk '{print $2}')"
echo "  Swap: $(swapon --show | wc -l) (should be 0)"

echo ""
echo "============================================"
echo "✓ System tuning complete!"
echo "============================================"
echo ""
echo "IMPORTANT: Some changes require a reboot to take effect."
echo "Specifically, to isolate CPU cores, you must:"
echo "  1. Edit /etc/default/grub"
echo "  2. Add isolcpus, nohz_full, rcu_nocbs parameters"
echo "  3. Run: update-grub"
echo "  4. Reboot"
echo ""
echo "After reboot, verify with:"
echo "  cat /proc/cmdline | grep isolcpus"
echo ""
