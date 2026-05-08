// Package registry provides in-memory and disk-backed registries for scheduled tasks
// (cron), background tasks, and team coordination. Each registry tracks lifecycle state
// transitions and persists entries to JSON files.
//
// # File layout
//
//   cron.go            — CronEntry, CronManager: schedule parsing, next-run tracking, ticker-driven execution
//   task_registry.go   — TaskStatus enum, TaskRegistry: create/update/delete/evict background tasks
//   team.go            — TeamStatus / MemberStatus enums, TeamManager: lifecycle of coordinated sub-agent teams
package registry
