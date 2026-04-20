use std::env;
use std::io;
use std::process::{Command, Stdio};
use std::sync::OnceLock;
use std::time::Duration;

use serde::{Deserialize, Serialize};
use tokio::io::AsyncReadExt;
use tokio::process::Command as TokioCommand;
use tokio::runtime::Builder;

static RUNTIME: OnceLock<tokio::runtime::Runtime> = OnceLock::new();

fn shared_runtime() -> &'static tokio::runtime::Runtime {
    RUNTIME.get_or_init(|| {
        Builder::new_multi_thread()
            .worker_threads(2)
            .enable_all()
            .build()
            .expect("failed to create async runtime")
    })
}

/// Background process reaper: tracks spawned children and reaps them in a shared thread.
/// This prevents zombie processes and avoids spawning a new thread per background task.
mod bg_reaper {
    use std::path::PathBuf;
    use std::process::Child;
    use std::sync::{Arc, Mutex, OnceLock};
    use std::thread;

    struct Inner {
        children: Vec<Child>,
        /// Orphaned output files to clean up when their parent process finishes.
        orphaned_files: Vec<PathBuf>,
    }

    pub(crate) struct Reaper {
        inner: Arc<Mutex<Inner>>,
    }

    impl Reaper {
        pub(crate) fn new() -> Self {
            let reaper = Self {
                inner: Arc::new(Mutex::new(Inner {
                    children: Vec::new(),
                    orphaned_files: Vec::new(),
                })),
            };
            // Spawn a single background thread that periodically reaps finished children and cleans up orphaned files.
            thread::spawn({
                let inner = reaper.inner.clone();
                move || loop {
                    thread::sleep(std::time::Duration::from_secs(5));
                    let mut guard = inner.lock().unwrap_or_else(|e| e.into_inner());

                    // Reap finished children.
                    let mut alive = Vec::new();
                    for mut child in guard.children.drain(..) {
                        match child.try_wait() {
                            Ok(Some(_)) => {}              // reaped successfully, drop it
                            Ok(None) => alive.push(child), // still running, keep tracking
                            Err(_) => {}                   // error, drop it
                        }
                    }
                    guard.children = alive;

                    // Clean up orphaned output files that are older than 1 hour.
                    guard.orphaned_files.retain(|path| {
                        if let Ok(metadata) = std::fs::metadata(path) {
                            if let Ok(modified) = metadata.modified() {
                                if modified
                                    .elapsed()
                                    .map_or(false, |d| d > std::time::Duration::from_secs(3600))
                                {
                                    let _ = std::fs::remove_file(path);
                                    return false; // file removed
                                }
                            }
                        }
                        true // keep tracking
                    });
                }
            });
            reaper
        }

        pub(crate) fn track(&self, mut child: Child) {
            let mut guard = self.inner.lock().unwrap_or_else(|e| e.into_inner());
            // Reap any already-finished children immediately.
            match child.try_wait() {
                Ok(Some(_)) => {} // exited before tracking, drop it
                Ok(None) => {
                    // still running, track for later reaping
                    guard.children.push(child);
                }
                Err(_) => {} // error, can't track
            }
        }

        /// Register an orphaned output file for eventual cleanup.
        pub(crate) fn register_orphan(&self, path: PathBuf) {
            let mut guard = self.inner.lock().unwrap_or_else(|e| e.into_inner());
            guard.orphaned_files.push(path);
        }
    }

    impl Drop for Inner {
        fn drop(&mut self) {
            // Ensure all tracked children are reaped on shutdown.
            for mut child in self.children.drain(..) {
                let _ = child.try_wait();
            }
            // Clean up orphaned files on shutdown.
            for path in self.orphaned_files.drain(..) {
                let _ = std::fs::remove_file(path);
            }
        }
    }

    impl Default for Reaper {
        fn default() -> Self {
            Self::new()
        }
    }

    static REAPER: OnceLock<Reaper> = OnceLock::new();

    pub(crate) fn instance() -> &'static Reaper {
        REAPER.get_or_init(Reaper::new)
    }
}

