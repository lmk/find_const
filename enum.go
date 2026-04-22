package main

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// calculateEnumValueFromFile 파일에서 enum 값 계산 (다른 파일의 enum도 참조)
func calculateEnumValueFromFile(filename string, targetLine int, targetName string, cache *ConstCache, searchPaths []string) string {
	// 먼저 모든 파일의 enum 값을 수집
	allFileEnumValues := make(map[string]int)
	allFileEnumAssignments := make(map[string]struct {
		valueStr string
		file     string
	})

	numberPattern := regexp.MustCompile(`^-?[0-9]+$`)
	hexPattern := regexp.MustCompile(`^-?0[xX][0-9a-fA-F]+$`)
	identPattern := regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	enumItemPattern := regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\b`)
	assignPattern := regexp.MustCompile(`=\s*([^,}]+)`)

	// 모든 파일에서 enum 수집
	for _, searchPath := range searchPaths {
		filepath.Walk(searchPath, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".h") {
				return nil
			}

			file, err := os.Open(path)
			if err != nil {
				return nil
			}
			defer file.Close()

			scanner := bufio.NewScanner(file)
			lineNum := 0
			inEnum := false
			currentValue := 0

			for scanner.Scan() {
				lineNum++
				line := scanner.Text()
				trimmedLine := strings.TrimSpace(line)

				if strings.Contains(line, "enum") && strings.Contains(line, "{") {
					inEnum = true
					currentValue = 0
					continue
				}

				if inEnum && strings.Contains(line, "}") {
					inEnum = false
					continue
				}

				if inEnum {
					if trimmedLine == "" || strings.HasPrefix(trimmedLine, "//") {
						continue
					}

					if matches := enumItemPattern.FindStringSubmatch(trimmedLine); matches != nil {
						itemName := matches[1]

						if assignMatches := assignPattern.FindStringSubmatch(line); assignMatches != nil {
							valueStr := strings.TrimSpace(assignMatches[1])
							allFileEnumAssignments[itemName] = struct {
								valueStr string
								file     string
							}{valueStr: valueStr, file: path}
						} else {
							allFileEnumValues[itemName] = currentValue
						}

						if strings.Contains(line, ",") {
							currentValue++
						}
					}
				}
			}
			return nil
		})
	}

	// 할당이 있는 enum 값 계산
	var resolveEnumRef func(string, map[string]bool) (int, bool)
	resolveEnumRef = func(valueStr string, visited map[string]bool) (int, bool) {
		valueStr = strings.TrimSpace(valueStr)
		valueStr = strings.TrimPrefix(valueStr, "(")
		valueStr = strings.TrimSuffix(valueStr, ")")

		if numberPattern.MatchString(valueStr) {
			if val, err := strconv.ParseInt(valueStr, 10, 64); err == nil {
				return int(val), true
			}
		}
		if hexPattern.MatchString(valueStr) {
			if val, err := strconv.ParseInt(valueStr, 0, 64); err == nil {
				return int(val), true
			}
		}
		if identPattern.MatchString(valueStr) {
			if visited[valueStr] {
				return 0, false
			}
			visited[valueStr] = true
			defer delete(visited, valueStr)

			if val, ok := allFileEnumValues[valueStr]; ok {
				return val, true
			}
			if assign, ok := allFileEnumAssignments[valueStr]; ok {
				if val, ok := resolveEnumRef(assign.valueStr, visited); ok {
					allFileEnumValues[valueStr] = val
					return val, true
				}
			}
			if const_, ok := cache.Get(valueStr); ok {
				visited2 := make(map[string]bool)
				resolved := resolveConstant(const_.Value, cache, 0, visited2)
				if val, err := strconv.Atoi(resolved); err == nil {
					return val, true
				}
			}
		}
		return 0, false
	}

	for itemName, assign := range allFileEnumAssignments {
		if _, ok := allFileEnumValues[itemName]; !ok {
			visited := make(map[string]bool)
			if val, ok := resolveEnumRef(assign.valueStr, visited); ok {
				allFileEnumValues[itemName] = val
			}
		}
	}

	// 이제 타겟 파일의 enum 값 계산
	return calculateEnumValue(filename, targetLine, targetName, cache, allFileEnumValues)
}

// calculateEnumValue enum 값 계산
func calculateEnumValue(filename string, targetLine int, targetName string, cache *ConstCache, allFileEnumValues map[string]int) string {
	file, err := os.Open(filename)
	if err != nil {
		return ""
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNum := 0
	inEnum := false
	enumStartLine := 0
	currentValue := 0

	assignPattern := regexp.MustCompile(`=\s*([^,}]+)`)
	numberPattern := regexp.MustCompile(`^-?[0-9]+$`)
	hexPattern := regexp.MustCompile(`^-?0[xX][0-9a-fA-F]+$`)
	identPattern := regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	enumItemPattern := regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\b`)

	// 파일 전체의 enum 항목들의 값을 저장하는 맵 (이름 -> 값)
	allEnumValues := make(map[string]int)
	// 전역 enum 값 맵과 병합 (다른 파일의 enum 값 포함)
	for k, v := range allFileEnumValues {
		allEnumValues[k] = v
	}
	// enum 항목들의 할당 표현식 저장 (이름 -> 표현식, 라인)
	type enumAssignment struct {
		valueStr string
		lineNum  int
	}
	enumAssignments := make(map[string]enumAssignment)

	// 첫 번째 패스: 파일의 모든 enum 항목 수집
	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmedLine := strings.TrimSpace(line)

		// enum 시작
		if strings.Contains(line, "enum") && strings.Contains(line, "{") {
			inEnum = true
			enumStartLine = lineNum
			currentValue = 0
			continue
		}

		// enum 종료
		if inEnum && strings.Contains(line, "}") {
			inEnum = false
			continue
		}

		if inEnum {
			// 빈 줄이나 주석 건너뛰기
			if trimmedLine == "" || strings.HasPrefix(trimmedLine, "//") {
				continue
			}

			// enum 항목 추출
			if matches := enumItemPattern.FindStringSubmatch(trimmedLine); matches != nil {
				itemName := matches[1]

				// 명시적 값 할당이 있는 경우
				if assignMatches := assignPattern.FindStringSubmatch(line); assignMatches != nil {
					valueStr := strings.TrimSpace(assignMatches[1])
					enumAssignments[itemName] = enumAssignment{valueStr: valueStr, lineNum: lineNum}
				}
				// 할당이 없는 경우는 세 번째 패스에서 처리

				// 다음 항목으로 이동 (콤마가 있으면)
				if strings.Contains(line, ",") {
					currentValue++
				}
			}
		}
	}

	// resolveEnumReference는 모든 enum 값을 참조할 수 있도록 함
	var resolveEnumReference func(string, map[string]bool) (int, bool)
	resolveEnumReference = func(valueStr string, visited map[string]bool) (int, bool) {
		valueStr = strings.TrimSpace(valueStr)
		// 괄호 제거
		valueStr = strings.TrimPrefix(valueStr, "(")
		valueStr = strings.TrimSuffix(valueStr, ")")

		// 숫자인 경우
		if numberPattern.MatchString(valueStr) {
			if val, err := strconv.ParseInt(valueStr, 10, 64); err == nil {
				return int(val), true
			}
		}
		// 16진수인 경우
		if hexPattern.MatchString(valueStr) {
			if val, err := strconv.ParseInt(valueStr, 0, 64); err == nil {
				return int(val), true
			}
		}
		// enum 항목 참조
		if identPattern.MatchString(valueStr) {
			// 순환 참조 방지
			if visited[valueStr] {
				return 0, false
			}
			visited[valueStr] = true
			defer delete(visited, valueStr)

			// 다른 파일의 enum 값 먼저 확인 (우선순위 높음)
			if val, ok := allFileEnumValues[valueStr]; ok {
				return val, true
			}
			// 현재 파일의 enum 값 확인
			if val, ok := allEnumValues[valueStr]; ok {
				return val, true
			}
			// 할당이 있는 경우 재귀적으로 계산
			if assign, ok := enumAssignments[valueStr]; ok {
				if val, ok := resolveEnumReference(assign.valueStr, visited); ok {
					allEnumValues[valueStr] = val
					return val, true
				}
			}
			// 캐시에서 찾기 (#define)
			if const_, ok := cache.Get(valueStr); ok {
				resolved := resolveConstant(const_.Value, cache, 0, make(map[string]bool))
				if val, err := strconv.Atoi(resolved); err == nil {
					return val, true
				}
			}
		}
		return 0, false
	}

	// 두 번째 패스: 할당이 있는 enum 항목들의 값 계산
	for itemName, assign := range enumAssignments {
		if _, ok := allEnumValues[itemName]; !ok {
			visited := make(map[string]bool)
			if val, ok := resolveEnumReference(assign.valueStr, visited); ok {
				allEnumValues[itemName] = val
			}
		}
	}

	// 세 번째 패스: 타겟 enum 블록을 다시 계산하여 정확한 값 찾기
	file.Close()
	file, err = os.Open(filename)
	if err != nil {
		return ""
	}
	defer file.Close()

	scanner = bufio.NewScanner(file)
	lineNum = 0
	inEnum = false
	enumStartLine = 0
	currentValue = 0

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		trimmedLine := strings.TrimSpace(line)

		// enum 시작
		if strings.Contains(line, "enum") && strings.Contains(line, "{") {
			inEnum = true
			enumStartLine = lineNum
			currentValue = 0
			continue
		}

		// enum 종료
		if inEnum && strings.Contains(line, "}") {
			// 타겟 라인이 이 enum 블록에 속하지 않으면 초기화
			if targetLine < enumStartLine || targetLine > lineNum {
				// 아무것도 하지 않음
			}
			inEnum = false
			continue
		}

		if inEnum {
			// 타겟 라인을 지나쳤는데 아직 값을 찾지 못했으면 빈 문자열 반환
			if lineNum > targetLine && enumStartLine > 0 {
				return ""
			}

			// 빈 줄이나 주석 건너뛰기
			if trimmedLine == "" || strings.HasPrefix(trimmedLine, "//") {
				continue
			}

			// enum 항목 추출
			if matches := enumItemPattern.FindStringSubmatch(trimmedLine); matches != nil {
				itemName := matches[1]

				// 명시적 값 할당이 있는 경우
				if assign, ok := enumAssignments[itemName]; ok && assign.lineNum == lineNum {
					visited := make(map[string]bool)
					if val, ok := resolveEnumReference(assign.valueStr, visited); ok {
						currentValue = val
						allEnumValues[itemName] = val
					}
				} else {
					// 할당이 없으면 currentValue를 사용하고 저장
					allEnumValues[itemName] = currentValue
				}

				// 타겟 항목인 경우 값 반환
				if lineNum == targetLine && itemName == targetName {
					return strconv.Itoa(allEnumValues[itemName])
				}

				// 다음 항목으로 이동 (콤마가 있으면)
				if strings.Contains(line, ",") {
					currentValue++
				}
			}
		}
	}

	return ""
}
