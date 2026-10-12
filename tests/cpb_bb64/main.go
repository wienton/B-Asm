package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/forgezero-cli/ForgeZero/internal/utils"
	"golang.org/x/sys/cpu"
)

type benchMode string

const (
	benchModeScalar benchMode = "scalar"
	benchModeAVX2   benchMode = "avx2"
	benchModeAVX512 benchMode = "avx512"
)

func main() {
	var modeFlag = flag.String("mode", "all", "benchmark mode: scalar, avx2, avx512, or all")
	var sizeFlag = flag.Int("size", 4096, "input size in bytes")
	var repsFlag = flag.Int("reps", 100000, "repetitions per mode")
	var perfFlag = flag.Bool("perf", true, "use perf stat when available")
	var workerFlag = flag.Bool("worker", false, "internal execution mode")
	flag.Parse()

	if *workerFlag {
		mode := benchMode(flag.Arg(0))
		if mode == "" {
			mode = benchMode(*modeFlag)
		}
		runWorker(mode, *sizeFlag, *repsFlag)
		return
	}

	if *modeFlag == "all" {
		modes := []benchMode{benchModeScalar, benchModeAVX2, benchModeAVX512}
		for _, mode := range modes {
			reportMode(mode, *sizeFlag, *repsFlag, *perfFlag)
		}
		return
	}
	mode := benchMode(*modeFlag)
	reportMode(mode, *sizeFlag, *repsFlag, *perfFlag)
}

func reportMode(mode benchMode, size, reps int, usePerf bool) {
	if usePerf {
		if out, ok := runPerfStat(mode, size, reps); ok {
			fmt.Printf("mode=%s size=%d reps=%d cpb=%.6f cycles=%s\n", mode, size, reps, out.cpb, out.cycles)
			return
		}
	}
	res := measure(mode, size, reps)
	fmt.Printf("mode=%s size=%d reps=%d ns_per_byte=%.3f cpb=%.3f\n", mode, size, reps, res.nsPerByte, res.cpb)
}

type perfResult struct {
	cpb    float64
	cycles string
}

func runPerfStat(mode benchMode, size, reps int) (perfResult, bool) {
	perf, err := exec.LookPath("perf")
	if err != nil {
		return perfResult{}, false
	}
	tmp, err := os.CreateTemp("", "cpb-bb64-*.txt")
	if err != nil {
		return perfResult{}, false
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	cmd := exec.Command(perf, "stat", "-e", "cycles", "-o", tmp.Name(), os.Args[0], "-worker", "-mode", string(mode), "-size", strconv.Itoa(size), "-reps", strconv.Itoa(reps))
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return perfResult{}, false
	}
	text := string(out) + "\n" + readFile(tmp.Name())
	cycles := extractCycles(text)
	if cycles == 0 {
		return perfResult{}, false
	}
	return perfResult{cpb: float64(cycles) / float64(size*reps), cycles: strconv.FormatUint(cycles, 10)}, true
}

func extractCycles(text string) uint64 {
	m := regexp.MustCompile(`([0-9,]+)\s+cycles`)
	match := m.FindStringSubmatch(text)
	if len(match) < 2 {
		return 0
	}
	clean := strings.ReplaceAll(match[1], ",", "")
	v, err := strconv.ParseUint(clean, 10, 64)
	if err != nil {
		return 0
	}
	return v
}

func readFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

type metric struct {
	nsPerByte float64
	cpb      float64
}

func measure(mode benchMode, size, reps int) metric {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte((i*37 + 11) & 0xff)
	}
	seed := uint64(size) * 0x9e3779b97f4a7c15
	warmup := 8
	for i := 0; i < warmup; i++ {
		_ = runMode(mode, data, seed)
	}
	start := time.Now()
	for i := 0; i < reps; i++ {
		_ = runMode(mode, data, seed)
	}
	elapsed := time.Since(start)
	if elapsed <= 0 {
		elapsed = time.Nanosecond
	}
	nsPerByte := float64(elapsed.Nanoseconds()) / float64(size*reps)
	return metric{nsPerByte: nsPerByte, cpb: nsPerByte / (float64(runtime.NumCPU()) * 0.5)}
}

func runWorker(mode benchMode, size, reps int) {
	data := make([]byte, size)
	for i := range data {
		data[i] = byte((i*37 + 11) & 0xff)
	}
	seed := uint64(size) * 0x9e3779b97f4a7c15
	for i := 0; i < reps; i++ {
		_ = runMode(mode, data, seed)
	}
}

func runMode(mode benchMode, data []byte, seed uint64) uint64 {
	switch mode {
	case benchModeScalar:
		return utils.HashBB64(data, seed)
	case benchModeAVX2:
		if !cpu.X86.HasAVX2 {
			return utils.HashBB64(data, seed)
		}
		return utils.HashBB64Asm(data, seed)
	case benchModeAVX512:
		if !cpu.X86.HasAVX512F {
			return utils.HashBB64(data, seed)
		}
		return utils.HashBB64AsmAVX512(data, seed)
	default:
		return utils.HashBB64(data, seed)
	}
}

