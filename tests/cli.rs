use serde_json::{Value, json};
use std::fs::{self, Permissions};
use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};
use std::process::{Command, Output};
use tempfile::TempDir;

struct Person {
    dir: TempDir,
}

impl Person {
    fn new() -> Self {
        let dir = tempfile::tempdir().unwrap();
        let person = Self { dir };
        fs::create_dir_all(person.path("data/senses")).unwrap();
        fs::set_permissions(person.path("data/senses"), Permissions::from_mode(0o700)).unwrap();
        fs::create_dir(person.path("notes")).unwrap();
        person
    }

    fn with_notes_source() -> Self {
        let person = Self::new();
        person.configure(&format!(
            r#"{{"version":1,"sources":[{{"id":"studio","kind":"markdown","root":"{}"}}]}}"#,
            person.path("notes").display()
        ));
        person
    }

    fn path(&self, rel: &str) -> PathBuf {
        self.dir.path().join(rel)
    }

    fn configure(&self, config: &str) {
        fs::write(self.path("data/senses/sources.json"), config).unwrap();
    }

    fn command(&self, args: &[&str]) -> Command {
        let mut command = Command::new(env!("CARGO_BIN_EXE_akasha-senses"));
        command
            .args(args)
            .current_dir(self.dir.path())
            .env("AKASHA_DATA", self.path("data"));
        command
    }

    fn run(&self, args: &[&str]) -> Value {
        succeed(self.command(args).output().unwrap())
    }

    fn fail(&self, args: &[&str]) -> String {
        code(self.command(args).output().unwrap())
    }
}

fn succeed(output: Output) -> Value {
    assert!(output.status.success(), "{output:?}");
    assert_eq!(output.stderr, b"");
    assert!(output.stdout.ends_with(b"}\n"));
    serde_json::from_slice(&output.stdout).unwrap()
}

/// Failures are one JSON object on stdout, with a code to compare and a message
/// for a person, and exit status 1.
fn code(output: Output) -> String {
    assert_eq!(output.status.code(), Some(1), "{output:?}");
    assert_eq!(output.stderr, b"");
    let answer: Value = serde_json::from_slice(&output.stdout).unwrap();
    let error = &answer["error"];
    assert_eq!(
        answer,
        json!({"error": {"code": error["code"], "message": error["message"]}})
    );
    assert!(!error["message"].as_str().unwrap().is_empty());
    error["code"].as_str().unwrap().to_owned()
}

fn mode(path: &Path) -> u32 {
    fs::metadata(path).unwrap().permissions().mode() & 0o777
}

#[test]
fn an_agent_reads_and_acknowledges_changes() {
    let p = Person::with_notes_source();
    assert_eq!(
        p.run(&["sync"]),
        json!({"sources": [{"source": "studio", "changes": 0}]})
    );
    fs::write(p.path("notes/px17.md"), "Pickup on Thursday.\n").unwrap();

    let page = p.run(&["changes", "--limit", "10"]);
    let change = &page["changes"][0];
    assert_eq!(
        page,
        json!({
            "consumer": "default",
            "changes": [{
                "seq": 1,
                "id": change["id"],
                "source": "studio",
                "kind": "markdown",
                "entity": "px17.md",
                "change": "created",
                "observed_at": change["observed_at"],
                "text": "Pickup on Thursday.\n",
            }],
            "more": false,
            "missed": false,
            "errors": [],
        })
    );
    assert_eq!(change["id"].as_str().unwrap().len(), 16);

    assert_eq!(
        p.run(&["ack", "--consumer", "default", "1"]),
        json!({"consumer": "default", "acked": 1})
    );
    assert_eq!(p.run(&["changes", "--no-sync"])["changes"], json!([]));
    let status = p.run(&["status"]);
    assert_eq!(status["sources"][0]["kind"], "markdown");
    assert_eq!(
        status["consumers"],
        json!([{"consumer": "default", "acked": 1, "waiting": 0}])
    );
}

