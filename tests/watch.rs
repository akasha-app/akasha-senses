mod person;

use person::Person;
use serde_json::{Value, json};
use std::fs::{self, OpenOptions, Permissions};
use std::io::{BufRead, BufReader, Write};
use std::os::unix::fs::PermissionsExt;
use std::process::{Child, ChildStdin, ExitStatus, Stdio};
use std::sync::mpsc::{Receiver, channel};
use std::thread;
use std::time::{Duration, Instant, SystemTime, UNIX_EPOCH};

/// Long enough for a slow machine, but shorter than the interval at which a
/// source is read without notices, so that a test fails when none arrive.
const PATIENCE: Duration = Duration::from_secs(20);

/// Longer than any urgent edit is gathered.
const SILENCE: Duration = Duration::from_secs(3);

struct Watch {
    child: Child,
    stdin: Option<ChildStdin>,
    lines: Receiver<String>,
}

impl Watch {
    fn start(p: &Person) -> Self {
        let mut child = p
            .command(&["watch", "--consumer", "reflex"])
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .spawn()
            .unwrap();
        let stdout = BufReader::new(child.stdout.take().unwrap());
        let (sender, lines) = channel();
        thread::spawn(move || {
            for line in stdout.lines() {
                let _ = sender.send(line.unwrap());
            }
        });
        Self {
            stdin: child.stdin.take(),
            child,
            lines,
        }
    }

    /// Starts watching and waits until the first comparison is over, so that a
    /// following edit is noticed and not merely found.
    fn settled(p: &Person) -> Self {
        let watch = Self::start(p);
        let started = Instant::now();
        while !p.run(&["status"])["sources"]
            .as_array()
            .unwrap()
            .iter()
            .all(|source| source["last_run"].is_string())
        {
            assert!(started.elapsed() < PATIENCE);
            thread::sleep(Duration::from_millis(20));
        }
        watch
    }

    fn line(&self) -> String {
        self.lines.recv_timeout(PATIENCE).expect("a line in time")
    }

    fn signal(&self) -> Value {
        serde_json::from_str(&self.line()).unwrap()
    }

    fn is_silent(&self) -> bool {
        self.lines.recv_timeout(SILENCE).is_err()
    }

    fn end(&mut self) -> ExitStatus {
        let started = Instant::now();
        loop {
            if let Some(status) = self.child.try_wait().unwrap() {
                return status;
            }
            assert!(started.elapsed() < PATIENCE);
            thread::sleep(Duration::from_millis(10));
        }
    }
}

impl Drop for Watch {
    fn drop(&mut self) {
        let _ = self.child.kill();
        let _ = self.child.wait();
    }
}

fn signal(source: &str, urgent: bool) -> Value {
    json!({"signal": {"source": source, "urgent": urgent}})
}

/// Urgent, because such edits are gathered only briefly.
fn with_urgent_notes() -> Person {
    let p = Person::new();
    configure(&p, &notes(&p, "studio"), "{}");
    p
}

fn notes(p: &Person, id: &str) -> String {
    let root = p.path("notes");
    format!(
        r#"{{"id":"{id}","kind":"markdown","root":"{}","urgent":true}}"#,
        root.display()
    )
}

fn configure(p: &Person, sources: &str, exclude: &str) {
    p.configure(&format!(
        r#"{{"version":1,"sources":[{sources}],"exclude":{exclude}}}"#
    ));
}

#[test]
fn an_edit_is_stored_and_then_signalled_without_its_text() {
    let p = Person::with_notes_source();
    let watch = Watch::settled(&p);
    fs::write(p.path("notes/px17.md"), "Pickup on Thursday.\n").unwrap();
    assert_eq!(
        watch.line(),
        r#"{"signal":{"source":"studio","urgent":false}}"#
    );
    let page = p.run(&["changes", "--consumer", "reflex", "--no-sync"]);
    assert_eq!(page["changes"][0]["text"], "Pickup on Thursday.\n");
}

#[test]
fn a_source_marked_urgent_says_so() {
    let p = with_urgent_notes();
    let watch = Watch::settled(&p);
    fs::write(p.path("notes/px17.md"), "Pickup on Thursday.\n").unwrap();
    assert_eq!(watch.signal(), signal("studio", true));
}

