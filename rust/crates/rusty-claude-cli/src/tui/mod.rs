//! Full-screen TUI building blocks (incremental).
//!
//! Phase 1: `status_bar`, `streaming`, `thinking_line`
//! Phase 3: `tool_block`, `diff_viewer`
//! Phase 4: `pager`, `session_picker`, `search`
//! Phase 5: `theme`
//! Phase 6: `turn_summary`
//! Phase 7: `layout` — header/body/footer professional layout
//! Phase 8: `short_assistant_stream` — compact bullet-point streaming display

pub mod diff_viewer;
pub mod gradient_header;
pub mod layout;
pub mod pager;
pub mod search;
pub mod session_picker;
pub mod short_assistant_stream;
pub mod status_bar;
pub mod streaming;
pub mod theme;
pub mod thinking_line;
pub mod tool_block;
pub mod turn_summary;