#[test]
fn problems_of_a_source_are_reported_beside_the_changes() {
    let p = Person::with_notes_source();
    fs::remove_dir(p.path("notes")).unwrap();
    assert_eq!(
        p.run(&["changes"])["errors"],
        json!([{"source": "studio", "error": "unreadable"}])
    );
    assert_eq!(
        p.run(&["sync"]),
        json!({"sources": [{"source": "studio", "changes": 0, "error": "unreadable"}]})
    );
}

#[test]
fn options_are_accepted_in_every_spelling() {
    let p = Person::with_notes_source();
    for args in [
        &["changes", "-limit", "5"][..],
        &["changes", "--limit=5", "--no-sync"],
        &["changes", "--no-sync=false", "--consumer=nightly"],
        &["changes", "--limit", "0", "--limit", "5"],
        &["changes", "--"],
        &["status", "--config", "data/senses/sources.json"],
    ] {
        p.run(args);
    }
}

#[test]
fn invalid_invocations_are_malformed_requests() {
    let p = Person::with_notes_source();
    for args in [
        &[][..],
        &["collect"],
        &["--version", "extra"],
        &["ack"],
        &["ack", "x"],
        &["ack", "1", "2"],
        &["ack", "1", "--consumer", "nightly"],
        &["ack", "-1"],
        &["changes", "extra"],
        &["changes", "--limit", "0"],
        &["changes", "--limit"],
        &["changes", "--limit="],
        &["changes", "--no-sync=maybe"],
        &["changes", "---limit", "1"],
        &["changes", "--unknown"],
        &["sync", "--consumer", "default"],
        &["status", "--help"],
        &["install", "skills"],
        &["install", "hooks", "dir"],
    ] {
        assert_eq!(p.fail(args), "malformed_request", "{args:?}");
    }
    assert_eq!(p.fail(&["ack", "--", "-1"]), "unknown_sequence");
}

