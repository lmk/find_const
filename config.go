package main

import (
	"os"
	"strconv"
	"strings"
	"unsafe"
)

// loadConfig YAML 설정 파일 로드
func loadConfig(configPath string) (*Config, error) {
	config := &Config{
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
			"/inticube/sms/src/h",
			"/inticube/sms/ngf/src/h",
		},
	}

	// 흔히 사용하는 typedef(struct timeval)인 timeval_t 기본 크기 설정
	// 64-bit: struct timeval은 보통 16바이트(2 * long), 32-bit: 8바이트
	if _, ok := config.BasicTypes["timeval_t"]; !ok {
		if unsafe.Sizeof(uintptr(0)) == 8 {
			config.BasicTypes["timeval_t"] = 16
		} else {
			config.BasicTypes["timeval_t"] = 8
		}
	}

	// 파일이 없으면 기본값 반환
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return config, nil
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return config, nil // 파일 읽기 실패해도 기본값 사용
	}

	// 간단한 YAML 파싱
	lines := strings.Split(string(data), "\n")
	inBasicTypes := false
	inSearchPaths := false

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// 섹션 확인
		if strings.HasSuffix(line, ":") {
			section := strings.TrimSuffix(line, ":")
			inBasicTypes = (section == "basicTypes")
			inSearchPaths = (section == "searchPaths")
			continue
		}

		// basicTypes 파싱
		if inBasicTypes {
			if strings.Contains(line, ":") {
				parts := strings.SplitN(line, ":", 2)
				if len(parts) == 2 {
					key := strings.TrimSpace(parts[0])
					value := strings.TrimSpace(parts[1])
					if val, err := strconv.Atoi(value); err == nil {
						config.BasicTypes[key] = val
					}
				}
			}
		}

		// searchPaths 파싱
		if inSearchPaths {
			if strings.HasPrefix(line, "-") {
				path := strings.TrimSpace(strings.TrimPrefix(line, "-"))
				path = strings.TrimSpace(path)
				if path != "" {
					config.SearchPaths = append(config.SearchPaths, path)
				}
			}
		}
	}

	return config, nil
}
