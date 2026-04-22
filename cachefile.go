package main

import (
	"encoding/json"
	"io/ioutil"
	"os"
	"path/filepath"
	"time"
)

const resolvedCacheVersion int64 = 2

// getCacheFilePath 캐시 파일 경로 반환
func getCacheFilePath() string {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		homeDir = "/tmp"
	}
	return filepath.Join(homeDir, ".find_const_cache.json")
}

// loadResolvedCache resolved 값 캐시 로드
func loadResolvedCache(cache *ConstCache, forceRefresh bool) bool {
	if forceRefresh {
		return false
	}

	cachePath := getCacheFilePath()
	
	// 캐시 파일이 없으면 false 반환
	if _, err := os.Stat(cachePath); os.IsNotExist(err) {
		return false
	}

	data, err := ioutil.ReadFile(cachePath)
	if err != nil {
		return false
	}

	var resolvedCache ResolvedCache
	if err := json.Unmarshal(data, &resolvedCache); err != nil {
		return false
	}

	// 캐시 포맷 버전이 다르면 무효 처리
	if resolvedCache.Version != resolvedCacheVersion {
		return false
	}

	// 캐시가 너무 오래되었는지 확인 (7일 이상)
	if time.Now().Unix()-resolvedCache.Timestamp > 7*24*3600 {
		return false
	}

	// 캐시에서 resolved 값 로드
	all := cache.All()
	loaded := 0
	for name, const_ := range all {
		if resolved, ok := resolvedCache.Resolved[name]; ok {
			const_.Resolved = resolved
			loaded++
		}
	}

	if loaded > 0 {
		vPrintf("Cache loaded: %d/%d constants\n", loaded, len(all))
		return true
	}

	return false
}

// saveResolvedCache resolved 값 캐시 저장
func saveResolvedCache(cache *ConstCache) {
	cachePath := getCacheFilePath()
	
	all := cache.All()
	resolved := make(map[string]string)
	
	for name, const_ := range all {
		if const_.Resolved != "" && const_.Resolved != const_.Value {
			resolved[name] = const_.Resolved
		}
	}

	resolvedCache := ResolvedCache{
		Version:   resolvedCacheVersion,
		Timestamp: time.Now().Unix(),
		Resolved:  resolved,
	}

	data, err := json.MarshalIndent(resolvedCache, "", "  ")
	if err != nil {
		return // 저장 실패해도 계속 진행
	}

	// 캐시 디렉토리 생성
	cacheDir := filepath.Dir(cachePath)
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return
	}

	if err := ioutil.WriteFile(cachePath, data, 0644); err != nil {
		return // 저장 실패해도 계속 진행
	}
}