#[test]
fn a_missing_or_invalid_configuration_is_named() {
    let p = Person::new();
    assert_eq!(p.fail(&["changes"]), "invalid_configuration");
    p.configure(r#"{"version":9}"#);
    assert_eq!(p.fail(&["changes"]), "invalid_configuration");
    assert_eq!(
        p.fail(&["changes", "--config", "notes"]),
        "invalid_configuration"
    );
    assert!(!p.path("data/senses/senses.sqlite3").exists());
}

#[test]
fn the_data_root_must_be_absolute_and_defaults_below_the_home() {
    let p = Person::with_notes_source();
    for root in ["", "relative"] {
        let output = p.command(&["status"]).env("AKASHA_DATA", root).output();
        assert_eq!(code(output.unwrap()), "invalid_configuration");
    }
    let without_home = p
        .command(&["status"])
        .env_remove("AKASHA_DATA")
        .env_remove("HOME")
        .output();
    assert_eq!(code(without_home.unwrap()), "invalid_configuration");

    fs::create_dir_all(p.path("home/.local/share")).unwrap();
    fs::rename(p.path("data"), p.path("home/.local/share/akasha")).unwrap();
    let home = p
        .command(&["status"])
        .env_remove("AKASHA_DATA")
        .env("HOME", p.path("home"))
        .output();
    succeed(home.unwrap());
}

#[test]
fn the_store_is_private() {
    let p = Person::with_notes_source();
    fs::rename(p.path("data/senses/sources.json"), p.path("sources.json")).unwrap();
    fs::remove_dir(p.path("data/senses")).unwrap();
    p.run(&["sync", "--config", "sources.json"]);
    assert_eq!(mode(&p.path("data/senses")), 0o700);
    assert_eq!(mode(&p.path("data/senses/senses.sqlite3")), 0o600);

    fs::set_permissions(p.path("data/senses"), Permissions::from_mode(0o750)).unwrap();
    assert_eq!(
        p.fail(&["sync", "--config", "sources.json"]),
        "storage_error"
    );
}

#[test]
fn an_unusable_store_is_left_alone() {
    let p = Person::with_notes_source();
    let store = p.path("data/senses/senses.sqlite3");
    fs::write(&store, "not a database, but something to keep").unwrap();
    assert_eq!(p.fail(&["sync"]), "storage_error");
    assert_eq!(
        fs::read(&store).unwrap(),
        b"not a database, but something to keep"
    );

    fs::remove_file(&store).unwrap();
    fs::write(p.path("elsewhere"), "").unwrap();
    std::os::unix::fs::symlink(p.path("elsewhere"), &store).unwrap();
    assert_eq!(p.fail(&["sync"]), "storage_error");
}

#[test]
fn a_store_of_a_later_schema_is_refused() {
    let p = Person::with_notes_source();
    p.run(&["sync"]);
    rusqlite::Connection::open(p.path("data/senses/senses.sqlite3"))
        .unwrap()
        .execute("UPDATE meta SET value='2' WHERE key='schema'", [])
        .unwrap();
    assert_eq!(p.fail(&["sync"]), "storage_error");
}

#[test]
fn concurrent_runs_record_each_change_once() {
    let p = Person::with_notes_source();
    p.run(&["sync"]);
    for n in 0..20 {
        fs::write(p.path(&format!("notes/{n}.md")), "new\n").unwrap();
    }
    let runs: Vec<_> = (0..8)
        .map(|_| {
            p.command(&["changes"])
                .stdout(std::process::Stdio::piped())
                .stderr(std::process::Stdio::piped())
                .spawn()
                .unwrap()
        })
        .collect();
    for run in runs {
        let page = succeed(run.wait_with_output().unwrap());
        assert_eq!(page["changes"].as_array().unwrap().len(), 20);
        assert_eq!(page["errors"], json!([]));
    }
}

#[test]
fn skills_are_installed_once_and_never_overwritten() {
    let p = Person::new();
    let installed = p.path("skills/akasha-senses/SKILL.md");
    let dir = p.path("skills");
    let dir = dir.to_str().unwrap();
    assert_eq!(
        p.run(&["install", "skills", dir]),
        json!({ "installed": [installed] })
    );
    assert_eq!(
        fs::read(&installed).unwrap(),
        fs::read("skills/akasha-senses/SKILL.md").unwrap()
    );
    assert_eq!(
        p.run(&["install", "skills", dir]),
        json!({ "installed": [] })
    );
    fs::write(&installed, "edited").unwrap();
    assert_eq!(p.fail(&["install", "skills", dir]), "skill_conflict");
    assert_eq!(fs::read(&installed).unwrap(), b"edited");
}

#[test]
fn a_directory_that_cannot_be_written_has_a_code_of_its_own() {
    let p = Person::new();
    fs::set_permissions(p.path("notes"), Permissions::from_mode(0o500)).unwrap();
    assert_eq!(p.fail(&["install", "skills", "notes"]), "io_error");
}

#[test]
fn a_failure_never_repeats_what_it_was_given() {
    let p = Person::new();
    p.configure(r#"{"version":1,"CLIENT-PRIVATE":1}"#);
    for args in [
        &["changes"][..],
        &["CLIENT-PRIVATE"],
        &["changes", "--CLIENT-PRIVATE"],
        &["ack", "CLIENT-PRIVATE"],
        &["changes", "--config", "CLIENT-PRIVATE"],
    ] {
        let output = p.command(args).output().unwrap();
        assert!(!String::from_utf8_lossy(&output.stdout).contains("PRIVATE"));
        code(output);
    }
}

#[test]
fn a_store_that_fails_during_a_run_is_not_blamed_on_the_source() {
    let p = Person::with_notes_source();
    p.run(&["sync"]);
    rusqlite::Connection::open(p.path("data/senses/senses.sqlite3"))
        .unwrap()
        .execute_batch(
            "CREATE TRIGGER full BEFORE INSERT ON changes BEGIN SELECT RAISE(ABORT,'full'); END",
        )
        .unwrap();
    fs::write(p.path("notes/px17.md"), "Pickup on Thursday.\n").unwrap();
    assert_eq!(p.fail(&["sync"]), "storage_error");
    assert_eq!(p.fail(&["changes"]), "storage_error");
}

#[test]
fn the_version_is_printed_as_text() {
    let output = Person::new().command(&["--version"]).output().unwrap();
    assert_eq!(
        String::from_utf8(output.stdout).unwrap(),
        format!("akasha-senses {}\n", env!("CARGO_PKG_VERSION"))
    );
}
