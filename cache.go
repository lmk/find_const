package main

// NewConstCache 생성자
func NewConstCache() *ConstCache {
	return &ConstCache{
		constants: make(map[string]*Constant),
	}
}

// Add 상수 추가
func (c *ConstCache) Add(name, value, file string, line int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.constants[name] = &Constant{
		Name:  name,
		Value: value,
		File:  file,
		Line:  line,
	}
}

// Get 상수 조회
func (c *ConstCache) Get(name string) (*Constant, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	const_, ok := c.constants[name]
	return const_, ok
}

// All 모든 상수 반환
func (c *ConstCache) All() map[string]*Constant {
	c.mu.RLock()
	defer c.mu.RUnlock()
	result := make(map[string]*Constant, len(c.constants))
	for k, v := range c.constants {
		result[k] = v
	}
	return result
}
