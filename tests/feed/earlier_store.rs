//! The fixture was written by the Go version that preceded this one.

use super::fixture::{Fixture, claude, one};
use akasha_senses::feed::ChangeKind::{Appended, Created, Updated};

const CONFIG: &str = r#"{"version":1,"sources":[{"id":"studio","kind":"markdown","root":"DIR/notes"},{"id":"claude","kind":"claude","root":"DIR/claude","entries":["message","tool_result"]}],"exclude":{"text":["CLIENT-PRIVATE"]}}"#;

fn earlier_store() -> Fixture {
    let f = Fixture::new(CONFIG);
    f.write("notes/px17.md", "# PX-17\n\nPickup on Thursday.\n");
    f.write("notes/client.md", "CLIENT-PRIVATE terms\n");
    f.write("notes/show.md", "White paper for <R&D> copies.\n");
    f.write(
        "claude/s.jsonl",
        claude(
            "assistant",
            "/studio",
            "2026-12-18T08:40:00Z",
            r#"[{"type":"tool_use","id":"call","name":"Grep","input":{}}]"#,
        ) + &claude(
            "user",
            "/studio",
            "2026-12-18T08:41:00Z",
            r#""Use matte coating for PX-17.""#,
        ),
    );
    f.mkdir("data/senses");
    f.chmod("data/senses", 0o700);
    rusqlite::Connection::open(f.path("data/senses/senses.sqlite3"))
        .unwrap()
        .execute_batch(&f.expand(include_str!("../fixtures/earlier-store.sql")))
        .unwrap();
    f
}

#[test]
fn unread_changes_keep_their_identity_and_acknowledged_ones_stay_read() {
    let f = earlier_store();
    for _ in 0..2 {
        let changes = f.changes("default").changes;
        let got: Vec<_> = changes
            .iter()
            .map(|c| (c.seq, c.id.as_str(), c.entity.as_str(), c.change))
            .collect();
        assert_eq!(
            got,
            [
                (2, "b48663fcdcb58220", "show.md", Created),
                (3, "cd44d17ecfd8871d", "s.jsonl", Appended)
            ]
        );
        assert_eq!(
            changes[0].text.as_deref(),
            Some("White paper for <R&D> copies.\n")
        );
        assert_eq!(changes[1].entries[0].text, "Use matte coating for PX-17.");
    }
    assert_eq!(f.changes("nightly").changes.len(), 3);
    assert_eq!(f.ack("default", 3), Ok(3));
    assert!(!f.changes("default").missed);
}

#[test]
fn what_is_already_known_of_the_sources_is_not_reported_again() {
    let f = earlier_store();
    let results = f.sync();
    assert!(results.iter().all(|r| r.changes == 0 && r.error.is_none()));
}

#[test]
fn new_changes_are_found_against_the_known_state() {
    let f = earlier_store();
    f.ack("default", 3).unwrap();
    f.write("notes/px17.md", "# PX-17\n\nPickup on Wednesday.\n");
    let c = one(f.sync_and_read());
    assert_eq!((c.seq, c.change), (4, Updated));
    assert_eq!(
        c.diff,
        "@@ -1,3 +1,3 @@\n # PX-17\n \n-Pickup on Thursday.\n+Pickup on Wednesday.\n"
    );

    f.append(
        "claude/s.jsonl",
        &claude(
            "user",
            "/studio",
            "t",
            r#"[{"type":"tool_result","tool_use_id":"call","content":"PX-17"}]"#,
        ),
    );
    assert_eq!(one(f.sync_and_read()).entries[0].tool, "Grep");
}
