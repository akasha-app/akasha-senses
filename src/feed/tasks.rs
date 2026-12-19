use super::change::{ChangeKind, truncate};
use super::sync::{Content, Run};
use super::{COMMAND_FAILED, COMMAND_MISSING, MAX_SOURCE_BYTES};
use crate::config::Source;
use crate::error::Result;
use crate::store::RawText;
use rusqlite::params;
use serde::{Deserialize, Serialize};
use std::io::{ErrorKind, Read};
use std::process::{Child, Command, Stdio};
use std::sync::mpsc;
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
struct Answer {
    due: Vec<DueTask>,
}

/// Asks Akasha Task what is due. It finds its tasks through the environment,
/// which names the same data root for every component.
pub(super) fn ask(source: &Source) -> Result<Vec<DueTask>, &'static str> {
    let program = source.command.as_deref().unwrap_or("akasha-task");
    let mut child = Command::new(program)
        .arg("due")
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .map_err(|error| match error.kind() {
            ErrorKind::NotFound => COMMAND_MISSING,
            _ => COMMAND_FAILED,
        })?;
    let output = read_within(&mut child, PATIENCE);
    if output.is_none() {
        // Without this a command that hangs would be left behind each time.
        let _ = child.kill();
        let _ = child.wait();
    }
    let answer: Answer = output
        .and_then(|output| serde_json::from_slice(&output).ok())
        .ok_or(COMMAND_FAILED)?;
    Ok(answer.due)
}

/// Returns what the command printed, if it succeeded in time.
fn read_within(child: &mut Child, patience: Duration) -> Option<Vec<u8>> {
    let deadline = Instant::now() + patience;
    let stdout = child.stdout.take()?;
    let (sender, receiver) = mpsc::channel();
    thread::spawn(move || {
        let mut output = Vec::new();
        let read = stdout
            .take(MAX_SOURCE_BYTES as u64)
            .read_to_end(&mut output);
        let _ = sender.send(read.map(|_| output));
    });
    let output = receiver.recv_timeout(patience).ok()?.ok()?;
    loop {
        if let Some(status) = child.try_wait().ok()? {
            return status.success().then_some(output);
        }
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
        let mut child = Command::new("/bin/sh")
            .args(["-c", script])
            .stdout(Stdio::piped())
            .spawn()
            .unwrap();
        (read_within(&mut child, patience), child)
    }

    #[test]
    fn a_command_that_does_not_end_is_given_up() {
        for script in ["exec sleep 60", "exec >&-; exec sleep 60"] {
            let started = Instant::now();
            let (output, mut child) = run(script, Duration::from_millis(50));
            assert_eq!(output, None, "{script}");
            assert!(started.elapsed() < Duration::from_secs(10));
            child.kill().unwrap();
            child.wait().unwrap();
        }
        assert_eq!(run("printf a", PATIENCE).0, Some(b"a".to_vec()));
    }
}