#[test]
fn what_waits_at_the_start_is_signalled_until_it_is_acknowledged() {
    let p = with_urgent_notes();
    p.run(&["sync"]);
    fs::write(p.path("notes/px17.md"), "Pickup on Thursday.\n").unwrap();
    for _ in 0..2 {
        assert_eq!(Watch::start(&p).signal(), signal("studio", true));
    }
    p.run(&["ack", "--consumer", "nightly", "1"]);
    assert_eq!(Watch::start(&p).signal(), signal("studio", true));
    p.run(&["ack", "--consumer", "reflex", "1"]);
    assert!(Watch::start(&p).is_silent());
}

#[test]
fn edits_in_quick_succession_are_gathered() {
    let p = with_urgent_notes();
    let watch = Watch::settled(&p);
    for n in 0..10 {
        fs::write(p.path("notes/px17.md"), format!("Draft {n}\n")).unwrap();
        thread::sleep(Duration::from_millis(20));
    }
    watch.signal();
    let page = p.run(&["changes", "--consumer", "reflex"]);
    assert_eq!(page["changes"].as_array().unwrap().len(), 1);
    assert_eq!(page["changes"][0]["text"], "Draft 9\n");
    assert!(watch.is_silent());
}

#[test]
fn a_change_another_command_recorded_is_signalled_too() {
    let p = with_urgent_notes();
    let watch = Watch::settled(&p);
    fs::write(p.path("notes/px17.md"), "Pickup on Thursday.\n").unwrap();
    assert_eq!(p.run(&["sync"])["sources"][0]["changes"], 1);
    assert_eq!(watch.signal(), signal("studio", true));
}

#[test]
fn reading_and_acknowledging_work_meanwhile() {
    let p = with_urgent_notes();
    let watch = Watch::settled(&p);
    for n in 1..=3 {
        fs::write(p.path("notes/px17.md"), format!("Draft {n}\n")).unwrap();
        watch.signal();
        let page = p.run(&["changes", "--consumer", "reflex"]);
        assert_eq!(page["changes"][0]["seq"], n);
        p.run(&["ack", "--consumer", "reflex", &n.to_string()]);
    }
}

#[test]
fn a_killed_watch_loses_nothing() {
    let p = with_urgent_notes();
    let mut watch = Watch::settled(&p);
    fs::write(p.path("notes/a.md"), "a\n").unwrap();
    watch.signal();
    let id = p.run(&["changes", "--no-sync"])["changes"][0]["id"].clone();
    watch.child.kill().unwrap();
    watch.end();
    fs::write(p.path("notes/b.md"), "b\n").unwrap();

    assert_eq!(Watch::start(&p).signal(), signal("studio", true));
    let page = p.run(&["changes", "--no-sync"]);
    assert_eq!(page["changes"].as_array().unwrap().len(), 2);
    assert_eq!(page["changes"][0]["id"], id);
    assert_eq!(page["changes"][1]["entity"], "b.md");
}

#[test]
fn watching_ends_when_stdin_closes() {
    let p = with_urgent_notes();
    let mut watch = Watch::settled(&p);
    watch
        .stdin
        .as_mut()
        .unwrap()
        .write_all(b"ignored\n")
        .unwrap();
    assert!(watch.is_silent());
    assert!(watch.child.try_wait().unwrap().is_none());
    watch.stdin = None;
    assert!(watch.end().success());
}

#[test]
fn a_task_is_signalled_when_its_time_comes() {
    let p = Person::new();
    let now = SystemTime::now().duration_since(UNIX_EPOCH).unwrap();
    let at = now.as_secs() + 3;
    let script = format!(
        r#"#!/bin/sh
if [ "$(date +%s)" -ge {at} ]; then
  echo '{{"due":[{{"id":"12.4","task":12,"ref":"12@6","title":"Confirm the pickup","reason":"time","since":""}}],"next":null}}'
else
  echo '{{"due":[],"next":"'$(date -u -r {at} +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d @{at} +%Y-%m-%dT%H:%M:%SZ)'"}}'
fi
"#
    );
    fs::write(p.path("akasha-task"), script).unwrap();
    fs::set_permissions(p.path("akasha-task"), Permissions::from_mode(0o755)).unwrap();
    let command = p.path("akasha-task");
    configure(
        &p,
        &format!(
            r#"{{"id":"tasks","kind":"task","command":"{}"}}"#,
            command.display()
        ),
        "{}",
    );
    let watch = Watch::start(&p);
    assert_eq!(watch.signal(), signal("tasks", false));
    let passed = SystemTime::now().duration_since(UNIX_EPOCH).unwrap();
    assert!((at..at + 5).contains(&passed.as_secs()));
    assert!(watch.is_silent());
}