use crate::sandbox::{
    build_linux_sandbox_command, project_sandbox_dir, resolve_sandbox_status_for_request,
    FilesystemIsolationMode, SandboxConfig, SandboxStatus,
};
use crate::ConfigLoader;

/// Input schema for the built-in bash execution tool.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq, Eq)]
pub struct BashCommandInput {
    pub command: String,
    /// Hard wall-clock timeout in milliseconds. Acts as a ceiling regardless of output activity.
    pub timeout: Option<u64>,
    /// Kill the process after this many milliseconds of silence (no stdout/stderr output).
    /// Defaults to 30,000 ms (30 seconds) when the streaming path is active.
    /// When both `timeout` and `idle_timeout_ms` are None the command runs to natural completion.
    #[serde(rename = "idleTimeoutMs")]
    pub idle_timeout_ms: Option<u64>,
    pub description: Option<String>,
    #[serde(rename = "run_in_background")]
    pub run_in_background: Option<bool>,
    #[serde(rename = "dangerouslyDisableSandbox")]
    pub dangerously_disable_sandbox: Option<bool>,
    #[serde(rename = "namespaceRestrictions")]
    pub namespace_restrictions: Option<bool>,
    #[serde(rename = "isolateNetwork")]
    pub isolate_network: Option<bool>,
    #[serde(rename = "filesystemMode")]
    pub filesystem_mode: Option<FilesystemIsolationMode>,
    #[serde(rename = "allowedMounts")]
    pub allowed_mounts: Option<Vec<String>>,
}

/// Output returned from a bash tool invocation.
#[derive(Debug, Clone, Serialize, Deserialize, PartialEq)]
pub struct BashCommandOutput {
    pub stdout: String,
    pub stderr: String,
    #[serde(rename = "rawOutputPath")]
    pub raw_output_path: Option<String>,
    pub interrupted: bool,
    #[serde(rename = "isImage")]
    pub is_image: Option<bool>,
    #[serde(rename = "backgroundTaskId")]
    pub background_task_id: Option<String>,
    #[serde(rename = "backgroundedByUser")]
    pub backgrounded_by_user: Option<bool>,
    #[serde(rename = "assistantAutoBackgrounded")]
    pub assistant_auto_backgrounded: Option<bool>,
    #[serde(rename = "dangerouslyDisableSandbox")]
    pub dangerously_disable_sandbox: Option<bool>,
    #[serde(rename = "returnCodeInterpretation")]
    pub return_code_interpretation: Option<String>,
    #[serde(rename = "noOutputExpected")]
    pub no_output_expected: Option<bool>,
    #[serde(rename = "structuredContent")]
    pub structured_content: Option<Vec<serde_json::Value>>,
    #[serde(rename = "persistedOutputPath")]
    pub persisted_output_path: Option<String>,
    #[serde(rename = "persistedOutputSize")]
    pub persisted_output_size: Option<u64>,
    #[serde(rename = "sandboxStatus")]
    pub sandbox_status: Option<SandboxStatus>,
}

/// Executes a shell command with the requested sandbox settings.
pub fn execute_bash(input: BashCommandInput) -> io::Result<BashCommandOutput> {
    let cwd = env::current_dir()?;
    let sandbox_status = sandbox_status_for_input(&input, &cwd);

    if input.run_in_background.unwrap_or(false) {
        let mut child = prepare_command(&input.command, &cwd, &sandbox_status, false);

        // Redirect output to temp files so the caller can inspect them later.
        let out_path = std::env::temp_dir().join(format!("bg_task_{}.stdout", std::process::id()));
        let err_path = std::env::temp_dir().join(format!("bg_task_{}.stderr", std::process::id()));
        let out_file = std::fs::File::create(&out_path)
            .unwrap_or_else(|_| std::fs::File::open("/dev/null").unwrap());
        let err_file = std::fs::File::create(&err_path)
            .unwrap_or_else(|_| std::fs::File::open("/dev/null").unwrap());

        let mut child = child
            .stdin(Stdio::null())
            .stdout(out_file)
            .stderr(err_file)
            .spawn()?;

        let pid = child.id();
        let out_path_str = out_path.to_string_lossy().into_owned();

        // Track the child in a shared reaper and register output files for cleanup.
        bg_reaper::instance().track(child);
        bg_reaper::instance().register_orphan(out_path.clone());
        bg_reaper::instance().register_orphan(err_path.clone());

        return Ok(BashCommandOutput {
            stdout: String::new(),
            stderr: String::new(),
            raw_output_path: Some(out_path_str),
            interrupted: false,
            is_image: None,
            background_task_id: Some(pid.to_string()),
            backgrounded_by_user: Some(false),
            assistant_auto_backgrounded: Some(false),
            dangerously_disable_sandbox: input.dangerously_disable_sandbox,
            return_code_interpretation: None,
            no_output_expected: Some(true),
            structured_content: None,
            persisted_output_path: None,
            persisted_output_size: None,
            sandbox_status: Some(sandbox_status),
        });
    }

    shared_runtime().block_on(execute_bash_async(input, sandbox_status, cwd))
}

