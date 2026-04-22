package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// searchByName 이름으로 검색
func searchByName(searchTerm string, cache *ConstCache, searchPaths []string) {
	found := false

	// 캐시에서 #define 검색
	if const_, ok := cache.Get(searchTerm); ok {
		fmt.Printf("%s\n", const_.File)
		fmt.Printf("   %d:#define %s %s\n", const_.Line, const_.Name, const_.Value)

		if const_.Resolved != const_.Value && const_.Resolved != "" {
			fmt.Printf("   => Resolved value: %s\n", const_.Resolved)
		} else if const_.Resolved == "" && strings.Contains(const_.Value, "sizeof") {
			// sizeof 표현식이 계산되지 않은 경우 다시 시도
			visited := make(map[string]bool)
			resolved := resolveConstant(const_.Value, cache, 0, visited)
			if resolved != const_.Value && resolved != "" {
				fmt.Printf("   => Resolved value: %s\n", resolved)
			}
		}
		fmt.Println()
		found = true
	}

	// enum과 const 검색
	// 정확히 검색어만 매칭 (다른 상수의 값으로 참조되는 경우 제외)
	// enum 항목은 등호 왼쪽에 있거나 콤마/중괄호로 끝나는 경우만
	// 주석이 있는 경우도 처리: EStaIdxPrevLong,		// comment
	// 패턴: 검색어가 라인의 시작 부분에 있고, 그 다음에 공백/탭, = 또는 , 또는 } 또는 줄 끝
	// \s*는 공백/탭을 의미하고, (?:...)는 non-capturing group
	// 주석이 있는 경우: EStaIdxPrevLong,		// comment 또는 EStaIdxPrevLong, // comment
	// 패턴: 라인 시작의 공백/탭, 검색어, 공백/탭, = 또는 , 또는 } 또는 줄 끝 (주석 포함)
	// 더 간단한 패턴: 검색어 다음에 공백/탭이 있고, 그 다음 = 또는 , 또는 } 또는 줄 끝
	enumPattern := regexp.MustCompile(fmt.Sprintf(`^\s*\b%s\s*(?:=|,|}|$).*`, regexp.QuoteMeta(searchTerm)))
	// 등호 오른쪽에 있는 경우를 제외하기 위한 패턴 (예: APP_BASE_MSGTYPE = NUM_OF_BASE_MSGTYPE)
	excludePattern := regexp.MustCompile(fmt.Sprintf(`=\s*%s\s*[,}]`, regexp.QuoteMeta(searchTerm)))

	// 이미 처리한 파일 경로를 추적하여 중복 출력 방지
	processedFiles := make(map[string]bool)

	for _, searchPath := range searchPaths {
		filepath.Walk(searchPath, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".h") {
				return nil
			}

			// 이미 처리한 파일은 건너뛰기 (중복 방지)
			if processedFiles[path] {
				return nil
			}
			processedFiles[path] = true

			file, err := os.Open(path)
			if err != nil {
				return nil
			}
			defer file.Close()

			scanner := bufio.NewScanner(file)
			lineNum := 0
			localFound := false
			// 전처리기 지시문 추적: #if 0 블록만 제외
			// (헤더가드 같은 #ifndef가 중첩되어도 #if 0의 #endif에서 정상 복구되도록 스택으로 관리)
			type ppFrame struct {
				kind   string // "if0" | "other"
				inElse bool
			}
			ppStack := make([]ppFrame, 0, 8)
			inIf0Disabled := func() bool {
				for _, f := range ppStack {
					if f.kind == "if0" && !f.inElse {
						return true
					}
				}
				return false
			}

			for scanner.Scan() {
				lineNum++
				line := scanner.Text()
				trimmedLine := strings.TrimSpace(line)

				// 전처리기 지시문 처리
				if strings.HasPrefix(trimmedLine, "#") {
					if strings.HasPrefix(trimmedLine, "#if") {
						// "#if 0" 또는 "#if (0)"만 비활성화로 처리
						rest := strings.TrimSpace(strings.TrimPrefix(trimmedLine, "#if"))
						isIf0 := rest == "0" || strings.HasPrefix(rest, "0 ") || rest == "(0)" || strings.HasPrefix(rest, "(0) ")
						kind := "other"
						if isIf0 {
							kind = "if0"
						}
						ppStack = append(ppStack, ppFrame{kind: kind, inElse: false})
						continue
					}
					if strings.HasPrefix(trimmedLine, "#ifdef") || strings.HasPrefix(trimmedLine, "#ifndef") || strings.HasPrefix(trimmedLine, "#elif") {
						ppStack = append(ppStack, ppFrame{kind: "other", inElse: false})
						continue
					}
					if strings.HasPrefix(trimmedLine, "#else") {
						if len(ppStack) > 0 {
							ppStack[len(ppStack)-1].inElse = true
						}
						continue
					}
					if strings.HasPrefix(trimmedLine, "#endif") {
						if len(ppStack) > 0 {
							ppStack = ppStack[:len(ppStack)-1]
						}
						continue
					}
				}

				// #if 0 비활성화 블록은 건너뛰기
				if inIf0Disabled() {
					continue
				}

				// #define은 이미 처리했으므로 제외
				if strings.Contains(line, "#define") {
					continue
				}

				// 등호 오른쪽에 있는 경우는 제외 (참조하는 경우)
				if excludePattern.MatchString(line) {
					continue
				}

				// 검색어가 정확히 매칭되는 경우만 (enum 항목 정의)
				// 여러 패턴을 시도하여 주석이 있는 경우도 처리
				matched := false
				
				// 먼저 검색어가 라인에 포함되어 있는지 확인
				if !strings.Contains(line, searchTerm) {
					continue
				}
				
				// 검색어의 위치 찾기
				idx := strings.Index(line, searchTerm)
				if idx < 0 {
					continue
				}
				
				// 검색어 앞부분 확인 (공백/탭만 있어야 함)
				prefix := line[:idx]
				prefixTrimmed := strings.TrimSpace(prefix)
				// prefix가 비어있거나 공백/탭만 있어야 함
				if prefixTrimmed != "" {
					// 공백/탭만 있는지 확인
					if !regexp.MustCompile(`^\s+$`).MatchString(prefix) {
						continue
					}
				}
				
				// 검색어 뒷부분 확인
				remainder := line[idx+len(searchTerm):]
				
				// 패턴 1: 기본 패턴 (등호, 콤마, 중괄호, 줄 끝)
				if enumPattern.MatchString(line) {
					matched = true
				}
				
				// 패턴 2: 콤마가 있는 경우 (주석 포함)
				// 예: EStaIdxPrevLong,		// comment
				if !matched {
					// 공백/탭 다음에 콤마가 오는지 확인
					if matched, _ := regexp.MatchString(`^\s*,`, remainder); matched {
						matched = true
					}
				}
				
				// 패턴 3: 등호가 있는 경우
				// 예: EStaIdxPrevShort = 0,
				if !matched {
					if matched, _ := regexp.MatchString(`^\s*=`, remainder); matched {
						matched = true
					}
				}
				
				// 패턴 4: 중괄호로 끝나는 경우
				if !matched {
					if matched, _ := regexp.MatchString(`^\s*}`, remainder); matched {
						matched = true
					}
				}
				
				// 패턴 5: 줄 끝으로 끝나는 경우 (콤마 없이)
				if !matched {
					if strings.TrimSpace(remainder) == "" {
						matched = true
					}
				}
				
				if matched {
					if !localFound {
						fmt.Printf("%s\n", path)
						localFound = true
						found = true
					}
					fmt.Printf("   %d:%s\n", lineNum, line)

					// enum 값 계산 시도
					if enumValue := calculateEnumValueFromFile(path, lineNum, searchTerm, cache, searchPaths); enumValue != "" {
						fmt.Printf("  => enum value: %s\n", enumValue)
					}
				}
			}

			if localFound {
				fmt.Println()
			}

			return nil
		})
	}

	if !found {
		fmt.Println("No results found.")
	}
}

