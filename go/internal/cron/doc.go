// Package cron defines the data model and registry for scheduled recurring tasks.
// Each schedule carries a cron expression, prompt text, and next-run tracking so
// that the runtime can fire timed prompts without user interaction.
//
// # File layout
//
//   registry.go  — Schedule struct, CronRegistry with ticker-driven scheduling and handler dispatch
package cron
