// Package knowledgegraph builds and queries a local code knowledge graph.
//
// The current implementation parses Go files with the standard library and
// stores the primary index in SQLite under .tastecode/graph. It also writes a
// JSON compatibility export so older pilot indexes can be rebuilt without a
// separate migration step.
package knowledgegraph
