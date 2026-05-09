// +build linux

package platform

import (
	"fmt"
	"golang.org/x/sys/unix"
)

// SetCPUAffinity pins the current thread to a specific CPU core
func SetCPUAffinity(cpu int) error {
	var cpuSet unix.CPUSet
	cpuSet.Zero()
	cpuSet.Set(cpu)
	
	err := unix.SchedSetaffinity(0, &cpuSet)
	if err != nil {
		return fmt.Errorf("failed to set CPU affinity to core %d: %w", cpu, err)
	}
	
	return nil
}

// GetCPUAffinity returns the list of CPUs the current thread is bound to
func GetCPUAffinity() ([]int, error) {
	var cpuSet unix.CPUSet
	
	err := unix.SchedGetaffinity(0, &cpuSet)
	if err != nil {
		return nil, fmt.Errorf("failed to get CPU affinity: %w", err)
	}
	
	var cpus []int
	for i := 0; i < cpuSet.Count(); i++ {
		if cpuSet.IsSet(i) {
			cpus = append(cpus, i)
		}
	}
	
	return cpus, nil
}

// SetRealTimePriority sets real-time scheduling priority
func SetRealTimePriority(priority int) error {
	param := unix.SchedParam{
		Priority: int32(priority),
	}
	
	err := unix.SchedSetscheduler(0, unix.SCHED_FIFO, &param)
	if err != nil {
		return fmt.Errorf("failed to set real-time priority: %w", err)
	}
	
	return nil
}

// GetNumCPU returns the number of available CPU cores
func GetNumCPU() int {
	var cpuSet unix.CPUSet
	cpuSet.Zero()
	
	// Set all possible CPUs
	for i := 0; i < 1024; i++ {
		cpuSet.Set(i)
	}
	
	return cpuSet.Count()
}
