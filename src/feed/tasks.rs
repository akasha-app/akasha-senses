use super::change::{ChangeKind, truncate};
use super::sync::{Content, Run};
use super::{COMMAND_FAILED, COMMAND_MISSING, MAX_SOURCE_BYTES};
use crate::config::Source;
use crate::error::Result;
use crate::store::RawText;
use crate::time;
use rusqlite::params;
use rustix::process::{Pid, Signal, kill_process_group};
use serde::{Deserialize, Serialize};
use std::io::{self, ErrorKind, Read};
use std::mem;
use std::os::unix::process::CommandExt;
use std::process::{Child, Command, Stdio};
use std::sync::{Mutex, MutexGuard, PoisonError, mpsc};
use std::thread;
use std::time::{Duration, Instant};

/// Longer than Akasha Task itself waits for another of its writers.
const PATIENCE: Duration = Duration::from_secs(30);

/// A due task as Akasha Task described it when Senses asked.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct DueTask {
    /// Identifies this occasion; the same task has another one the next time.
    pub id: String,
    pub task: i64,
    #[serde(rename = "ref")]
    pub reference: String,
    pub title: String,
    pub reason: String,
    pub since: String,
}

#[derive(Deserialize)]
struct Told {
    due: Vec<DueTask>,
    next: Option<String>,
}

#[derive(Default)]
pub(crate) struct Answer {
    pub due: Vec<DueTask>,
    /// When the next task comes up, in milliseconds since the Unix epoch.
    pub next: Option<i64>,
}

/// Asks Akasha Task what is due. It finds its tasks through the environment,
/// which names the same data root for every component.
pub(super) fn ask(source: &Source) -> Result<Answer, &'static str> {
    let program = source.command.as_deref().unwrap_or("akasha-task");
    let mut command = Command::new(program);
    command
        .arg("due")
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .process_group(0);
    let mut child = start(&mut command).map_err(|error| match error.kind() {
        ErrorKind::NotFound => COMMAND_MISSING,
        _ => COMMAND_FAILED,
    })?;
    let output = read_within(&mut child, PATIENCE);
    let told: Told = output
        .and_then(|output| serde_json::from_slice(&output).ok())
        .ok_or(COMMAND_FAILED)?;
    let next = told
        .next
        .map(|next| time::parse_utc(&next).ok_or(COMMAND_FAILED))
        .transpose()?;
    Ok(Answer {
        due: told.due,
        next,
    })
}

/// The process groups of the commands being asked. A command can be a wrapper
/// whose own children have to end with it.
static ASKING: Mutex<Vec<Pid>> = Mutex::new(Vec::new());

fn asking() -> MutexGuard<'static, Vec<Pid>> {
    ASKING.lock().unwrap_or_else(PoisonError::into_inner)
}

fn start(command: &mut Command) -> io::Result<Child> {
    let mut asking = asking();
    let child = command.spawn()?;
    asking.push(Pid::from_child(&child));
    Ok(child)
}

/// Ends every command being asked, for a program that is about to exit. No
/// other is started afterwards.
pub(crate) fn stop_asking() {
    let asking = asking();
    for &group in asking.iter() {
        let _ = kill_process_group(group, Signal::KILL);
    }
    mem::forget(asking);
}

/// Returns what the command printed, if it succeeded in time, and ends one
/// that did not.
fn read_within(child: &mut Child, patience: Duration) -> Option<Vec<u8>> {
    let output = read_until(child, Instant::now() + patience);
    let mut asking = asking();
    let group = Pid::from_child(child);
    if let Some(at) = asking.iter().position(|&other| other == group) {
        // Not waited for yet, so the identity still belongs to it.
        asking.swap_remove(at);
        let _ = kill_process_group(group, Signal::KILL);
        let _ = child.wait();
    }
    output
}

fn read_until(child: &mut Child, deadline: Instant) -> Option<Vec<u8>> {
    let stdout = child.stdout.take()?;
    let (sender, receiver) = mpsc::channel();
    thread::spawn(move || {
        let mut output = Vec::new();
        let read = stdout
            .take(MAX_SOURCE_BYTES as u64)
            .read_to_end(&mut output);
        let _ = sender.send(read.map(|_| output));
    });
    let output = receiver
        .recv_timeout(deadline.saturating_duration_since(Instant::now()))
        .ok()?
        .ok()?;
    loop {
        let mut asking = asking();
        if let Some(status) = child.try_wait().ok()? {
            let group = Pid::from_child(child);
            asking.retain(|&other| other != group);
            return status.success().then_some(output);
        }
        drop(asking);
        if Instant::now() >= deadline {
            return None;
        }
        thread::sleep(Duration::from_millis(1));
    }
}

impl Run<'_> {
    /// Reports each occasion once. What is due already when the source is
    /// added is reported too: it is open work, not history. Occasions are
    /// remembered after they passed, because a task can be due again under the
    /// same one when the clock is set back.
    pub fn tasks(&mut self, due: Vec<DueTask>) -> Result<()> {
        let engine = self.engine;
        for mut task in due {
            // Not remembered either, so the task is reported if the exclusion
            // is lifted while it is still due.
            if engine.config.exclude.covers_text(&task.title) {
                continue;
            }
            let new = engine.store.execute(
                "INSERT OR IGNORE INTO snapshots(source,entity,hash) VALUES(?,?,'')",
                params![self.source.id, task.id],
            )?;
            if new == 0 {
                continue;
            }
            let (shown, truncated) = truncate(task.title.as_bytes(), engine.config.max_text_bytes);
            let length = shown.len();
            task.title.truncate(length);
            let entity = RawText(task.task.to_string().into_bytes());
            let content = Content {
                due: Some(task),
                truncated,
                ..Content::default()
            };
            self.record(ChangeKind::Due, &entity, content)?;
        }
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn run(script: &str, patience: Duration) -> (Option<Vec<u8>>, Child) {
        let mut command = Command::new("/bin/sh");
        command
            .args(["-c", script])
            .stdout(Stdio::piped())
            .stderr(Stdio::piped())
            .process_group(0);
        let mut child = start(&mut command).unwrap();
        (read_within(&mut child, patience), child)
    }

    #[test]
    fn a_command_that_does_not_end_is_given_up() {
        for script in ["sleep 60; true", "exec >&-; exec sleep 60"] {
            let started = Instant::now();
            let (output, mut child) = run(script, Duration::from_millis(50));
            assert_eq!(output, None, "{script}");
            assert!(!child.wait().unwrap().success());
            // Closed once every process of the group has ended. Asking for the
            // group itself would still find those nobody has waited for.
            let mut stderr = child.stderr.take().unwrap();
            stderr.read_to_end(&mut Vec::new()).unwrap();
            assert!(started.elapsed() < Duration::from_secs(10), "{script}");
        }
        assert_eq!(run("printf a", PATIENCE).0, Some(b"a".to_vec()));
    }
}