// EnumValueCache enum 값 캐시 구조
type EnumValueCache struct {
	// 파일명 -> (항목명 -> (값, 라인번호, 라인내용))
	values map[string]map[string]struct {
		value string
		line  int
		text  string
	}
}

// buildEnumValueCache 모든 enum 값을 미리 계산하여 캐시에 저장
// calculateEnumValueFromFile의 로직을 재사용하되, 모든 파일을 한 번만 스캔
func buildEnumValueCache(cache *ConstCache, searchPaths []string) *EnumValueCache {
	enumCache := &EnumValueCache{
		values: make(map[string]map[string]struct {
			value string
			line  int
			text  string
		}),
	}

	vPrintf("Cache Building...")

	// calculateEnumValueFromFile의 첫 번째 부분과 동일한 로직으로 모든 enum 수집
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

	// 모든 enum 항목 정보 저장 (파일명, 라인번호, 항목명, 텍스트)
	type enumItemInfo struct {
		file     string
		lineNum  int
		itemName string
		text     string
	}
	var allEnumItems []enumItemInfo

	// 모든 파일에서 enum 수집 (한 번만 스캔)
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

						allEnumItems = append(allEnumItems, enumItemInfo{
							file:     path,
							lineNum:  lineNum,
							itemName: itemName,
							text:     line,
						})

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

	// 할당이 있는 enum 값 계산 (calculateEnumValueFromFile의 두 번째 부분과 동일)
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

	// 각 파일의 enum 블록을 다시 순회하여 정확한 값 계산
	// allFileEnumValues를 사용하되, 각 파일의 enum 블록 내에서 currentValue를 올바르게 관리
	fileProcessed := make(map[string]bool)

	for _, item := range allEnumItems {
		if fileProcessed[item.file] {
			continue
		}
		fileProcessed[item.file] = true

		file, err := os.Open(item.file)
		if err != nil {
			continue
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

					// 할당이 있는 경우
					if assign, ok := allFileEnumAssignments[itemName]; ok && assign.file == item.file {
						visited := make(map[string]bool)
						if val, ok := resolveEnumRef(assign.valueStr, visited); ok {
							currentValue = val
							allFileEnumValues[itemName] = val
						}
					} else {
						// 할당이 없으면 currentValue 사용
						allFileEnumValues[itemName] = currentValue
					}

					// 캐시에 저장
					if enumCache.values[item.file] == nil {
						enumCache.values[item.file] = make(map[string]struct {
							value string
							line  int
							text  string
						})
					}

					// 해당 항목의 텍스트 찾기
					var itemText string
					for _, enumItem := range allEnumItems {
						if enumItem.file == item.file && enumItem.lineNum == lineNum && enumItem.itemName == itemName {
							itemText = enumItem.text
							break
						}
					}

					// allEnumValues에 저장된 값을 사용 (currentValue가 아닌)
					enumCache.values[item.file][itemName] = struct {
						value string
						line  int
						text  string
					}{value: strconv.Itoa(allFileEnumValues[itemName]), line: lineNum, text: itemText}

					if strings.Contains(line, ",") {
						currentValue++
					}
				}
			}
		}
	}

	vPrintf(" %d enum values\n", len(allEnumItems))
	return enumCache
}

