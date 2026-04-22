package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: find_const [OPTIONS] <search_term>")
		fmt.Println("Options:")
		fmt.Println("  -r, --refresh    Refresh cache (recompute all resolved values)")
		fmt.Println("  -v, --verbose    Show progress/header logs")
		fmt.Println("")
		fmt.Println("Examples:")
		fmt.Println("  find_const EINVAL              # Search by constant name")
		fmt.Println("  find_const 22                 # Search by value")
		fmt.Println("  find_const --refresh APCONF_SZ # Refresh cache and search")
		os.Exit(1)
	}

	// 명령줄 인자 파싱
	forceRefresh := false
	searchTerm := ""

	for i := 1; i < len(os.Args); i++ {
		arg := os.Args[i]
		if arg == "--refresh" || arg == "-r" {
			forceRefresh = true
		} else if arg == "--verbose" || arg == "-v" {
			verbose = true
		} else if searchTerm == "" {
			searchTerm = arg
		}
	}

	if searchTerm == "" {
		fmt.Fprintf(os.Stderr, "Error: search term is required\n")
		os.Exit(1)
	}

	// 설정 파일 로드
	// 1) 실행 파일 위치 디렉토리에서 우선 탐색
	// 2) 없으면 현재 작업 디렉토리에서 탐색(기존 동작)
	configPath := "find_const.yaml"
	if exePath, err := os.Executable(); err == nil && exePath != "" {
		exeDir := filepath.Dir(exePath)
		candidate := filepath.Join(exeDir, "find_const.yaml")
		if _, statErr := os.Stat(candidate); statErr == nil {
			configPath = candidate
		}
	}
	config, err := loadConfig(configPath)
	if err != nil {
		// 설정 파일 로드 실패해도 기본값 사용
		config = &Config{
			BasicTypes: map[string]int{
				"char":      1,
				"short":     2,
				"int":       4,
				"long":      8,
				"long long": 8,
				"float":     4,
				"double":    8,
				"void":      1,
				"uint":      4,
				"uint8_t":   1,
				"uint16_t":  2,
				"uint32_t":  4,
				"uint64_t":  8,
				"int8_t":    1,
				"int16_t":   2,
				"int32_t":   4,
				"int64_t":   8,
				"size_t":    8,
				"ssize_t":   8,
			},
			SearchPaths: []string{
				"/usr/include/",
				"/home/xms/src/h",
			},
		}
	}

	// 전역 변수에 설정 저장
	globalBasicTypes = config.BasicTypes
	globalSearchPaths = config.SearchPaths
	searchPaths := config.SearchPaths

	// 캐시 로드
	vPrintf("Loaded...")
	cache := NewConstCache()
	if err := loadHeaderFiles(searchPaths, cache); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	allConsts := cache.All()
	vPrintf(" %d constants\n", len(allConsts))

	// 숫자인지 영숫자인지 판별
	isNumber := numberPattern.MatchString(searchTerm) || hexPattern.MatchString(searchTerm)

	if isNumber {
		// 16진수를 10진수로 변환
		if hexPattern.MatchString(searchTerm) {
			if num, err := strconv.ParseInt(searchTerm, 0, 64); err == nil {
				searchTerm = strconv.FormatInt(num, 10)
			}
		}

		precomputeResolvedValues(cache, forceRefresh)
		enumCache := buildEnumValueCache(cache, searchPaths)
		vPrintf("\n=== Searching for value '%s' ===\n\n", searchTerm)
		searchByValue(searchTerm, cache, enumCache, searchPaths)
	} else {
		// 이름으로 검색하는 경우에도 Resolved 값을 미리 계산
		precomputeResolvedValues(cache, forceRefresh)
		vPrintf("\n=== Searching for name '%s' ===\n\n", searchTerm)
		searchByName(searchTerm, cache, searchPaths)
	}
}
