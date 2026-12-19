use super::fixture::{Fixture, one};
use akasha_senses::feed::{Change, ChangeKind};

const TASKS: &str =
    r#"{"version":1,"sources":[{"id":"tasks","kind":"task","command":"DIR/akasha-task"}]}"#;

const PICKUP: &str = r#"{"id":"12.4","task":12,"ref":"12@6","title":"Confirm the gallery pickup","reason":"hold_expired","since":"2026-12-18T08:30:00Z","attempts":1,"postponed":0}"#;
const PAPER: &str = r#"{"id":"15.1","task":15,"ref":"15@1","title":"Check the paper stock","reason":"time","since":"2026-12-18T08:45:00Z","attempts":0,"postponed":0}"#;

/// A person whose `akasha-task due` answers what the test says.
fn with_due(config: &str, due: &[&str]) -> Fixture {
    let f = Fixture::new(config);
    command(&f, "[ \"$*\" = due ] && cat \"${0%/*}/due.json\"");
    answer(&f, due);
    f
}

fn command(f: &Fixture, script: &str) {
    f.write("akasha-task", format!("#!/bin/sh\n{script}\n"));
    f.chmod("akasha-task", 0o755);
}

fn answer(f: &Fixture, due: &[&str]) {
    let due = due.join(",");
    f.write("due.json", format!(r#"{{"due":[{due}],"next":null}}"#));
}

fn entities(changes: &[Change]) -> Vec<&str> {
    changes.iter().map(|c| c.entity.as_str()).collect()
}

#[test]
fn a_due_task_is_reported_with_what_the_task_said() {
    let f = with_due(TASKS, &[PICKUP]);
    let c = one(f.sync_and_read());
    assert_eq!((c.entity.as_str(), c.change), ("12", ChangeKind::Due));
    let due = c.due.unwrap();
    assert_eq!((due.id.as_str(), due.task), ("12.4", 12));
    assert_eq!(due.reference, "12@6");
    assert_eq!(due.title, "Confirm the gallery pickup");
    assert_eq!(due.reason, "hold_expired");
    assert_eq!(due.since, "2026-12-18T08:30:00Z");
}

#[test]
fn a_task_that_stays_due_is_reported_once() {
    let f = with_due(TASKS, &[PICKUP]);
    one(f.sync_and_read());
    assert_eq!(f.sync_and_read(), []);

    answer(
        &f,
        &[&PICKUP.replace("12@6", "12@7").replace("gallery", "shop")],
    );
    assert_eq!(f.sync_and_read(), []);

    answer(&f, &[PICKUP, PAPER]);
    assert_eq!(entities(&f.sync_and_read()), ["15"]);
}

#[test]
fn a_task_that_comes_up_another_time_is_reported_again() {
    let f = with_due(TASKS, &[PICKUP]);
    one(f.sync_and_read());
    answer(&f, &[]);
    assert_eq!(f.sync_and_read(), []);
    answer(&f, &[&PICKUP.replace("12.4", "12.5")]);
    assert_eq!(one(f.sync_and_read()).due.unwrap().id, "12.5");
}

#[test]
fn a_command_that_moved_does_not_start_the_source_over() {
    let mut f = with_due(TASKS, &[PICKUP]);
    one(f.sync_and_read());
    f.mkdir("moved");
    f.link("akasha-task", "moved/akasha-task");
    f.write(
        "moved/due.json",
        format!(r#"{{"due":[{PICKUP}],"next":null}}"#),
    );
    f.configure(&TASKS.replace("DIR/", "DIR/moved/"));
    assert_eq!(f.sync()[0].error, None);
    assert_eq!(f.changes("default").changes, []);
}

#[test]
fn a_missing_or_failing_command_is_an_error_of_the_source() {
    let f = with_due(TASKS, &[PICKUP]);
    for (script, error) in [
        ("cat \"${0%/*}/due.json\"; exit 1", "command_failed"),
        ("echo nonsense", "command_failed"),
        ("echo '{}'", "command_failed"),
        (
            r#"echo '{"due":[],"next":"999999999999999999-01-01T00:00:00Z"}'"#,
            "command_failed",
        ),
        ("kill -9 $$", "command_failed"),
    ] {
        command(&f, script);
        let result = &f.sync()[0];
        assert_eq!(result.error.as_deref(), Some(error), "{script}");
        assert_eq!(result.changes, 0);
    }
    f.remove("akasha-task");
    assert_eq!(f.sync()[0].error.as_deref(), Some("command_missing"));
    assert_eq!(f.status().sources[0].error, "command_missing");

    command(&f, "cat \"${0%/*}/due.json\"");
    one(f.sync_and_read());
}

#[test]
fn a_task_with_excluded_text_is_not_reported_until_the_exclusion_is_lifted() {
    let excluding = TASKS.replace(
        r#""version":1"#,
        r#""version":1,"exclude":{"text":["gallery"]}"#,
    );
    let mut f = with_due(&excluding, &[PICKUP, PAPER]);
    assert_eq!(entities(&f.sync_and_read()), ["15"]);
    assert_eq!(f.count("changes WHERE body LIKE '%gallery%'"), 0);
    f.configure(TASKS);
    assert_eq!(entities(&f.sync_and_read()), ["12"]);
}

#[test]
fn a_recorded_task_excluded_later_is_hidden() {
    let mut f = with_due(TASKS, &[PICKUP]);
    f.sync();
    f.configure(&TASKS.replace(
        r#""version":1"#,
        r#""version":1,"exclude":{"text":["gallery"]}"#,
    ));
    assert_eq!(f.changes("default").changes, []);
}

#[test]
fn a_long_title_is_cut() {
    let f = with_due(
        &TASKS.replace(r#""version":1"#, r#""version":1,"max_text_bytes":7"#),
        &[PICKUP],
    );
    let c = one(f.sync_and_read());
    assert!(c.truncated);
    assert_eq!(c.due.unwrap().title, "Confirm");
}
