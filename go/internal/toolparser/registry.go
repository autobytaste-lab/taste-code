// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// Package toolparser provides a pluggable framework for extracting tool calls
// from LLM output text, inspired by vLLM's tool_parsers architecture.
//
// Reference: https://github.com/vllm-project/vllm/tree/main/vllm/tool_parsers
package toolparser

import (
	"fmt"
	"sync"
)

// ---------------------------------------------------------------------------
// Registry (analogous to vLLM's ToolParserManager)
// ---------------------------------------------------------------------------

// Registry is a central registry for Parser implementations.
// It supports both eager registration (Register) and lazy registration
// (RegisterLazy), mirroring vLLM's ToolParserManager.
//
// Usage:
//
//	// Eager registration
//	Registry.Register("hermes", &HermesParser{})
//
//	// Lazy registration (parser factory called on first Get)
//	Registry.RegisterLazy("qwen3-xml", func() Parser { return NewQwen3XMLParser() })
type Registry struct {
	mu       sync.RWMutex
	parsers  map[string]Parser
	lazy     map[string]func() Parser
}

// Global registry instance, analogous to vLLM's ToolParserManager class.
var Global = &Registry{
	parsers: make(map[string]Parser),
	lazy:    make(map[string]func() Parser),
}

// Register adds a parser instance to the registry eagerly.
// Analogous to vLLM's ToolParserManager.register_module().
func (r *Registry) Register(name string, parser Parser) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.parsers[name] = parser
}

// RegisterLazy registers a factory function that creates a parser on first access.
// Analogous to vLLM's ToolParserManager.register_lazy_module().
func (r *Registry) RegisterLazy(name string, factory func() Parser) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lazy[name] = factory
}

// Get retrieves a parser by name, instantiating lazy parsers on first access.
// Analogous to vLLM's ToolParserManager.get_tool_parser().
func (r *Registry) Get(name string) (Parser, error) {
	r.mu.RLock()
	p, ok := r.parsers[name]
	r.mu.RUnlock()
	if ok {
		return p, nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Double-check after acquiring write lock
	if p, ok := r.parsers[name]; ok {
		return p, nil
	}

	factory, ok := r.lazy[name]
	if !ok {
		return nil, fmt.Errorf("toolparser: no parser registered for %q", name)
	}

	p = factory()
	r.parsers[name] = p
	delete(r.lazy, name)
	return p, nil
}

// List returns all registered parser names.
// Analogous to vLLM's ToolParserManager.list_registered().
func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.parsers)+len(r.lazy))
	for name := range r.parsers {
		names = append(names, name)
	}
	for name := range r.lazy {
		names = append(names, name)
	}
	return names
}

// MustGet is like Get but panics on error.
func MustGet(name string) Parser {
	p, err := Global.Get(name)
	if err != nil {
		panic(err)
	}
	return p
}
