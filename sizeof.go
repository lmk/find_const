package main

import (
	"bufio"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"os"
)

type typeLayout struct {
	size  int
	align int
}

func alignUp(n, align int) int {
	if align <= 0 {
		return n
	}
	rem := n % align
	if rem == 0 {
		return n
	}
	return n + (align - rem)
}

func clampAlign(align int) int {
	if align <= 0 {
		return 1
	}
	// 64-bit 기준으로 과도한 정렬은 8로 캡
	if align > 8 {
		return 8
	}
	return align
}

func normalizeTypeName(typeStr string) string {
	// 포인터/배열 기호 제거(기본 타입 추출 목적)
	typeStr = strings.ReplaceAll(typeStr, "*", " ")
	typeStr = strings.TrimSpace(typeStr)
	if typeStr == "" {
		return ""
	}
	toks := strings.Fields(typeStr)
	if len(toks) == 0 {
		return ""
	}

	// qualifier 제거
	filtered := make([]string, 0, len(toks))
	for _, t := range toks {
		switch t {
		case "const", "volatile", "signed", "unsigned", "struct", "enum", "union":
			continue
		default:
			filtered = append(filtered, t)
		}
	}
	if len(filtered) == 0 {
		filtered = toks
	}

	// long long 처리
	longCount := 0
	for _, t := range filtered {
		if t == "long" {
			longCount++
		}
	}
	if longCount >= 2 {
		return "long long"
	}

	// 마지막 토큰이 typedef 이름인 경우가 많음
	// 하지만 기본 타입 키워드가 있으면 그걸 우선
	has := func(x string) bool {
		for _, t := range filtered {
			if t == x {
				return true
			}
		}
		return false
	}
	switch {
	case has("char"):
		return "char"
	case has("short"):
		return "short"
	case has("int"):
		return "int"
	case has("long"):
		return "long"
	case has("float"):
		return "float"
	case has("double"):
		return "double"
	}

	return filtered[len(filtered)-1]
}

func basicLayout(typeName string) (typeLayout, bool) {
	if typeName == "" {
		return typeLayout{}, false
	}
	if sz, ok := globalBasicTypes[typeName]; ok {
		al := 1
		switch {
		case sz >= 8:
			al = 8
		case sz == 4:
			al = 4
		case sz == 2:
			al = 2
		default:
			al = 1
		}
		return typeLayout{size: sz, align: al}, true
	}
	return typeLayout{}, false
}

func calculateTypeLayout(typeName string, cache *ConstCache, searchPaths []string, visiting map[string]bool) (typeLayout, bool) {
	typeName = strings.TrimSpace(typeName)
	if typeName == "" {
		return typeLayout{}, false
	}
	typeName = normalizeTypeName(typeName)

	if l, ok := basicLayout(typeName); ok {
		return l, true
	}

	// 순환 참조 방지(자기 자신 포함)
	if visiting[typeName] {
		return typeLayout{size: 8, align: 8}, true
	}
	visiting[typeName] = true
	defer delete(visiting, typeName)

	// 구조체 타입인 경우 정의를 찾아서 크기 계산
	structDef := findStructDefinition(typeName, searchPaths)
	if structDef == "" {
		return typeLayout{size: 8, align: 8}, true // 알 수 없는 타입은 포인터급으로 가정
	}

	sz, al := parseStructLayout(structDef, cache, searchPaths, visiting)
	if sz <= 0 {
		return typeLayout{size: 8, align: 8}, true
	}
	return typeLayout{size: sz, align: al}, true
}

// calculateSizeof sizeof 표현식 계산
func calculateSizeof(typeName string, cache *ConstCache, searchPaths []string) string {
	if l, ok := calculateTypeLayout(typeName, cache, searchPaths, make(map[string]bool)); ok && l.size > 0 {
		return strconv.Itoa(l.size)
	}

	return ""
}

// calculateStructSize 구조체 크기 계산
func calculateStructSize(typeName string, cache *ConstCache, searchPaths []string) string {
	l, ok := calculateTypeLayout(typeName, cache, searchPaths, make(map[string]bool))
	if !ok || l.size <= 0 {
		return ""
	}
	return strconv.Itoa(l.size)
}

