//! A person with a data root of their own, for tests of the binary.

// Each test binary uses its own part of this.
#![allow(dead_code)]

use serde_json::{Value, json};
use std::fs::{self, Permissions};
use std::os::unix::fs::PermissionsExt;
use std::path::PathBuf;
use std::process::{Command, Output};
use tempfile::TempDir;

pub struct Person {
    dir: TempDir,
}

impl Person {
    pub fn new() -> Self {
        let dir = tempfile::tempdir().unwrap();
        let person = Self { dir };
        fs::create_dir_all(person.path("data/senses")).unwrap();
        fs::set_permissions(person.path("data/senses"), Permissions::from_mode(0o700)).unwrap();
        fs::create_dir(person.path("notes")).unwrap();
        person
    }

    pub fn with_notes_source() -> Self {
        let person = Self::new();
        person.configure(&format!(
            r#"{{"version":1,"sources":[{{"id":"studio","kind":"markdown","root":"{}"}}]}}"#,
            person.path("notes").display()
        ));
        person
    }

    pub fn path(&self, rel: &str) -> PathBuf {
        self.dir.path().join(rel)
    }

    pub fn configure(&self, config: &str) {
        fs::write(self.path("data/senses/sources.json"), config).unwrap();
    }

    pub fn command(&self, args: &[&str]) -> Command {
        let mut command = Command::new(env!("CARGO_BIN_EXE_akasha-senses"));
        command
            .args(args)
            .current_dir(self.dir.path())
            .env("AKASHA_DATA", self.path("data"));
        command
    }

    pub fn run(&self, args: &[&str]) -> Value {
        succeed(self.command(args).output().unwrap())
    }

    pub fn fail(&self, args: &[&str]) -> String {
        code(self.command(args).output().unwrap())
    }
}

pub fn succeed(output: Output) -> Value {
    assert!(output.status.success(), "{output:?}");
    assert_eq!(output.stderr, b"");
    assert!(output.stdout.ends_with(b"}\n"));
    serde_json::from_slice(&output.stdout).unwrap()
}

/// Failures are one JSON object on stdout, with a code to compare and a message
/// for a person, and exit status 1.
pub fn code(output: Output) -> String {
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
