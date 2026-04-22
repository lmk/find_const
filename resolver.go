package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// evalIntExpr evaluates an integer expression with C-like precedence:
// - parentheses
// - * and / before + and -
// Supports unary +/-.
func evalIntExpr(expr string) (int64, bool) {
	// Remove spaces
	s := strings.ReplaceAll(expr, " ", "")
	s = strings.ReplaceAll(s, "\t", "")
	if s == "" {
		return 0, false
	}

	type parser struct {
		s string
		i int
	}
	p := &parser{s: s, i: 0}

	var parseExpr func() (int64, bool)
	var parseTerm func() (int64, bool)
	var parseFactor func() (int64, bool)

	parseExpr = func() (int64, bool) {
		v, ok := parseTerm()
		if !ok {
			return 0, false
		}
		for p.i < len(p.s) {
			op := p.s[p.i]
			if op != '+' && op != '-' {
				break
			}
			p.i++
			rhs, ok := parseTerm()
			if !ok {
				return 0, false
			}
			if op == '+' {
				v += rhs
			} else {
				v -= rhs
			}
		}
		return v, true
	}

	parseTerm = func() (int64, bool) {
		v, ok := parseFactor()
		if !ok {
			return 0, false
		}
		for p.i < len(p.s) {
			op := p.s[p.i]
			if op != '*' && op != '/' {
				break
			}
			p.i++
			rhs, ok := parseFactor()
			if !ok {
				return 0, false
			}
			if op == '*' {
				v *= rhs
			} else {
				if rhs == 0 {
					return 0, false
				}
				v /= rhs
			}
		}
		return v, true
	}

	parseFactor = func() (int64, bool) {
		if p.i >= len(p.s) {
			return 0, false
		}
		// unary
		if p.s[p.i] == '+' || p.s[p.i] == '-' {
			sign := int64(1)
			if p.s[p.i] == '-' {
				sign = -1
			}
			p.i++
			v, ok := parseFactor()
			if !ok {
				return 0, false
			}
			return sign * v, true
		}
		// parentheses
		if p.s[p.i] == '(' {
			p.i++
			v, ok := parseExpr()
			if !ok {
				return 0, false
			}
			if p.i >= len(p.s) || p.s[p.i] != ')' {
				return 0, false
			}
			p.i++
			return v, true
		}
		// number
		start := p.i
		for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
			p.i++
		}
		if start == p.i {
			return 0, false
		}
		n, err := strconv.ParseInt(p.s[start:p.i], 10, 64)
		if err != nil {
			return 0, false
		}
		return n, true
	}

	v, ok := parseExpr()
	if !ok {
		return 0, false
	}
	if p.i != len(p.s) {
		return 0, false
	}
	return v, true
}

