package analyzer

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	maxMemoryPerTask = 4 * 1024 * 1024 * 1024
	bufferSize       = 64 * 1024
)

var (
	globalMemoryUsage uint64
	memoryMutex       sync.Mutex
)

type BioinformaticsAnalyzer struct {
	workDir        string
	maxMemory      uint64
	cleanupTemp    bool
}

func NewBioinformaticsAnalyzer(workDir string) *BioinformaticsAnalyzer {
	os.MkdirAll(workDir, 0755)
	return &BioinformaticsAnalyzer{
		workDir:     workDir,
		maxMemory:   maxMemoryPerTask,
		cleanupTemp: true,
	}
}

func (a *BioinformaticsAnalyzer) checkMemoryAvailable() bool {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.Alloc < a.maxMemory
}

func getCurrentMemoryUsage() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.Alloc
}

func (a *BioinformaticsAnalyzer) runCommandWithStreaming(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = a.workDir

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("failed to create stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start command: %w", err)
	}

	var outputBuilder strings.Builder
	writer := io.MultiWriter(io.Discard)

	_, err = io.Copy(writer, stdout)
	if err != nil {
		cmd.Process.Kill()
		return fmt.Errorf("failed to read stdout: %w", err)
	}

	stderrOutput, _ := io.ReadAll(stderr)

	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("command failed: %w - %s", err, string(stderrOutput))
	}

	_ = outputBuilder.String()
	return nil
}

func (a *BioinformaticsAnalyzer) RunAlignment(fastqPath, referenceGenome, sampleID string) (string, error) {
	if !a.checkMemoryAvailable() {
		return "", fmt.Errorf("insufficient memory available, waiting for resources")
	}

	samPath := fmt.Sprintf("%s/%s_aligned.sam", a.workDir, sampleID)
	bamPath := fmt.Sprintf("%s/%s_aligned.bam", a.workDir, sampleID)
	sortedBamPath := fmt.Sprintf("%s/%s_sorted.bam", a.workDir, sampleID)

	defer func() {
		if a.cleanupTemp {
			os.Remove(samPath)
			os.Remove(bamPath)
		}
	}()

	cmd := exec.Command("bwa", "mem", "-t", "2", referenceGenome, fastqPath, "-o", samPath)
	cmd.Dir = a.workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("failed to start BWA: %w", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		if err != nil {
			return "", fmt.Errorf("BWA alignment failed: %w", err)
		}
	case <-time.After(2 * time.Hour):
		cmd.Process.Kill()
		return "", fmt.Errorf("BWA alignment timed out after 2 hours")
	}

	if err := a.runCommandWithStreaming("samtools", "view", "-bS", "-@", "1", samPath, "-o", bamPath); err != nil {
		return "", fmt.Errorf("SAM to BAM conversion failed: %w", err)
	}

	os.Remove(samPath)
	runtime.GC()

	if err := a.runCommandWithStreaming("samtools", "sort", "-@", "1", "-m", "1G", bamPath, "-o", sortedBamPath); err != nil {
		return "", fmt.Errorf("BAM sorting failed: %w", err)
	}

	os.Remove(bamPath)
	runtime.GC()

	return sortedBamPath, nil
}

func (a *BioinformaticsAnalyzer) RunVariantCalling(bamPath, referenceGenome, sampleID string) (string, int, int, error) {
	if !a.checkMemoryAvailable() {
		return "", 0, 0, fmt.Errorf("insufficient memory available")
	}

	vcfPath := fmt.Sprintf("%s/%s_variants.vcf", a.workDir, sampleID)

	cmd := exec.Command("gatk", "HaplotypeCaller",
		"-R", referenceGenome,
		"-I", bamPath,
		"-O", vcfPath,
		"--native-pair-hmm-threads", "2")
	cmd.Dir = a.workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard

	if err := cmd.Start(); err != nil {
		return "", 0, 0, fmt.Errorf("failed to start GATK: %w", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		if err != nil {
			return "", 0, 0, fmt.Errorf("GATK variant calling failed: %w", err)
		}
	case <-time.After(4 * time.Hour):
		cmd.Process.Kill()
		return "", 0, 0, fmt.Errorf("GATK variant calling timed out after 4 hours")
	}

	runtime.GC()

	snpCount, indelCount, err := a.countVariantsStreaming(vcfPath)
	if err != nil {
		return "", 0, 0, fmt.Errorf("failed to count variants: %w", err)
	}

	return vcfPath, snpCount, indelCount, nil
}

func (a *BioinformaticsAnalyzer) countVariantsStreaming(vcfPath string) (int, int, error) {
	file, err := os.Open(vcfPath)
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()

	snpCount := 0
	indelCount := 0
	lineCount := 0

	reader := bufio.NewReaderSize(file, bufferSize)

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			return 0, 0, err
		}

		lineCount++

		if strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.SplitN(line, "\t", 6)
		if len(fields) < 5 {
			continue
		}

		ref := fields[3]
		alt := fields[4]

		if len(ref) == 1 && len(alt) == 1 {
			snpCount++
		} else {
			indelCount++
		}

		if lineCount%100000 == 0 {
			runtime.Gosched()
		}
	}

	return snpCount, indelCount, nil
}