#[allow(clippy::too_many_lines)]
async fn execute_bash_async(
    input: BashCommandInput,
    sandbox_status: SandboxStatus,
    cwd: std::path::PathBuf,
) -> io::Result<BashCommandOutput> {
    // When no timeouts are set, run to natural completion (simple path, no streaming overhead).
    if input.timeout.is_none() && input.idle_timeout_ms.is_none() {
        let mut command = prepare_tokio_command(&input.command, &cwd, &sandbox_status, true);
        let output = command.output().await?;
        let stdout = truncate_output(&String::from_utf8_lossy(&output.stdout));
        let stderr = truncate_output(&String::from_utf8_lossy(&output.stderr));
        let no_output_expected = Some(stdout.trim().is_empty() && stderr.trim().is_empty());
        let return_code_interpretation = output.status.code().and_then(|code| {
            if code == 0 {
                None
            } else {
                Some(format!("exit_code:{code}"))
            }
        });
        return Ok(BashCommandOutput {
            stdout,
            stderr,
            raw_output_path: None,
            interrupted: false,
            is_image: None,
            background_task_id: None,
            backgrounded_by_user: None,
            assistant_auto_backgrounded: None,
            dangerously_disable_sandbox: input.dangerously_disable_sandbox,
            return_code_interpretation,
            no_output_expected,
            structured_content: None,
            persisted_output_path: None,
            persisted_output_size: None,
            sandbox_status: Some(sandbox_status),
        });
    }

    // Streaming path: read stdout/stderr in chunks and apply idle/hard-ceiling detection.
    // Chunk-based reading (not line-based) preserves exact output bytes including
    // whether the last line has a trailing newline or not.
    let mut command = prepare_tokio_command(&input.command, &cwd, &sandbox_status, true);
    command.stdout(std::process::Stdio::piped());
    command.stderr(std::process::Stdio::piped());

    let mut child = command.spawn()?;
    let mut stdout_pipe = child.stdout.take().expect("stdout piped");
    let mut stderr_pipe = child.stderr.take().expect("stderr piped");

    let hard_timeout_ms = input.timeout;
    let idle_timeout_ms = input.idle_timeout_ms.unwrap_or(30_000);

    let start = tokio::time::Instant::now();
    let mut last_activity = tokio::time::Instant::now();

    let mut stdout_raw = Vec::new();
    let mut stderr_raw = Vec::new();
    let mut return_code_interp: Option<String> = None;
    let mut interrupted = false;
    let mut stdout_done = false;
    let mut stderr_done = false;
    let mut out_chunk = vec![0u8; 4096];
    let mut err_chunk = vec![0u8; 4096];

    loop {
        if stdout_done && stderr_done {
            break;
        }

        let now = tokio::time::Instant::now();
        let idle_elapsed = now.duration_since(last_activity);
        let idle_remaining = Duration::from_millis(idle_timeout_ms).saturating_sub(idle_elapsed);

        let hard_remaining = hard_timeout_ms
            .map(|ms| Duration::from_millis(ms).saturating_sub(now.duration_since(start)));

        // Choose the soonest deadline.
        let sleep_dur = match hard_remaining {
            Some(h) if h < idle_remaining => h,
            _ => idle_remaining,
        };

        // If a deadline already expired, handle it immediately without sleeping.
        if sleep_dur.is_zero() {
            interrupted = true;
            let idle_secs = now.duration_since(last_activity).as_secs();
            if let Some(ms) = hard_timeout_ms {
                if now.duration_since(start) >= Duration::from_millis(ms) {
                    return_code_interp = Some("timeout".to_string());
                    stderr_raw.extend_from_slice(
                        format!("\nCommand exceeded timeout of {ms} ms").as_bytes(),
                    );
                    child.kill().await?;
                    let _ = child.wait().await;
                    break;
                }
            }
            return_code_interp = Some("idle_timeout".to_string());
            stderr_raw.extend_from_slice(
                format!("\nCommand idle for {idle_secs}s with no output — killed").as_bytes(),
            );
            child.kill().await?;
            let _ = child.wait().await;
            break;
        }

        tokio::select! {
            result = stdout_pipe.read(&mut out_chunk), if !stdout_done => {
                let n = result?;
                if n == 0 {
                    stdout_done = true;
                } else {
                    last_activity = tokio::time::Instant::now();
                    stdout_raw.extend_from_slice(&out_chunk[..n]);
                }
            }
            result = stderr_pipe.read(&mut err_chunk), if !stderr_done => {
                let n = result?;
                if n == 0 {
                    stderr_done = true;
                } else {
                    last_activity = tokio::time::Instant::now();
                    stderr_raw.extend_from_slice(&err_chunk[..n]);
                }
            }
            () = tokio::time::sleep(sleep_dur) => {
                let now = tokio::time::Instant::now();
                let idle_secs = now.duration_since(last_activity).as_secs();
                interrupted = true;

                if let Some(ms) = hard_timeout_ms {
                    if now.duration_since(start) >= Duration::from_millis(ms) {
                        return_code_interp = Some("timeout".to_string());
                        stderr_raw.extend_from_slice(
                            format!("\nCommand exceeded timeout of {ms} ms").as_bytes(),
                        );
                        child.kill().await?;
                        let _ = child.wait().await;
                        break;
                    }
                }

                // Idle timeout fired.
                return_code_interp = Some("idle_timeout".to_string());
                stderr_raw.extend_from_slice(
                    format!("\nCommand idle for {idle_secs}s with no output — killed").as_bytes(),
                );
                child.kill().await?;
                let _ = child.wait().await;
                break;
            }
        }
    }

    let stdout_acc = String::from_utf8_lossy(&stdout_raw).into_owned();
    let stderr_acc = String::from_utf8_lossy(&stderr_raw).into_owned();

    if !interrupted {
        let _ = child.wait().await;
    }

    let stdout = truncate_output(&stdout_acc);
    let stderr = truncate_output(&stderr_acc);
    let no_output_expected = Some(stdout.trim().is_empty() && stderr.trim().is_empty());

    Ok(BashCommandOutput {
        stdout,
        stderr,
        raw_output_path: None,
        interrupted,
        is_image: None,
        background_task_id: None,
        backgrounded_by_user: None,
        assistant_auto_backgrounded: None,
        dangerously_disable_sandbox: input.dangerously_disable_sandbox,
        return_code_interpretation: return_code_interp,
        no_output_expected,
        structured_content: None,
        persisted_output_path: None,
        persisted_output_size: None,
        sandbox_status: Some(sandbox_status),
    })
}