// parseStructLayout 구조체 정의에서 크기/정렬 계산 (필드별 패딩 반영)
func parseStructLayout(structDef string, cache *ConstCache, searchPaths []string, visiting map[string]bool) (int, int) {
	// 필드 패턴: 타입 필드명[배열크기];
	// 예: int filter; 또는 char originator[MAX_MDN_LEN];
	fieldPattern := regexp.MustCompile(`(\w+(?:\s+\w+)*)\s+\w+(?:\[([^\]]+)\])?\s*;`)
	offset := 0
	maxAlign := 1
	lines := strings.Split(structDef, "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "/*") {
			continue
		}

		// 구조체 시작/종료 라인 제외
		if strings.Contains(line, "typedef") || strings.Contains(line, "struct") ||
			(strings.Contains(line, "}") && strings.Contains(line, ";")) {
			continue
		}

		// 필드 패턴 매칭 시도
		matched := false
		if matches := fieldPattern.FindStringSubmatch(line); matches != nil {
			typeStr := strings.TrimSpace(matches[1])
			arraySizeStr := matches[2]

			// 포인터는 8바이트로 가정
			if strings.Contains(line, "*") {
				fieldAlign := 8
				offset = alignUp(offset, fieldAlign)
				offset += 8
				if fieldAlign > maxAlign {
					maxAlign = fieldAlign
				}
				matched = true
			} else {
				l, _ := calculateTypeLayout(typeStr, cache, searchPaths, visiting)
				fieldSize := l.size
				fieldAlign := clampAlign(l.align)

				// 배열 크기 처리
				if arraySizeStr != "" {
					n := 0
					if arraySizeNum, err := strconv.Atoi(arraySizeStr); err == nil {
						n = arraySizeNum
					} else {
						resolvedSize := resolveConstant(arraySizeStr, cache, 0, make(map[string]bool))
						if size, err := strconv.Atoi(resolvedSize); err == nil {
							n = size
						}
					}
					if n > 0 {
						fieldSize *= n
					}
				}

				offset = alignUp(offset, fieldAlign)
				offset += fieldSize
				if fieldAlign > maxAlign {
					maxAlign = fieldAlign
				}
				matched = true
			}
			matched = true
		}

		// 필드 패턴이 매칭되지 않는 경우, 탭으로 구분된 필드 시도
		// 예: int		filter; 또는 char	originator[MAX_MDN_LEN];
		if !matched {
			parts := strings.Fields(line)
			if len(parts) >= 2 && strings.HasSuffix(line, ";") {
				typeStr := parts[0]
				fieldName := parts[1]

				// 배열 크기 추출
				arraySizeStr := ""
				if idx := strings.Index(fieldName, "["); idx != -1 {
					if idx2 := strings.Index(fieldName, "]"); idx2 != -1 {
						arraySizeStr = fieldName[idx+1 : idx2]
					}
				}

				// 포인터는 8바이트로 가정
				if strings.Contains(fieldName, "*") || strings.Contains(typeStr, "*") {
					fieldAlign := 8
					offset = alignUp(offset, fieldAlign)
					offset += 8
					if fieldAlign > maxAlign {
						maxAlign = fieldAlign
					}
				} else {
					l, _ := calculateTypeLayout(typeStr, cache, searchPaths, visiting)
					fieldSize := l.size
					fieldAlign := clampAlign(l.align)

					// 배열 크기 처리
					if arraySizeStr != "" {
						n := 0
						if arraySizeNum, err := strconv.Atoi(arraySizeStr); err == nil {
							n = arraySizeNum
						} else {
							resolvedSize := resolveConstant(arraySizeStr, cache, 0, make(map[string]bool))
							if size, err := strconv.Atoi(resolvedSize); err == nil {
								n = size
							}
						}
						if n > 0 {
							fieldSize *= n
						}
					}

					offset = alignUp(offset, fieldAlign)
					offset += fieldSize
					if fieldAlign > maxAlign {
						maxAlign = fieldAlign
					}
				}
			}
		}
	}

	maxAlign = clampAlign(maxAlign)
	finalSize := alignUp(offset, maxAlign)
	return finalSize, maxAlign
}

// findStructDefinition 구조체 정의 찾기
func findStructDefinition(typeName string, searchPaths []string) string {
	var result strings.Builder
	found := false

	for _, searchPath := range searchPaths {
		filepath.Walk(searchPath, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".h") {
				return nil
			}

			if found {
				return filepath.SkipAll
			}

			file, err := os.Open(path)
			if err != nil {
				return nil
			}
			defer file.Close()

			scanner := bufio.NewScanner(file)
			inStruct := false
			braceCount := 0
			started := false

			for scanner.Scan() {
				line := scanner.Text()
				trimmedLine := strings.TrimSpace(line)

				// typedef struct 시작
				if strings.Contains(trimmedLine, "typedef") && strings.Contains(trimmedLine, "struct") {
					// 구조체 이름이 포함되어 있는지 확인 (예: typedef struct _trace_cond_t)
					// 또는 나중에 나올 수 있음 (예: } trace_cond_t;)
					started = true
					inStruct = false
					braceCount = 0
					result.Reset()
					result.WriteString(line)
					result.WriteString("\n")

					// 같은 라인에 {가 있으면
					if strings.Contains(trimmedLine, "{") {
						inStruct = true
						braceCount = strings.Count(trimmedLine, "{") - strings.Count(trimmedLine, "}")
					}

					// 한 줄에 끝나는 경우
					if strings.Contains(trimmedLine, "}") && strings.Contains(trimmedLine, typeName) {
						found = true
						return filepath.SkipAll
					}
					continue
				}

				// typedef struct 다음 라인에서 { 시작
				if started && !inStruct && strings.Contains(trimmedLine, "{") {
					inStruct = true
					braceCount = strings.Count(trimmedLine, "{") - strings.Count(trimmedLine, "}")
					result.WriteString(line)
					result.WriteString("\n")
					continue
				}

				if inStruct {
					result.WriteString(line)
					result.WriteString("\n")
					braceCount += strings.Count(trimmedLine, "{") - strings.Count(trimmedLine, "}")

					// 구조체 종료 확인
					if strings.Contains(trimmedLine, "}") && braceCount <= 0 {
						// 구조체 이름 확인 (} 다음에 typeName이 오는 패턴)
						// 예: } trace_cond_t;
						if strings.Contains(trimmedLine, typeName) {
							found = true
							return filepath.SkipAll
						}
						// 구조체가 끝났지만 이름이 맞지 않으면 리셋
						inStruct = false
						started = false
						result.Reset()
					}
				} else if started {
					// 아직 {를 만나지 못한 경우
					result.WriteString(line)
					result.WriteString("\n")
					if strings.Contains(trimmedLine, "{") {
						inStruct = true
						braceCount = strings.Count(trimmedLine, "{") - strings.Count(trimmedLine, "}")
					}
				}
			}

			return nil
		})

		if found {
			break
		}
	}

	if found {
		return result.String()
	}
	return ""
}