func (a *BioinformaticsAnalyzer) MockRunAlignment(sampleID string, progressCallback func(int)) (string, error) {
	for i := 0; i <= 100; i += 10 {
		progressCallback(i)
		runtime.Gosched()
		time.Sleep(50 * time.Millisecond)
	}
	runtime.GC()
	return fmt.Sprintf("%s/%s_aligned.bam", a.workDir, sampleID), nil
}

func (a *BioinformaticsAnalyzer) MockRunVariantCalling(sampleID string, progressCallback func(int)) (string, int, int, error) {
	for i := 0; i <= 100; i += 10 {
		progressCallback(i)
		runtime.Gosched()
		time.Sleep(50 * time.Millisecond)
	}

	snpCount := 12345
	indelCount := 2345

	runtime.GC()
	return fmt.Sprintf("%s/%s_variants.vcf", a.workDir, sampleID), snpCount, indelCount, nil
}

func (a *BioinformaticsAnalyzer) CleanupTempFiles(sampleID string) {
	patterns := []string{
		fmt.Sprintf("%s/%s_*.sam", a.workDir, sampleID),
		fmt.Sprintf("%s/%s_*.bam", a.workDir, sampleID),
		fmt.Sprintf("%s/%s_*.bai", a.workDir, sampleID),
	}

	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		for _, match := range matches {
			os.Remove(match)
		}
	}
}

func (a *BioinformaticsAnalyzer) SetMemoryLimit(limitBytes uint64) {
	a.maxMemory = limitBytes
}

type VariantQualityStats struct {
	TotalVariants     int
	PassedVariants    int
	LowQualityVariants int
	LowQDCount        int
	HighFSCount       int
	LowQualCount      int
	PassedSNPs       int
	PassedIndels      int
	LowQualitySNPs    int
	LowQualityIndels  int
}

func (a *BioinformaticsAnalyzer) RunVariantFiltration(vcfPath, referenceGenome, sampleID string) (string, error) {
	filteredVcfPath := fmt.Sprintf("%s/%s_filtered.vcf", a.workDir, sampleID)

	cmd := exec.Command("gatk", "VariantFiltration",
		"-R", referenceGenome,
		"-V", vcfPath,
		"-O", filteredVcfPath,
		"--filter-expression", "QD < 2.0",
		"--filter-name", "LowQD",
		"--filter-expression", "FS > 60.0",
		"--filter-name", "HighFS",
		"--filter-expression", "QUAL < 30.0",
		"--filter-name", "LowQual")
	cmd.Dir = a.workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("failed to start VariantFiltration: %w", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case err := <-done:
		if err != nil {
			return "", fmt.Errorf("VariantFiltration failed: %w", err)
		}
	case <-time.After(1 * time.Hour):
		cmd.Process.Kill()
		return "", fmt.Errorf("VariantFiltration timed out after 1 hour")
	}

	runtime.GC()
	return filteredVcfPath, nil
}

func (a *BioinformaticsAnalyzer) CalculateQualityStats(filteredVcfPath string) (*VariantQualityStats, error) {
	file, err := os.Open(filteredVcfPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	stats := &VariantQualityStats{}
	lineCount := 0

	reader := bufio.NewReaderSize(file, bufferSize)

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}

		lineCount++

		if strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.SplitN(line, "\t", 10)
		if len(fields) < 8 {
			continue
		}

		stats.TotalVariants++

		ref := fields[3]
		alt := fields[4]
		filter := fields[6]
		info := fields[7]

		isSNP := len(ref) == 1 && len(alt) == 1

		if filter == "PASS" {
			stats.PassedVariants++
			if isSNP {
				stats.PassedSNPs++
			} else {
				stats.PassedIndels++
			}
		} else {
			stats.LowQualityVariants++
			if isSNP {
				stats.LowQualitySNPs++
			} else {
				stats.LowQualityIndels++
			}

			if strings.Contains(filter, "LowQD") {
				stats.LowQDCount++
			}
			if strings.Contains(filter, "HighFS") {
				stats.HighFSCount++
			}
			if strings.Contains(filter, "LowQual") {
				stats.LowQualCount++
			}
		}

		if lineCount%100000 == 0 {
			runtime.Gosched()
		}
	}

	return stats, nil
}

func (a *BioinformaticsAnalyzer) MockRunVariantFiltration(sampleID string) (string, error) {
	for i := 0; i <= 100; i += 20 {
		runtime.Gosched()
		time.Sleep(30 * time.Millisecond)
	}
	runtime.GC()
	return fmt.Sprintf("%s/%s_filtered.vcf", a.workDir, sampleID), nil
}

func (a *BioinformaticsAnalyzer) MockCalculateQualityStats() *VariantQualityStats {
	return &VariantQualityStats{
		TotalVariants:     14690,
		PassedVariants:    12345,
		LowQualityVariants: 2345,
		LowQDCount:         890,
		HighFSCount:        567,
		LowQualCount:       987,
		PassedSNPs:       10890,
		PassedIndels:      1455,
		LowQualitySNPs:    1987,
		LowQualityIndels:   358,
	}
}