fn sandbox_status_for_input(input: &BashCommandInput, cwd: &std::path::Path) -> SandboxStatus {
    let config = ConfigLoader::default_for(cwd).load().map_or_else(
        |_| SandboxConfig::default(),
        |runtime_config| runtime_config.sandbox().clone(),
    );
    let request = config.resolve_request(
        input.dangerously_disable_sandbox.map(|disabled| !disabled),
        input.namespace_restrictions,
        input.isolate_network,
        input.filesystem_mode,
        input.allowed_mounts.clone(),
    );
    resolve_sandbox_status_for_request(&request, cwd)
}

fn prepare_command(
    command: &str,
    cwd: &std::path::Path,
    sandbox_status: &SandboxStatus,
    create_dirs: bool,
) -> Command {
    if create_dirs {
        prepare_sandbox_dirs(cwd);
    }

    if let Some(launcher) = build_linux_sandbox_command(command, cwd, sandbox_status) {
        let mut prepared = Command::new(launcher.program);
        prepared.args(launcher.args);
        prepared.current_dir(cwd);
        prepared.envs(launcher.env);
        return prepared;
    }

    let mut prepared = Command::new("sh");
    // Use -c (not -lc) to avoid sourcing login profile files, which can block
    // or be slow when nvm/asdf/pyenv are initialised in ~/.zprofile etc.
    // Inherit PATH from the parent process so tool binaries remain reachable.
    prepared.arg("-c").arg(command).current_dir(cwd);
    if let Ok(path) = std::env::var("PATH") {
        prepared.env("PATH", path);
    }
    if sandbox_status.filesystem_active {
        let sandbox = project_sandbox_dir(cwd);
        prepared.env("HOME", sandbox.join("sandbox-home"));
        prepared.env("TMPDIR", sandbox.join("sandbox-tmp"));
    }
    prepared
}

