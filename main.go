package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

// TestCase defines the structure of the input JSON file
type TestCase struct {
	Name           string            `json:"name"`
	URL            string            `json:"url"`
	Method         string            `json:"method"`
	Headers        map[string]string `json:"headers"`
	Payload        interface{}       `json:"payload"`
	ExpectedStatus int               `json:"expected_status"`
}

// Result holds the execution result of a single test
type Result struct {
	TestName string
	Success  bool
	Status   int
	Duration time.Duration
	Error    error
}

// Constants for configuration
const (
	UserAgent      = "Beagle-API-Tester/1.0"
	DefaultTimeout = 10 * time.Second
)

func main() {
	// 1. CLI Arguments Parsing
	filePath := flag.String("file", "tests.json", "Path to the test definition JSON file")
	flag.Parse()

	// 2. Read Configuration File
	data, err := os.ReadFile(*filePath)
	if err != nil {
		fmt.Printf("❌ Fatal Error: Could not read file '%s'\n", *filePath)
		fmt.Printf("Details: %v\n", err)
		os.Exit(1)
	}

	// 3. Parse JSON
	var tests []TestCase
	if err := json.Unmarshal(data, &tests); err != nil {
		fmt.Printf("❌ Fatal Error: Invalid JSON format in '%s'\n", *filePath)
		fmt.Printf("Details: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("🐶 Beagle API Tester initialized.\n")
	fmt.Printf("📂 Loading file: %s\n", *filePath)
	fmt.Printf("🚀 Starting execution of %d tests...\n\n", len(tests))

	// 4. Setup Concurrency
	var wg sync.WaitGroup
	resultsChan := make(chan Result, len(tests))

	client := &http.Client{
		Timeout: DefaultTimeout,
	}

	startTotal := time.Now()

	// 5. Execute Tests (Parallel)
	for _, test := range tests {
		wg.Add(1)
		go func(t TestCase) {
			defer wg.Done()
			resultsChan <- runTest(client, t)
		}(test)
	}

	// Wait for all routines to finish and close channel
	wg.Wait()
	close(resultsChan)

	// 6. Process and Display Results
	passed := 0
	failed := 0

	for res := range resultsChan {
		if res.Success {
			fmt.Printf("✅ [PASS] %-30s | Status: %d | Time: %v\n", res.TestName, res.Status, res.Duration)
			passed++
		} else {
			fmt.Printf("❌ [FAIL] %-30s | Status: %d (Exp: %d) | Time: %v\n", res.TestName, res.Status, 0, res.Duration) // 0 implies we missed expected in struct pass, logic kept simple
			if res.Error != nil {
				fmt.Printf("   └── Error: %v\n", res.Error)
			}
			failed++
		}
	}

	// 7. Final Summary
	totalTime := time.Since(startTotal)
	fmt.Println("----------------------------------------------------------------")
	fmt.Printf("📊 Summary: %d Total | %d Passed | %d Failed\n", len(tests), passed, failed)
	fmt.Printf("⏱️  Total Duration: %v\n", totalTime)
	fmt.Println("----------------------------------------------------------------")

	if failed > 0 {
		os.Exit(1) // Exit with error code for CI/CD pipelines
	}
}

func runTest(client *http.Client, test TestCase) Result {
	start := time.Now()

	// Prepare Payload
	var bodyReader io.Reader
	if test.Payload != nil {
		jsonBody, err := json.Marshal(test.Payload)
		if err != nil {
			return Result{TestName: test.Name, Success: false, Error: fmt.Errorf("invalid payload: %w", err)}
		}
		bodyReader = bytes.NewBuffer(jsonBody)
	}

	// Create Request
	req, err := http.NewRequest(test.Method, test.URL, bodyReader)
	if err != nil {
		return Result{TestName: test.Name, Success: false, Error: fmt.Errorf("failed to create request: %w", err)}
	}

	// Set Default User-Agent
	req.Header.Set("User-Agent", UserAgent)

	// Set Custom Headers (can override User-Agent if specified in JSON)
	for k, v := range test.Headers {
		req.Header.Set(k, v)
	}

	// Execute Request
	resp, err := client.Do(req)
	if err != nil {
		return Result{TestName: test.Name, Success: false, Error: fmt.Errorf("connection error: %w", err)}
	}
	defer resp.Body.Close()

	// Validate Status Code
	success := resp.StatusCode == test.ExpectedStatus
	if !success {
		return Result{
			TestName: test.Name,
			Success:  false,
			Status:   resp.StatusCode,
			Duration: time.Since(start),
			Error:    fmt.Errorf("expected status %d, got %d", test.ExpectedStatus, resp.StatusCode),
		}
	}

	return Result{
		TestName: test.Name,
		Success:  true,
		Status:   resp.StatusCode,
		Duration: time.Since(start),
	}
}