// resolveConstant 상수 값 재귀적으로 해석
func resolveConstant(value string, cache *ConstCache, depth int, visited map[string]bool) string {
	if depth > 10 {
		return value
	}

	value = strings.TrimSpace(value)

	// 문자열 리터럴인 경우 그대로 반환 (치환하지 않음)
	if strings.HasPrefix(value, `"`) && strings.HasSuffix(value, `"`) {
		return value
	}

	// 숫자인 경우
	if numberPattern.MatchString(value) {
		return value
	}

	// 16진수인 경우
	if hexPattern.MatchString(value) {
		if num, err := strconv.ParseInt(value, 0, 64); err == nil {
			return strconv.FormatInt(num, 10)
		}
	}

	// 단순 상수 참조
	if identPattern.MatchString(value) && len(value) == len(identPattern.FindString(value)) {
		if visited[value] {
			return value // 순환 참조 방지
		}
		if const_, ok := cache.Get(value); ok {
			visited[value] = true
			resolved := resolveConstant(const_.Value, cache, depth+1, visited)
			delete(visited, value)
			return resolved
		}
	}

	// sizeof 표현식 처리 (먼저 처리)
	// sizeof(trace_cond_t) 같은 패턴 매칭
	resolved := value
	for strings.Contains(resolved, "sizeof") {
		if matches := sizeofPattern.FindStringSubmatch(resolved); matches != nil && len(matches) > 1 {
			typeName := matches[1]
			if size := calculateSizeof(typeName, cache, globalSearchPaths); size != "" {
				// sizeof 표현식을 계산된 값으로 치환
				resolved = strings.Replace(resolved, matches[0], size, 1)
			} else {
				break // 계산할 수 없으면 중단
			}
		} else {
			break // 매칭되지 않으면 중단
		}
	}

	// 표현식 - 참조된 식별자만 치환
	// 반복적으로 치환하여 모든 상수 참조를 해결
	maxIterations := 10
	for iteration := 0; iteration < maxIterations; iteration++ {
		// 문자열 리터럴 안의 식별자는 치환하지 않도록 처리
		// 문자열 리터럴을 보호하기 위해 임시로 마스킹
		stringPattern := regexp.MustCompile(`"[^"]*"`)
		stringMatches := stringPattern.FindAllString(resolved, -1)
		stringPlaceholders := make(map[string]string)
		maskedResolved := resolved
		
		// 문자열 리터럴을 플레이스홀더로 교체
		for i, match := range stringMatches {
			placeholder := fmt.Sprintf("__STRING_%d__", i)
			stringPlaceholders[placeholder] = match
			maskedResolved = strings.Replace(maskedResolved, match, placeholder, 1)
		}

		identifiers := identPattern.FindAllString(maskedResolved, -1)
		changed := false

		for _, ident := range identifiers {
			// 플레이스홀더는 건너뛰기
			if strings.HasPrefix(ident, "__STRING_") {
				continue
			}
			if visited[ident] {
				continue
			}
			if const_, ok := cache.Get(ident); ok {
				visited[ident] = true
				refResolved := resolveConstant(const_.Value, cache, depth+1, visited)
				delete(visited, ident)

				// 정확한 단어 경계에서만 치환
				wordBoundary := regexp.MustCompile(`\b` + regexp.QuoteMeta(ident) + `\b`)
				newMaskedResolved := wordBoundary.ReplaceAllString(maskedResolved, refResolved)
				if newMaskedResolved != maskedResolved {
					maskedResolved = newMaskedResolved
					changed = true
				}
			}
		}

		// 플레이스홀더를 원래 문자열로 복원
		for placeholder, original := range stringPlaceholders {
			maskedResolved = strings.Replace(maskedResolved, placeholder, original, 1)
		}
		resolved = maskedResolved

		// sizeof 표현식이 새로 나타날 수 있으므로 다시 확인
		for strings.Contains(resolved, "sizeof") {
			if matches := sizeofPattern.FindStringSubmatch(resolved); matches != nil && len(matches) > 1 {
				typeName := matches[1]
				if size := calculateSizeof(typeName, cache, globalSearchPaths); size != "" {
					oldResolved := resolved
					resolved = strings.Replace(resolved, matches[0], size, 1)
					if resolved != oldResolved {
						changed = true
					} else {
						break
					}
				} else {
					break
				}
			} else {
				break
			}
		}

		if !changed {
			break
		}
	}

	// 괄호로 둘러싸인 표현식의 괄호 제거 (산술 계산 전에)
	// 반복적으로 괄호 제거 (중첩된 괄호 처리)
	for strings.HasPrefix(resolved, "(") && strings.HasSuffix(resolved, ")") {
		inner := strings.TrimSpace(resolved[1 : len(resolved)-1])
		// 내부가 숫자와 연산자만 있는지 확인 (식별자가 없어야 함)
		if matched, _ := regexp.MatchString(`^[\d\s*/+\-()]+$`, inner); matched {
			// 괄호가 제대로 매칭되는지 확인 (중첩 괄호 고려)
			openCount := 0
			valid := true
			for _, ch := range inner {
				if ch == '(' {
					openCount++
				} else if ch == ')' {
					openCount--
					if openCount < 0 {
						valid = false
						break
					}
				}
			}
			if valid && openCount == 0 {
				resolved = inner
			} else {
				break
			}
		} else {
			break
		}
	}

	// 산술 표현식 평가 (연산자 우선순위 반영)
	if matched, _ := regexp.MatchString(`^[\d\s*/+\-()]+$`, resolved); matched {
		if v, ok := evalIntExpr(resolved); ok {
			resolved = strconv.FormatInt(v, 10)
		}
	}

	// 최종적으로 숫자만 남았는지 확인
	if numberPattern.MatchString(resolved) {
		return resolved
	}

	// resolved가 변경되었으면 재귀적으로 다시 해석 시도
	if resolved != value {
		visited2 := make(map[string]bool)
		finalResolved := resolveConstant(resolved, cache, depth+1, visited2)
		// 재귀 호출 결과가 더 나은 경우 (숫자로 변환되었거나 더 간단한 경우)
		if finalResolved != resolved {
			return finalResolved
		}
		return resolved
	}

	return resolved
}

// precomputeResolvedValues 모든 상수 값을 미리 해석
func precomputeResolvedValues(cache *ConstCache, forceRefresh bool) {
	if forceRefresh {
		vPrintf("Refreshing cache...")
	}

	// 캐시에서 로드 시도
	if loadResolvedCache(cache, forceRefresh) {
		// 캐시에서 일부만 로드된 경우, 나머지만 계산
		all := cache.All()
		needCompute := []*Constant{}
		
		for _, const_ := range all {
			if const_.Resolved == "" {
				needCompute = append(needCompute, const_)
			}
		}

		if len(needCompute) > 0 {
			vPrintf("Resolving remaining %d constants...", len(needCompute))
			for _, const_ := range needCompute {
				visited := make(map[string]bool)
				const_.Resolved = resolveConstant(const_.Value, cache, 0, visited)
			}
			vPrintf(" done\n")
		}
		
		// 캐시 저장
		saveResolvedCache(cache)
		if forceRefresh {
			vPrintf(" done\n")
		}
		return
	}

	// 캐시가 없거나 유효하지 않으면 전체 계산
	all := cache.All()
	total := len(all)
	count := 0

	if !forceRefresh {
		vPrintf("Resolving...")
	}

	for _, const_ := range all {
		visited := make(map[string]bool)
		const_.Resolved = resolveConstant(const_.Value, cache, 0, visited)
		count++

		if count%500 == 0 {
			vPrintf(".")
		}
	}

	vPrintf(" %d constants\n", total)
	
	// 계산 완료 후 캐시 저장
	saveResolvedCache(cache)
}