fn prepare_tokio_command(
    command: &str,
    cwd: &std::path::Path,
    sandbox_status: &SandboxStatus,
    create_dirs: bool,
) -> TokioCommand {
    if create_dirs {
        prepare_sandbox_dirs(cwd);
    }

    if let Some(launcher) = build_linux_sandbox_command(command, cwd, sandbox_status) {
        let mut prepared = TokioCommand::new(launcher.program);
        prepared.args(launcher.args);
        prepared.current_dir(cwd);
        prepared.envs(launcher.env);
        return prepared;
    }

    let mut prepared = TokioCommand::new("sh");
    prepared.arg("-c").arg(command).current_dir(cwd);
    if let Ok(path) = std::env::var("PATH") {
        prepared.env("PATH", path);
    }
    if sandbox_status.filesystem_active {
        let sandbox = project_sandbox_dir(cwd);
        prepared.env("HOME", sandbox.join("sandbox-home"));
        prepared.env("TMPDIR", sandbox.join("sandbox-tmp"));
    }
    prepared
}

fn prepare_sandbox_dirs(cwd: &std::path::Path) {
    let sandbox = project_sandbox_dir(cwd);
    let _ = std::fs::create_dir_all(sandbox.join("sandbox-home"));
    let _ = std::fs::create_dir_all(sandbox.join("sandbox-tmp"));
}

#[cfg(test)]
mod tests {
    use super::{execute_bash, BashCommandInput};
    use crate::sandbox::FilesystemIsolationMode;

    fn simple_input(command: &str) -> BashCommandInput {
        BashCommandInput {
            command: command.to_string(),
            timeout: None,
            idle_timeout_ms: None,
            description: None,
            run_in_background: Some(false),
            dangerously_disable_sandbox: Some(true),
            namespace_restrictions: None,
            isolate_network: None,
            filesystem_mode: None,
            allowed_mounts: None,
        }
    }

    #[test]
    fn executes_simple_command() {
        let output = execute_bash(BashCommandInput {
            command: String::from("printf 'hello'"),
            timeout: Some(1_000),
            idle_timeout_ms: None,
            description: None,
            run_in_background: Some(false),
            dangerously_disable_sandbox: Some(false),
            namespace_restrictions: Some(false),
            isolate_network: Some(false),
            filesystem_mode: Some(FilesystemIsolationMode::WorkspaceOnly),
            allowed_mounts: None,
        })
        .expect("bash command should execute");

        assert_eq!(output.stdout, "hello");
        assert!(!output.interrupted);
        assert!(output.sandbox_status.is_some());
    }

    #[test]
    fn disables_sandbox_when_requested() {
        let output = execute_bash(BashCommandInput {
            command: String::from("printf 'hello'"),
            timeout: Some(1_000),
            idle_timeout_ms: None,
            description: None,
            run_in_background: Some(false),
            dangerously_disable_sandbox: Some(true),
            namespace_restrictions: None,
            isolate_network: None,
            filesystem_mode: None,
            allowed_mounts: None,
        })
        .expect("bash command should execute");

        assert!(!output.sandbox_status.expect("sandbox status").enabled);
    }

