package registrar

import (
	"fmt"
	"sort"
	"sync"
)

var (
	mu       sync.RWMutex
	registry = map[string]Registrar{}
)

// Register adds a plugin to the registry; duplicate names are rejected.
func Register(r Registrar) error {
	mu.Lock()
	defer mu.Unlock()
	name := r.Name()
	if _, dup := registry[name]; dup {
		return fmt.Errorf("registrar %q already registered", name)
	}
	registry[name] = r
	return nil
}

// Get returns the named plugin, or an error listing what exists.
func Get(name string) (Registrar, error) {
	mu.RLock()
	defer mu.RUnlock()
	r, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("unknown registrar %q (registered: %v)", name, namesLocked())
	}
	return r, nil
}

// List returns the sorted plugin names.
func List() []string {
	mu.RLock()
	defer mu.RUnlock()
	return namesLocked()
}

func namesLocked() []string {
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}
