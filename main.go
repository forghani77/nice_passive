package main

import (
	"bufio"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"

	"github.com/schollz/progressbar/v3"
)

// ANSI escape codes for colors
const (
	gray = "\033[90m"
	reset = "\033[0m"
)

// goodURL filters out URLs that are likely to be static assets based on file extensions.
func goodURL(rawURL string) bool {
	extensions := []string{
		".json", ".js", ".fnt", ".ogg", ".css", ".jpg", ".png", ".svg", ".img", ".gif",
		".exe", ".mp4", ".flv", ".pdf", ".doc", ".ogv", ".webm", ".wmv", ".webp", ".mov",
		".mp3", ".m4a", ".m4p", ".ppt", ".pptx", ".scss", ".tif", ".tiff", ".ttf",
		".otf", ".woff", ".woff2", ".bmp", ".ico", ".eot", ".htc", ".swf", ".rtf",
		".image", ".rf", ".txt", ".xml", ".zip",
	}

	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing URL '%s': %v\n", rawURL, err)
		return false
	}

	path := strings.ToLower(parsedURL.Path)
	for _, ext := range extensions {
		if strings.HasSuffix(path, ext) {
			return false
		}
	}
	return true
}

// getHostname extracts the hostname from a URL.
func getHostname(rawURL string) string {
	if strings.HasPrefix(rawURL, "http") {
		u, err := url.Parse(rawURL)
		if err != nil {
			return rawURL
		}
		return u.Hostname()
	}
	return rawURL
}

// runCommandInBash executes a shell command and returns the combined stdout/stderr.
func runCommandInBash(command string) (string, error) {
	cmd := exec.Command("bash", "-c", command)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return string(output), fmt.Errorf("command failed: %s, error: %w", command, err)
	}
	return string(output), nil
}

// runPassiveScan runs passive gathering tools for a single domain.
// It writes the results to a temporary file.
func runPassiveScan(domain string, tempFilePath string) error {
	commands := []string{
		fmt.Sprintf("echo https://%s/ >> %s", domain, tempFilePath),
		fmt.Sprintf("waybackurls %s | sort -u >> %s", domain, tempFilePath),
		fmt.Sprintf("gau %s --threads 1 --subs | sort -u >> %s", domain, tempFilePath),
	}

	for _, cmd := range commands {
		if _, err := runCommandInBash(cmd); err != nil {
			return fmt.Errorf("error running command for %s: %w", domain, err)
		}
	}
	return nil
}

// finalize reads a temporary file, filters and deduplicates URLs, and appends them
// to the final output file.
func finalize(tempFilePath string, outputFilePath string) (int, error) {
	uniqueLines := make(map[string]struct{})
	file, err := os.Open(tempFilePath)
	if err != nil {
		return 0, fmt.Errorf("error opening temp file %s: %w", tempFilePath, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" && goodURL(line) {
			uniqueLines[line] = struct{}{}
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("error reading temp file %s: %w", tempFilePath, err)
	}

	outputFile, err := os.OpenFile(outputFilePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return 0, fmt.Errorf("error opening output file %s: %w", outputFilePath, err)
	}
	defer outputFile.Close()

	for line := range uniqueLines {
		if _, err := outputFile.WriteString(line + "\n"); err != nil {
			return 0, fmt.Errorf("error writing to output file %s: %w", outputFilePath, err)
		}
	}

	return len(uniqueLines), nil
}

func main() {
	var domains []string
	outputFile := "urls.txt"

	// Define and parse the concurrency flag
	concurrency := flag.Int("c", 10, "Number of concurrent workers")
	flag.Parse()

	// Read domains from stdin
	stat, _ := os.Stdin.Stat()
	if (stat.Mode() & os.ModeCharDevice) == 0 {
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			domains = append(domains, getHostname(strings.TrimSpace(scanner.Text())))
		}
	} else if len(flag.Args()) > 0 {
		// Read domains from a file or a single domain from command-line argument
		inputPath := flag.Args()[0]
		fileInfo, err := os.Stat(inputPath)
		if err == nil && !fileInfo.IsDir() {
			file, err := os.Open(inputPath)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error opening input file: %v\n", err)
				os.Exit(1)
			}
			defer file.Close()
			scanner := bufio.NewScanner(file)
			for scanner.Scan() {
				domains = append(domains, getHostname(strings.TrimSpace(scanner.Text())))
			}
		} else {
			domains = append(domains, getHostname(inputPath))
		}
	} else {
		fmt.Println("Usage: nice_passive_go [-c <concurrency>] <domain.tld>")
		fmt.Println("Usage: nice_passive_go [-c <concurrency>] <domains.txt>")
		fmt.Println("Usage: cat domains.txt | nice_passive_go [-c <concurrency>]")
		os.Exit(1)
	}

	if len(domains) == 0 {
		fmt.Println("No domains provided.")
		os.Exit(1)
	}

	// Remove the output file if it exists to start fresh
	if _, err := os.Stat(outputFile); err == nil {
		os.Remove(outputFile)
	}

	fmt.Printf("Starting passive scan for %d domains with concurrency %d.\n", len(domains), *concurrency)

	var wg sync.WaitGroup
	tempFiles := make(chan string, len(domains))

	// Create a buffered channel to limit the number of concurrent goroutines
	sem := make(chan struct{}, *concurrency)

	// Create a progress bar before starting the goroutines
	bar := progressbar.Default(int64(len(domains)))

	for _, domain := range domains {
		wg.Add(1)
		sem <- struct{}{} // Acquire a semaphore slot
		go func(d string) {
			defer wg.Done()
			defer func() { <-sem }() // Release the semaphore slot
			
			// Defer the progress bar increment so it's called on completion or error
			defer bar.Add(1)

			tempFile, err := os.CreateTemp("", "passive-scan-")
			if err != nil {
				fmt.Printf("Error creating temp file for %s: %v\n", d, err)
				return
			}
			// Important: Close the temp file so other processes can write to it
			tempFile.Close()

			if err := runPassiveScan(d, tempFile.Name()); err != nil {
				fmt.Fprintf(os.Stderr, "Error scanning %s: %v\n", d, err)
			}
			tempFiles <- tempFile.Name()
		}(domain)
	}

	// Goroutine to close the channel after all workers are done
	go func() {
		wg.Wait()
		close(tempFiles)
	}()

	// Process results
	for tempFile := range tempFiles {
		// Finalize the results before removing the temp file
		if _, err := finalize(tempFile, outputFile); err != nil {
			fmt.Fprintf(os.Stderr, "Error finalizing results from %s: %v\n", tempFile, err)
		}
		os.Remove(tempFile) // Remove the temp file after its contents have been processed
	}
	
	fmt.Printf("\n")

	finalURLs, err := os.ReadFile(outputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading final output file: %v\n", err)
	}

	finalCount := len(strings.Split(string(finalURLs), "\n")) - 1 // -1 to account for trailing newline

	fmt.Printf("\nDone! Final URLs are saved to %s.\n", outputFile)
	fmt.Printf("Total URLs in file: %d\n", finalCount)
}