// searchByValue 값으로 검색
func searchByValue(searchTerm string, cache *ConstCache, enumCache *EnumValueCache, searchPaths []string) {
	fileResults := make(map[string][]string)

	// 캐시에서 검색
	all := cache.All()
	for _, const_ := range all {
		if const_.Resolved == searchTerm {
			key := const_.File
			line := fmt.Sprintf("%d:#define %s %s", const_.Line, const_.Name, const_.Value)
			fileResults[key] = append(fileResults[key], line)
		}
	}

	// 파일별로 출력
	for file, lines := range fileResults {
		fmt.Printf("%s\n", file)
		for _, line := range lines {
			fmt.Printf("   %s\n", line)

			// 값 추적 표시
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				if matches := definePattern.FindStringSubmatch(parts[1]); matches != nil {
					name := matches[1]
					if const_, ok := cache.Get(name); ok {
						if const_.Value != const_.Resolved {
							fmt.Printf("   => Resolved value: %s\n", const_.Resolved)
						}
					}
				}
			}
		}
		fmt.Println()
	}

	// enum 값 검색 - 캐시에서 검색
	enumFound := false
	for path, items := range enumCache.values {
		// 이미 출력한 파일은 건너뛰기
		if _, exists := fileResults[path]; exists {
			continue
		}

		localFound := false
		for _, item := range items {
			if item.value == searchTerm {
				if !localFound {
					fmt.Printf("%s\n", path)
					localFound = true
					enumFound = true
				}
				fmt.Printf("   %d:%s\n", item.line, item.text)
				fmt.Printf("  => enum value: %s\n", item.value)
			}
		}

		if localFound {
			fmt.Println()
		}
	}

	if len(fileResults) == 0 && !enumFound {
		fmt.Println("No results found.")
	}
}
