package main

import (
	"bufio"
	"path/filepath"
	"strings"
	"sync"

	"os"
)

// removeComments 주석 제거
func removeComments(line string) string {
	// // 주석 제거
	if idx := strings.Index(line, "//"); idx != -1 {
		line = line[:idx]
	}
	// /* */ 주석 제거 (간단한 경우)
	if idx := strings.Index(line, "/*"); idx != -1 {
		line = line[:idx]
	}
	return strings.TrimSpace(line)
}

// loadHeaderFiles 헤더 파일 로드
func loadHeaderFiles(searchPaths []string, cache *ConstCache) error {
	var wg sync.WaitGroup
	fileChan := make(chan string, 100)
	errChan := make(chan error, 1)

	// Worker pool
	numWorkers := 8
	for i := 0; i < numWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for file := range fileChan {
				if err := parseHeaderFile(file, cache); err != nil {
					select {
					case errChan <- err:
					default:
					}
					return
				}
			}
		}()
	}

	// 파일 목록 수집
	go func() {
		for _, searchPath := range searchPaths {
			filepath.Walk(searchPath, func(path string, info os.FileInfo, err error) error {
				if err != nil {
					return nil
				}
				if !info.IsDir() && strings.HasSuffix(path, ".h") {
					fileChan <- path
				}
				return nil
			})
		}
		close(fileChan)
	}()

	wg.Wait()
	close(errChan)

	if err := <-errChan; err != nil {
		return err
	}

	return nil
}

// parseHeaderFile 헤더 파일 파싱
func parseHeaderFile(filename string, cache *ConstCache) error {
	file, err := os.Open(filename)
	if err != nil {
		return nil // 에러 무시
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()

		// #define 매칭
		if matches := definePattern.FindStringSubmatch(line); matches != nil {
			name := matches[1]
			value := removeComments(matches[2])
			cache.Add(name, value, filename, lineNum)
		}
	}

	return scanner.Err()
}
