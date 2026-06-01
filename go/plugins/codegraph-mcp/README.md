# Codegraph MCP

Standalone Go stdio MCP server for local multi-repo code and documentation knowledge graphs.

MVP scope:

- local repository paths only
- registry SQLite database
- one SQLite graph shard per repo
- Go, TypeScript/JavaScript, Python, and Markdown/docs structural indexing
- cross-repo lexical search by fan-out across shards

Build:

```sh
go build -o plugins/codegraph-mcp/bin/codegraph-mcp ./plugins/codegraph-mcp
```

Environment:

- `CODEGRAPH_DATA_DIR`: registry and shard location
- `CODEGRAPH_ALLOWED_ROOTS`: optional path-list allowlist
- `CODEGRAPH_MAX_FILE_BYTES`: default `1000000`
- `CODEGRAPH_INDEX_CONCURRENCY`: default `2`
- `CODEGRAPH_QUERY_TIMEOUT`: default `10s`
- `CODEGRAPH_LOG_LEVEL`: default `info`
