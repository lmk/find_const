package main

import "regexp"

var (
	definePattern    = regexp.MustCompile(`^\s*#define\s+([A-Za-z_][A-Za-z0-9_]*)\s+(.+)$`)
	enumPattern      = regexp.MustCompile(`=\s*(-?[0-9]+|-?0[xX][0-9a-fA-F]+)\s*(,|$)`)
	identPattern     = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
	numberPattern    = regexp.MustCompile(`^-?[0-9]+$`)
	hexPattern       = regexp.MustCompile(`^-?0[xX][0-9a-fA-F]+$`)
	sizeofPattern    = regexp.MustCompile(`sizeof\s*\(\s*([A-Za-z_][A-Za-z0-9_]*)\s*\)`)
	structDefPattern = regexp.MustCompile(`typedef\s+struct\s+[^{]*\{\s*([^}]+)\s*\}\s*([A-Za-z_][A-Za-z0-9_]*)\s*;`)

	// 전역 설정
	globalBasicTypes map[string]int
	globalSearchPaths []string
)