    #[test]
    fn fast_command_exits_before_idle_window() {
        // (a) fast command completes naturally well before the idle timeout fires
        let output = execute_bash(BashCommandInput {
            command: String::from("echo hello"),
            idle_timeout_ms: Some(5_000),
            ..simple_input("")
        })
        .expect("command should succeed");

        assert!(!output.interrupted);
        assert!(output.stdout.trim() == "hello");
        assert_eq!(output.return_code_interpretation, None);
    }

    #[test]
    fn hard_ceiling_kills_silent_process() {
        // (d) hard ceiling fires even when idle timeout is not set
        let output = execute_bash(BashCommandInput {
            command: String::from("sleep 60"),
            timeout: Some(200),
            idle_timeout_ms: None,
            ..simple_input("")
        })
        .expect("command should return");

        assert!(output.interrupted);
        assert_eq!(
            output.return_code_interpretation.as_deref(),
            Some("timeout")
        );
        assert!(output.stderr.contains("timeout"));
    }

    #[test]
    fn idle_timeout_kills_silent_process() {
        // (c) silent hung command killed after idle_timeout
        let output = execute_bash(BashCommandInput {
            command: String::from("sleep 60"),
            timeout: None,
            idle_timeout_ms: Some(200),
            ..simple_input("")
        })
        .expect("command should return");

        assert!(output.interrupted);
        assert_eq!(
            output.return_code_interpretation.as_deref(),
            Some("idle_timeout")
        );
        assert!(output.stderr.contains("idle") || output.stderr.contains("killed"));
    }

    #[test]
    fn active_command_not_killed_by_idle_timeout() {
        // (b) command that keeps producing output is not killed by idle timeout
        // Print 5 lines with 50ms gaps — idle timeout is 300ms so it should survive
        let output = execute_bash(BashCommandInput {
            command: String::from("for i in 1 2 3 4 5; do echo line$i; sleep 0.05; done"),
            timeout: None,
            idle_timeout_ms: Some(300),
            ..simple_input("")
        })
        .expect("command should succeed");

        assert!(
            !output.interrupted,
            "active command should not be interrupted"
        );
        assert!(
            output.stdout.contains("line5"),
            "all lines should be captured"
        );
    }
}

/// Maximum output bytes before truncation (16 KiB, matching upstream).
const MAX_OUTPUT_BYTES: usize = 16_384;

/// Truncate output to `MAX_OUTPUT_BYTES`, appending a marker when trimmed.
fn truncate_output(s: &str) -> String {
    if s.len() <= MAX_OUTPUT_BYTES {
        return s.to_string();
    }
    // Find the last valid UTF-8 boundary at or before MAX_OUTPUT_BYTES
    let mut end = MAX_OUTPUT_BYTES;
    while end > 0 && !s.is_char_boundary(end) {
        end -= 1;
    }
    let mut truncated = s[..end].to_string();
    truncated.push_str("\n\n[output truncated — exceeded 16384 bytes]");
    truncated
}

#[cfg(test)]
mod truncation_tests {
    use super::*;

    #[test]
    fn short_output_unchanged() {
        let s = "hello world";
        assert_eq!(truncate_output(s), s);
    }

    #[test]
    fn long_output_truncated() {
        let s = "x".repeat(20_000);
        let result = truncate_output(&s);
        assert!(result.len() < 20_000);
        assert!(result.ends_with("[output truncated — exceeded 16384 bytes]"));
    }

    #[test]
    fn exact_boundary_unchanged() {
        let s = "a".repeat(MAX_OUTPUT_BYTES);
        assert_eq!(truncate_output(&s), s);
    }

    #[test]
    fn one_over_boundary_truncated() {
        let s = "a".repeat(MAX_OUTPUT_BYTES + 1);
        let result = truncate_output(&s);
        assert!(result.contains("[output truncated"));
    }
}