#[test]
fn a_folder_that_was_replaced_is_still_watched() {
    let p = with_urgent_notes();
    let watch = Watch::settled(&p);
    fs::rename(p.path("notes"), p.path("notes-old")).unwrap();
    fs::create_dir(p.path("notes")).unwrap();
    fs::write(p.path("notes/a.md"), "a\n").unwrap();
    watch.signal();
    // Anything the replacement itself still causes comes before this edit.
    while !watch.is_silent() {}
    fs::write(p.path("notes/b.md"), "b\n").unwrap();
    assert_eq!(watch.signal(), signal("studio", true));
}

#[test]
fn a_folder_that_is_unreadable_in_part_is_not_read_without_a_pause() {
    let p = with_urgent_notes();
    let closed = p.path("notes/closed");
    fs::create_dir(&closed).unwrap();
    fs::set_permissions(&closed, Permissions::from_mode(0o000)).unwrap();
    let watch = Watch::settled(&p);
    assert!(watch.is_silent());
    let before = p.run(&["status"])["sources"].clone();
    assert!(watch.is_silent());
    assert_eq!(p.run(&["status"])["sources"], before);
    fs::write(p.path("notes/a.md"), "a\n").unwrap();
    assert_eq!(watch.signal(), signal("studio", true));
    fs::set_permissions(&closed, Permissions::from_mode(0o700)).unwrap();
}

#[test]
fn sessions_of_an_excluded_folder_give_no_signal() {
    let p = Person::new();
    fs::create_dir(p.path("sessions")).unwrap();
    fs::write(p.path("sessions/s.jsonl"), "").unwrap();
    let sessions = format!(
        r#"{{"id":"claude","kind":"claude","root":"{}","urgent":true}}"#,
        p.path("sessions").display()
    );
    configure(&p, &sessions, r#"{"paths":["/runs"]}"#);
    let watch = Watch::settled(&p);
    let say = |cwd: &str| {
        let mut log = OpenOptions::new()
            .append(true)
            .open(p.path("sessions/s.jsonl"))
            .unwrap();
        let entry =
            json!({"type": "user", "cwd": cwd, "message": {"role": "user", "content": "PX-17"}});
        writeln!(log, "{entry}").unwrap();
    };
    say("/runs/one");
    assert!(watch.is_silent());
    say("/studio");
    assert_eq!(watch.signal(), signal("claude", true));
}

#[test]
fn closing_stdin_also_ends_a_command_being_asked() {
    let p = Person::new();
    let command = p.path("akasha-task");
    // The wrapper's child outlives a signal sent to the wrapper alone.
    let script = format!(
        "#!/bin/sh\ntouch {0}/asked\n(sleep 3; touch {0}/survived) &\nwait\n",
        p.path("").display()
    );
    fs::write(&command, script).unwrap();
    fs::set_permissions(&command, Permissions::from_mode(0o755)).unwrap();
    let tasks = format!(
        r#"{{"id":"tasks","kind":"task","command":"{}"}}"#,
        command.display()
    );
    configure(&p, &tasks, "{}");
    let mut watch = Watch::start(&p);
    let started = Instant::now();
    while !p.path("asked").exists() {
        assert!(started.elapsed() < PATIENCE);
        thread::sleep(Duration::from_millis(10));
    }
    watch.stdin = None;
    assert!(watch.end().success());
    thread::sleep(Duration::from_secs(4));
    assert!(!p.path("survived").exists());
}

#[test]
fn a_changed_configuration_is_taken_up() {
    let p = with_urgent_notes();
    let watch = Watch::settled(&p);
    fs::write(p.path("notes/a.md"), "a\n").unwrap();
    assert_eq!(watch.signal(), signal("studio", true));
    let calm = notes(&p, "studio").replace("true", "false");
    configure(&p, &calm, "{}");
    assert_eq!(watch.signal(), signal("studio", false));
}

#[test]
fn a_configuration_that_stays_invalid_ends_watching_with_the_error() {
    let p = with_urgent_notes();
    let mut watch = Watch::settled(&p);
    p.configure("{");
    assert_eq!(watch.signal()["error"]["code"], "invalid_configuration");
    assert_eq!(watch.end().code(), Some(1));
}

#[test]
fn watching_needs_a_valid_request() {
    let p = with_urgent_notes();
    assert_eq!(p.fail(&["watch", "now"]), "malformed_request");
    assert_eq!(
        p.fail(&["watch", "--consumer", "No One"]),
        "invalid_consumer"
    );
}
