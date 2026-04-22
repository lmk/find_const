package main

import "sync"

// Constant 상수 정보
type Constant struct {
	Name     string
	Value    string
	File     string
	Line     int
	Resolved string
}

// Config 설정 구조체
type Config struct {
	BasicTypes  map[string]int  `yaml:"basicTypes"`
	SearchPaths []string        `yaml:"searchPaths"`
}

// ResolvedCache resolved 값 캐시 구조체
type ResolvedCache struct {
	Version   int64             `json:"version"`
	Timestamp int64             `json:"timestamp"`
	Resolved  map[string]string `json:"resolved"`
}

// ConstCache 상수 캐시
type ConstCache struct {
	constants map[string]*Constant
	mu        sync.RWMutex
}
